package main

// conversations.go — percakapan per akun + upload file (gambar/dokumen).

import (
	"encoding/json"
	"io"
	"net/http"
	"strconv"
	"strings"
)

// ---------- /chanthecno/v1/conversations ----------

func (s *server) handleConversations(w http.ResponseWriter, r *http.Request) {
	u, _ := s.currentUser(r)
	switch r.Method {
	case http.MethodGet:
		rows, err := s.db.Query(
			`SELECT id, title, created_at FROM conversations WHERE user_id=? ORDER BY id DESC LIMIT 100`, u.ID)
		if err != nil {
			jsonErr(w, 500, err.Error())
			return
		}
		defer rows.Close()
		out := []map[string]interface{}{}
		for rows.Next() {
			var id int64
			var title, created string
			rows.Scan(&id, &title, &created)
			out = append(out, map[string]interface{}{"id": id, "title": title, "created_at": created})
		}
		writeJSON(w, 200, out)

	case http.MethodPost:
		var in struct {
			Title string `json:"title"`
		}
		json.NewDecoder(r.Body).Decode(&in)
		if strings.TrimSpace(in.Title) == "" {
			in.Title = "Percakapan baru"
		}
		res, err := s.db.Exec(`INSERT INTO conversations (user_id, title) VALUES (?, ?)`, u.ID, in.Title)
		if err != nil {
			jsonErr(w, 500, err.Error())
			return
		}
		id, _ := res.LastInsertId()
		writeJSON(w, 201, map[string]interface{}{"id": id, "title": in.Title})

	default:
		jsonErr(w, 405, "metode tidak diizinkan")
	}
}

// ---------- /chanthecno/v1/conversations/{id}/messages ----------

func (s *server) handleConversationDetail(w http.ResponseWriter, r *http.Request) {
	u, _ := s.currentUser(r)
	rest := strings.TrimPrefix(r.URL.Path, "/chanthecno/v1/conversations/")
	parts := strings.Split(rest, "/")
	id, err := strconv.ParseInt(parts[0], 10, 64)
	if err != nil {
		jsonErr(w, 400, "id percakapan tidak valid")
		return
	}
	isOwner := func() bool {
		var owner int64
		return s.db.QueryRow(`SELECT user_id FROM conversations WHERE id=?`, id).Scan(&owner) == nil && owner == u.ID
	}

	// GET /conversations/{id}/messages -> riwayat
	if len(parts) >= 2 && parts[1] == "messages" {
		switch r.Method {
		case http.MethodGet:
			if !isOwner() {
				jsonErr(w, 404, "percakapan tidak ditemukan")
				return
			}
			rows, err := s.db.Query(
				`SELECT id, role, content, IFNULL(attachments,''), created_at FROM messages WHERE conversation_id=? ORDER BY id ASC`, id)
			if err != nil {
				jsonErr(w, 500, err.Error())
				return
			}
			defer rows.Close()
			out := []map[string]interface{}{}
			for rows.Next() {
				var mid int64
				var role, content, atts, created string
				rows.Scan(&mid, &role, &content, &atts, &created)
				var att interface{} = []interface{}{}
				if atts != "" {
					json.Unmarshal([]byte(atts), &att)
				}
				out = append(out, map[string]interface{}{
					"id": mid, "role": role, "content": content, "attachments": att, "created_at": created,
				})
			}
			writeJSON(w, 200, out)

		case http.MethodPost: // simpan pesan ke percakapan
			var in struct {
				Role        string          `json:"role"`
				Content     string          `json:"content"`
				Attachments json.RawMessage `json:"attachments"`
			}
			body, _ := io.ReadAll(io.LimitReader(r.Body, 8<<20))
			if err := json.Unmarshal(body, &in); err != nil {
				jsonErr(w, 400, "body JSON tidak valid")
				return
			}
			if in.Role == "" {
				in.Role = "user"
			}
			if !isOwner() {
				jsonErr(w, 404, "percakapan tidak ditemukan")
				return
			}
			// judul otomatis dari pesan user pertama
			if in.Role == "user" {
				var count int
				s.db.QueryRow(`SELECT COUNT(*) FROM messages WHERE conversation_id=?`, id).Scan(&count)
				if count == 0 {
					title := in.Content
					if len(title) > 48 {
						title = title[:48] + "..."
					}
					s.db.Exec(`UPDATE conversations SET title=? WHERE id=?`, title, id)
				}
			}
			res, err := s.db.Exec(
				`INSERT INTO messages (conversation_id, role, content, attachments) VALUES (?, ?, ?, ?)`,
				id, in.Role, in.Content, string(in.Attachments))
			if err != nil {
				jsonErr(w, 500, err.Error())
				return
			}
			mid, _ := res.LastInsertId()
			writeJSON(w, 201, map[string]interface{}{"id": mid, "ok": true})

		default:
			jsonErr(w, 405, "metode tidak diizinkan")
		}
		return
	}

	// DELETE /conversations/{id}
	if r.Method == http.MethodDelete {
		if !isOwner() {
			jsonErr(w, 404, "percakapan tidak ditemukan")
			return
		}
		s.db.Exec(`DELETE FROM messages WHERE conversation_id=?`, id)
		s.db.Exec(`DELETE FROM conversations WHERE id=?`, id)
		writeJSON(w, 200, map[string]string{"ok": "true"})
		return
	}
	jsonErr(w, 404, "rute tidak dikenal")
}

// ---------- /chanthecno/v1/upload ----------

func (s *server) handleUpload(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		jsonErr(w, 405, "gunakan POST")
		return
	}
	r.ParseMultipartForm(32 << 20) // maks 32MB
	file, hdr, err := r.FormFile("file")
	if err != nil {
		jsonErr(w, 400, "field 'file' wajib (multipart/form-data)")
		return
	}
	defer file.Close()

	data, err := io.ReadAll(file)
	if err != nil {
		jsonErr(w, 500, err.Error())
		return
	}
	info, err := s.store.Save(hdr.Filename, data)
	if err != nil {
		jsonErr(w, 500, err.Error())
		return
	}
	writeJSON(w, 201, info)
}
