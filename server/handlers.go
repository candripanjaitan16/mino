package main

// handlers.go — implementasi semua endpoint Mino chanthecno.

import (
	"database/sql"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"strings"
	"time"

	"mino/auth"
	"mino/model"
)

// ---------- health ----------

func (s *server) handleHealth(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, 200, map[string]string{"status": "ok", "service": "mino-chanthecno"})
}

// ---------- akun ----------

func (s *server) handleRegister(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		jsonErr(w, 405, "metode tidak diizinkan")
		return
	}
	var in struct{ Username, Email, Password string }
	if err := json.NewDecoder(r.Body).Decode(&in); err != nil {
		jsonErr(w, 400, "body JSON tidak valid")
		return
	}
	in.Username = strings.TrimSpace(in.Username)
	in.Email = strings.ToLower(strings.TrimSpace(in.Email))
	if len(in.Username) < 3 || len(in.Password) < 6 || !strings.Contains(in.Email, "@") {
		jsonErr(w, 400, "username min 3 karakter, password min 6 karakter, email tidak valid")
		return
	}
	hash, err := auth.HashPassword(in.Password)
	if err != nil {
		jsonErr(w, 500, err.Error())
		return
	}
	res, err := s.db.Exec(
		`INSERT INTO users (username, email, password_hash) VALUES (?, ?, ?)`,
		in.Username, in.Email, hash)
	if err != nil {
		jsonErr(w, 409, "username atau email sudah terdaftar")
		return
	}
	id, _ := res.LastInsertId()
	// Auto-buatkan satu API key default agar langsung bisa pakai /chanthecno/v1/chat/completions.
	key, _ := auth.NewToken(24, "mino-")
	s.db.Exec(`INSERT INTO api_keys (user_id, name, key) VALUES (?, 'default', ?)`, id, key)

	writeJSON(w, 201, map[string]interface{}{
		"token":   sessionToken(hash),
		"api_key": key,
		"user":    map[string]interface{}{"id": id, "username": in.Username, "email": in.Email},
	})
}

func (s *server) handleLogin(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		jsonErr(w, 405, "metode tidak diizinkan")
		return
	}
	var in struct{ Login, Password string } // Login = username atau email
	if err := json.NewDecoder(r.Body).Decode(&in); err != nil {
		jsonErr(w, 400, "body JSON tidak valid")
		return
	}
	in.Login = strings.TrimSpace(in.Login)
	lookup := strings.ToLower(in.Login) // email dicocokkan lowercase; username cocok case-insensitive via lower(username)
	var u userRow
	err := s.db.QueryRow(
		`SELECT id, username, email, password_hash FROM users WHERE lower(username)=? OR lower(email)=?`,
		lookup, lookup).Scan(&u.ID, &u.Username, &u.Email, &u.Hash)
	if err == sql.ErrNoRows || (err == nil && !auth.CheckPassword(in.Password, u.Hash)) {
		jsonErr(w, 401, "username/email atau password salah")
		return
	}
	if err != nil {
		jsonErr(w, 500, err.Error())
		return
	}
	writeJSON(w, 200, map[string]interface{}{
		"token": sessionToken(u.Hash),
		"user":  map[string]interface{}{"id": u.ID, "username": u.Username, "email": u.Email},
	})
}

func (s *server) handleLogout(w http.ResponseWriter, r *http.Request) {
	// Sesi stateless: logout cukup hapus token di sisi klien.
	writeJSON(w, 200, map[string]string{"ok": "true"})
}

func (s *server) handleMe(w http.ResponseWriter, r *http.Request) {
	u, _ := s.currentUser(r)
	keys := []map[string]interface{}{}
	rows, _ := s.db.Query(
		`SELECT id, name, key, created_at FROM api_keys WHERE user_id=? AND revoked=0`, u.ID)
	if rows != nil {
		defer rows.Close()
		for rows.Next() {
			var id int64
			var name, key, created string
			rows.Scan(&id, &name, &key, &created)
			masked := key[:9] + "..." + key[len(key)-4:]
			keys = append(keys, map[string]interface{}{"id": id, "name": name, "key": masked, "created_at": created})
		}
	}
	writeJSON(w, 200, map[string]interface{}{
		"id":       u.ID,
		"username": u.Username,
		"email":    u.Email,
		"api_keys": keys,
	})
}

// ---------- api keys ----------

func (s *server) handleKeys(w http.ResponseWriter, r *http.Request) {
	u, _ := s.currentUser(r)
	switch r.Method {
	case http.MethodGet:
		s.handleMe(w, r) // daftar key ada di /me juga; sediakan alias
	case http.MethodPost:
		var in struct{ Name string }
		json.NewDecoder(r.Body).Decode(&in)
		if in.Name == "" {
			in.Name = "key-" + time.Now().Format("20060102-150405")
		}
		key, err := auth.NewToken(24, "mino-")
		if err != nil {
			jsonErr(w, 500, err.Error())
			return
		}
		res, _ := s.db.Exec(`INSERT INTO api_keys (user_id, name, key) VALUES (?, ?, ?)`, u.ID, in.Name, key)
		id, _ := res.LastInsertId()
		writeJSON(w, 201, map[string]interface{}{"id": id, "name": in.Name, "key": key,
			"note": "simpan baik-baik, ini satu-satunya kali key ditampilkan penuh"})
	default:
		jsonErr(w, 405, "metode tidak diizinkan")
	}
}

func (s *server) handleKeyDetail(w http.ResponseWriter, r *http.Request) {
	u, _ := s.currentUser(r)
	idStr := strings.TrimPrefix(r.URL.Path, "/chanthecno/v1/keys/")
	id, err := strconv.ParseInt(idStr, 10, 64)
	if err != nil {
		jsonErr(w, 400, "id tidak valid")
		return
	}
	if r.Method != http.MethodDelete {
		jsonErr(w, 405, "metode tidak diizinkan")
		return
	}
	res, err := s.db.Exec(`UPDATE api_keys SET revoked=1 WHERE id=? AND user_id=?`, id, u.ID)
	if err != nil {
		jsonErr(w, 500, err.Error())
		return
	}
	if n, _ := res.RowsAffected(); n == 0 {
		jsonErr(w, 404, "api key tidak ditemukan")
		return
	}
	writeJSON(w, 200, map[string]string{"ok": "true"})
}

// ---------- models ----------

func (s *server) handleModels(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, 200, map[string]interface{}{
		"object": "list",
		"data": []map[string]interface{}{
			{
				"id":       s.engine.Name,
				"object":   "model",
				"owned_by": "chanthecno",
			},
		},
	})
}

// ---------- chat completions (ENDPOINT UTAMA) ----------

type incomingMsg struct {
	Role    string      `json:"role"`
	Content interface{} `json:"content"` // string ATAU array part multimodal
}

func (s *server) handleChatCompletions(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		jsonErr(w, 405, "gunakan POST")
		return
	}
	var in struct {
		Model       string        `json:"model"`
		Messages    []incomingMsg `json:"messages"`
		Temperature *float64      `json:"temperature"`
		MaxTokens   *int          `json:"max_tokens"`
		Stream      bool          `json:"stream"`
	}
	raw, _ := io.ReadAll(io.LimitReader(r.Body, 64<<20)) // maks ~64MB (gambar base64)
	if err := json.Unmarshal(raw, &in); err != nil {
		jsonErr(w, 400, "body JSON tidak valid: "+err.Error())
		return
	}
	if len(in.Messages) == 0 {
		jsonErr(w, 400, "field 'messages' wajib diisi")
		return
	}
	if in.Stream {
		jsonErr(w, 400, "streaming belum didukung di versi ini, kirim \"stream\": false")
		return
	}

	temp := 0.7
	if in.Temperature != nil {
		temp = *in.Temperature
	}
	maxTok := 2048
	if in.MaxTokens != nil {
		maxTok = *in.MaxTokens
	}

	msgs := make([]model.ChatMsg, 0, len(in.Messages))
	for _, m := range in.Messages {
		role := m.Role
		if role == "" {
			role = "user"
		}
		msgs = append(msgs, model.ChatMsg{Role: role, Content: normalizeContent(m.Content)})
	}

	answer, err := s.engine.Complete(msgs, temp, maxTok)
	if err != nil {
		jsonErr(w, 502, err.Error())
		return
	}

	id := "chatcmpl-mino-" + strconv.FormatInt(time.Now().UnixNano(), 36)
	writeJSON(w, 200, map[string]interface{}{
		"id":      id,
		"object":  "chat.completion",
		"created": time.Now().Unix(),
		"model":   s.engine.Name,
		"choices": []map[string]interface{}{
			{
				"index":         0,
				"message":       map[string]string{"role": "assistant", "content": answer},
				"finish_reason": "stop",
			},
		},
		"usage": map[string]int{"prompt_tokens": -1, "completion_tokens": -1, "total_tokens": -1},
	})
}

// normalizeContent memastikan bentuk content kompatibel dengan llama-server:
// string dibiarkan, array part disaring hanya text/image_url.
func normalizeContent(c interface{}) interface{} {
	switch v := c.(type) {
	case string:
		return v
	case []interface{}:
		out := make([]interface{}, 0, len(v))
		for _, p := range v {
			m, ok := p.(map[string]interface{})
			if !ok {
				continue
			}
			t, _ := m["type"].(string)
			if t == "text" || t == "image_url" {
				out = append(out, m)
			} else if t == "file" {
				// dokumen -> sisipkan sebagai teks
				name, _ := m["filename"].(string)
				txt, _ := m["text"].(string)
				out = append(out, map[string]interface{}{
					"type": "text",
					"text": fmt.Sprintf("[dokumen %s]\n%s", name, txt),
				})
			}
		}
		return out
	default:
		return fmt.Sprintf("%v", v)
	}
}
