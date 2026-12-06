// Mino Server — backend Go untuk layanan "Mino" milik chanthecno.
//
// Endpoint utama:
//
//	POST /chanthecno/v1/chat/completions   <- identitas chanthecno (BUKAN openai)
//	GET  /chanthecno/v1/models
//	POST /chanthecno/v1/auth/register      | /login | /logout | GET /me
//	GET/POST /chanthecno/v1/conversations  | /conversations/{id}/messages
//	POST /chanthecno/v1/keys               | GET /keys | DELETE /keys/{id}
//	POST /chanthecno/v1/upload             (gambar/dokumen -> base64)
//	GET  /healthz
//
// Autentikasi API: header  Authorization: Bearer <mino-api-key>
package main

import (
	"crypto/sha256"
	"database/sql"
	"encoding/json"
	"fmt"
	"log"
	"net/http"
	"os"
	"strings"

	"mino/db"
	"mino/model"
	"mino/store"
)

type server struct {
	db     *sql.DB
	store  *store.Store
	engine *model.Engine
}

func main() {
	conn, err := db.Open()
	if err != nil {
		log.Fatal(err)
	}
	defer conn.Close()

	s := &server{
		db:     conn,
		store:  store.New(os.Getenv("MINO_UPLOAD_DIR")),
		engine: model.NewEngine(),
	}

	mux := http.NewServeMux()

	// ---- API publik dengan identitas chanthecno ----
	mux.HandleFunc("/healthz", s.handleHealth)
	mux.HandleFunc("/chanthecno/v1/auth/register", s.cors(s.handleRegister))
	mux.HandleFunc("/chanthecno/v1/auth/login", s.cors(s.handleLogin))
	mux.HandleFunc("/chanthecno/v1/auth/logout", s.cors(s.authRequired(s.handleLogout)))
	mux.HandleFunc("/chanthecno/v1/me", s.cors(s.authRequired(s.handleMe)))
	mux.HandleFunc("/chanthecno/v1/models", s.cors(s.apiKeyOrSession(s.handleModels)))
	mux.HandleFunc("/chanthecno/v1/chat/completions", s.cors(s.apiKeyOrSession(s.handleChatCompletions))) // <<< endpoint utama
	mux.HandleFunc("/chanthecno/v1/conversations", s.cors(s.authRequired(s.handleConversations)))
	mux.HandleFunc("/chanthecno/v1/conversations/", s.cors(s.authRequired(s.handleConversationDetail)))
	mux.HandleFunc("/chanthecno/v1/keys", s.cors(s.authRequired(s.handleKeys)))
	mux.HandleFunc("/chanthecno/v1/keys/", s.cors(s.authRequired(s.handleKeyDetail)))
	mux.HandleFunc("/chanthecno/v1/upload", s.cors(s.authRequired(s.handleUpload)))

	// ---- serving frontend hasil `npm run build` (opsional) ----
	dist := os.Getenv("MINO_STATIC_DIR")
	if dist == "" {
		dist = "../dist"
	}
	if st, err := os.Stat(dist); err == nil && st.IsDir() {
		mux.Handle("/", http.FileServer(http.Dir(dist)))
		// file upload yang disimpan server bisa diakses via /uploads/<nama>
		mux.Handle("/uploads/", http.StripPrefix("/uploads/", http.FileServer(http.Dir(s.store.Dir))))
		fmt.Println("[web] menyajikan frontend dari", dist)
	}

	addr := os.Getenv("MINO_PORT")
	if addr == "" {
		addr = ":8080"
	} else if !strings.HasPrefix(addr, ":") {
		addr = ":" + addr
	}
	log.Printf("Mino server chanthecno mendengarkan di %s", addr)
	log.Fatal(http.ListenAndServe(addr, mux))
}

// ---------- util ----------

func (s *server) cors(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Access-Control-Allow-Origin", "*")
		w.Header().Set("Access-Control-Allow-Methods", "GET, POST, DELETE, OPTIONS")
		w.Header().Set("Access-Control-Allow-Headers", "Authorization, Content-Type")
		if r.Method == http.MethodOptions {
			w.WriteHeader(http.StatusNoContent)
			return
		}
		next(w, r)
	}
}

func writeJSON(w http.ResponseWriter, status int, v interface{}) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	json.NewEncoder(w).Encode(v)
}

func jsonErr(w http.ResponseWriter, status int, msg string) {
	writeJSON(w, status, map[string]interface{}{
		"error": map[string]string{"message": msg, "type": "mino_error"},
	})
}

type userRow struct {
	ID       int64
	Username string
	Email    string
	Hash     string
}

// sesi stateless: token = HMAC-like sha256(password_hash + "|mino-session").
// Token tidak disimpan di DB; jika password diganti, semua sesi hangus. Simpel & aman lokal.
func sessionToken(hash string) string {
	sum := sha256.Sum256([]byte(hash + "|mino-session-v1"))
	return fmt.Sprintf("%x", sum)
}

func (s *server) currentUser(r *http.Request) (*userRow, bool) {
	tok := r.Header.Get("Authorization")
	if strings.HasPrefix(tok, "Bearer ") {
		tok = strings.TrimPrefix(tok, "Bearer ")
	} else {
		tok = r.Header.Get("X-Mino-Token")
	}
	if tok == "" {
		return nil, false
	}
	rows, err := s.db.Query(`SELECT id, username, email, password_hash FROM users`)
	if err != nil {
		return nil, false
	}
	defer rows.Close()
	for rows.Next() {
		var u userRow
		if rows.Scan(&u.ID, &u.Username, &u.Email, &u.Hash) == nil {
			if subtleEq(sessionToken(u.Hash), tok) {
				return &u, true
			}
		}
	}
	return nil, false
}

func subtleEq(a, b string) bool {
	if len(a) != len(b) {
		return false
	}
	var diff byte
	for i := 0; i < len(a); i++ {
		diff |= a[i] ^ b[i]
	}
	return diff == 0
}

func (s *server) authRequired(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if _, ok := s.currentUser(r); !ok {
			jsonErr(w, http.StatusUnauthorized, "login diperlukan ( kirim Authorization: Bearer <token sesi> )")
			return
		}
		next(w, r)
	}
}

// apiKeyOrSession menerima API key (mino-...) ATAU token sesi login.
func (s *server) apiKeyOrSession(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		tok := strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer ")
		if strings.HasPrefix(tok, "mino-") {
			var uid int64
			err := s.db.QueryRow(
				`SELECT user_id FROM api_keys WHERE key = ? AND revoked = 0`, tok).Scan(&uid)
			if err == nil {
				next(w, r)
				return
			}
		}
		if _, ok := s.currentUser(r); ok {
			next(w, r)
			return
		}
		jsonErr(w, http.StatusUnauthorized, "kirim Authorization: Bearer <api key mino-...> atau token sesi")
	}
}
