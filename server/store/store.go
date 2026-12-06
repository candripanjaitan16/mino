// Package store menyimpan file yang diupload user (gambar/dokumen) secara LOKAL
// di server (folder ./data/uploads), plus metadata untuk dikirim ke model.
package store

import (
	"crypto/rand"
	"encoding/base64"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// FileInfo adalah respons endpoint /upload untuk frontend.
type FileInfo struct {
	ID       string `json:"id"`
	Name     string `json:"name"`
	MIME     string `json:"mime"`
	Size     int    `json:"size"`
	URL      string `json:"url"`      // bisa dipakai <img src> via /uploads/...
	DataB64  string `json:"data_b64"` // base64 mentah (untuk part image_url)
	IsImage  bool   `json:"is_image"`
	TextExtr string `json:"text_extracted,omitempty"` // utk .txt/.md dibaca langsung
}

// Store membungkus folder penyimpanan lokal.
type Store struct {
	Dir string
}

// New membuat store; default ./data/uploads.
func New(dir string) *Store {
	if dir == "" {
		dir = filepath.Join("./data", "uploads")
	}
	os.MkdirAll(dir, 0o755)
	return &Store{Dir: dir}
}

var imageExts = map[string]bool{".png": true, ".jpg": true, ".jpeg": true, ".webp": true, ".gif": true, ".bmp": true}
var textExts = map[string]bool{".txt": true, ".md": true, ".markdown": true, ".csv": true, ".json": true, ".log": true}

// Save menulis file ke disk dan mengembalikan metadata + base64.
func (st *Store) Save(name string, data []byte) (*FileInfo, error) {
	id := randomID()
	ext := strings.ToLower(filepath.Ext(name))
	safe := id + ext
	path := filepath.Join(st.Dir, safe)
	if err := os.WriteFile(path, data, 0o644); err != nil {
		return nil, fmt.Errorf("gagal menyimpan file: %w", err)
	}
	info := &FileInfo{
		ID:      id,
		Name:    name,
		MIME:    mimeFromExt(ext),
		Size:    len(data),
		URL:     "/uploads/" + safe,
		DataB64: base64.StdEncoding.EncodeToString(data),
		IsImage: imageExts[ext],
	}
	// Dokumen teks sederhana: ekstrak isinya langsung supaya model bisa "membaca" tanpa OCR.
	if textExts[ext] && len(data) <= 512*1024 {
		info.TextExtr = string(data)
	}
	// TODO: untuk .pdf/.docx tambahkan ekstraksi teks (mis. panggil tools pdftotext).
	return info, nil
}

func mimeFromExt(ext string) string {
	switch ext {
	case ".png":
		return "image/png"
	case ".jpg", ".jpeg":
		return "image/jpeg"
	case ".webp":
		return "image/webp"
	case ".gif":
		return "image/gif"
	case ".pdf":
		return "application/pdf"
	case ".txt", ".md", ".markdown", ".log":
		return "text/plain"
	default:
		return "application/octet-stream"
	}
}

func randomID() string {
	b := make([]byte, 8)
	rand.Read(b)
	return fmt.Sprintf("%x", b)
}
