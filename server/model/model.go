// Package model adalah JEMBATAN ke model GGUF kamu.
//
// ============================================================
// >>> PASANG MODEL DI SINI <<<
// ============================================================
//
//  1. Letakkan file .gguf di folder /workspace/model/ (root proyek).
//
//  2. Jalankan server llama.cpp (atau llama-swap) yang menyediakan
//     endpoint HTTP OpenAI-compatible untuk model tersebut, contoh:
//
//     ./build/bin/llama-server -m model/mino.gguf --port 8081 --mmproj model/mmproj.gguf
//
//     (flag --mmproj wajib jika kamu ingin model bisa membaca GAMBAR,
//     gunakan model vision seperti Qwen2-VL / MiniCPM-V dalam format GGUF)
//
//  3. Beri tahu server Go lewat environment variable:
//     export MINO_MODEL_URL=http://127.0.0.1:8081
//     export MINO_MODEL_NAME=mino-gguf
//
// Server Go akan meneruskan request chat ke <MINO_MODEL_URL>/v1/chat/completions.
package model

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"time"
)

// Engine membungkus akses ke runtime GGUF lokal (llama.cpp / ollama / apa pun
// yang berbicara dengan API bergaya chat-completions).
type Engine struct {
	BaseURL string
	Name    string
	client  *http.Client
}

// NewEngine membaca konfigurasi dari environment.
func NewEngine() *Engine {
	base := os.Getenv("MINO_MODEL_URL")
	if base == "" {
		base = "http://127.0.0.1:8081" // <<< default: ubah sesuai port llama-server kamu
	}
	name := os.Getenv("MINO_MODEL_NAME")
	if name == "" {
		name = "mino-gguf"
	}
	return &Engine{
		BaseURL: base,
		Name:    name,
		client:  &http.Client{Timeout: 10 * time.Minute},
	}
}

// ChatRequest adalah payload yang dikirim ke runtime GGUF.
// Content bisa berupa string ATAU array part multimodal (text + image_url base64).
type ChatRequest struct {
	Model       string      `json:"model"`
	Messages    []ChatMsg   `json:"messages"`
	Stream      bool        `json:"stream"`
	Temperature float64     `json:"temperature,omitempty"`
	MaxTokens   int         `json:"max_tokens,omitempty"`
	ExtraBody   interface{} `json:"extra_body,omitempty"` // opsi kustom untuk sampler llama.cpp
}

// ChatMsg satu pesan percakapan.
type ChatMsg struct {
	Role    string      `json:"role"`
	Content interface{} `json:"content"`
}

// ChatResponse respons non-stream dari runtime GGUF.
type ChatResponse struct {
	Choices []struct {
		Message struct {
			Content string `json:"content"`
		} `json:"message"`
	} `json:"choices"`
	Error *struct {
		Message string `json:"message"`
	} `json:"error,omitempty"`
}

// Complete mengirim percakapan ke model dan mengembalikan teks balasan.
func (e *Engine) Complete(messages []ChatMsg, temperature float64, maxTokens int) (string, error) {
	payload := ChatRequest{
		Model:       e.Name,
		Messages:    messages,
		Stream:      false,
		Temperature: temperature,
		MaxTokens:   maxTokens,
	}
	body, err := json.Marshal(payload)
	if err != nil {
		return "", err
	}
	req, err := http.NewRequest(http.MethodPost, e.BaseURL+"/v1/chat/completions", bytes.NewReader(body))
	if err != nil {
		return "", err
	}
	req.Header.Set("Content-Type", "application/json")

	resp, err := e.client.Do(req)
	if err != nil {
		return "", fmt.Errorf("model tidak terjangkau di %s — apakah llama-server sudah jalan? (%w)", e.BaseURL, err)
	}
	defer resp.Body.Close()

	raw, _ := io.ReadAll(resp.Body)
	var out ChatResponse
	if err := json.Unmarshal(raw, &out); err != nil {
		return "", fmt.Errorf("respons model tidak valid: %s", truncate(string(raw), 300))
	}
	if out.Error != nil {
		return "", fmt.Errorf("error dari model: %s", out.Error.Message)
	}
	if len(out.Choices) == 0 {
		return "", fmt.Errorf("model tidak mengembalikan choices")
	}
	return out.Choices[0].Message.Content, nil
}

func truncate(s string, n int) string {
	if len(s) <= n {
		return s
	}
	return s[:n] + "..."
}
