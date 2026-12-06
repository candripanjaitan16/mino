// Package auth: registrasi/login, token sesi, dan API key.
// Password di-hash dengan SHA-256 + salt acak (minim dependensi).
// CATATAN PRODUKSI: pertimbangkan mengganti ke bcrypt/argon2 (golang.org/x/crypto).
package auth

import (
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
	"fmt"
	"strings"
)

// HashPassword menghasilkan "<salt-hex>$<sha256(salt+password)-hex>".
func HashPassword(password string) (string, error) {
	salt := make([]byte, 16)
	if _, err := rand.Read(salt); err != nil {
		return "", err
	}
	sum := sha256.Sum256(append(salt, []byte(password)...))
	return hex.EncodeToString(salt) + "$" + hex.EncodeToString(sum[:]), nil
}

// CheckPassword membandingkan password dengan hash tersimpan.
func CheckPassword(password, stored string) bool {
	parts := strings.SplitN(stored, "$", 2)
	if len(parts) != 2 {
		return false
	}
	salt, err := hex.DecodeString(parts[0])
	if err != nil {
		return false
	}
	sum := sha256.Sum256(append(salt, []byte(password)...))
	want, err := hex.DecodeString(parts[1])
	if err != nil {
		return false
	}
	return subtle.ConstantTimeCompare(sum[:], want) == 1
}

// NewToken membuat token acak hex sepanjang n byte (dipakai untuk sesi & API key).
func NewToken(nBytes int, prefix string) (string, error) {
	b := make([]byte, nBytes)
	if _, err := rand.Read(b); err != nil {
		return "", fmt.Errorf("gagal membuat token: %w", err)
	}
	return prefix + hex.EncodeToString(b), nil
}
