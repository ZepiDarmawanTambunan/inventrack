// Package util berisi alat bantu kecil yang dipakai lintas lapisan:
// JWT (ditandatangani manual dengan HMAC-SHA256 dari pustaka standar,
// tanpa dependensi tambahan), format respons JSON, dan rumus nilai buku.
package util

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"
)

// Claims adalah isi token JWT InvenTrack.
type Claims struct {
	UserID int64  `json:"sub"`
	Name   string `json:"name"`
	Email  string `json:"email"`
	Role   string `json:"role"`
	// SaaS Fase 1: konteks tenant ikut ditandatangani agar setiap
	// request tahu perusahaan pemilik akun tanpa query tambahan.
	// CompanyID 0 + IsMaster true = akun Master platform.
	CompanyID int64 `json:"company_id,omitempty"`
	IsMaster  bool  `json:"is_master,omitempty"`
	// ExtraRole adalah peran gabungan kedua (M4, unit kecil) — boleh
	// dipakai untuk otorisasi peran, TIDAK pernah untuk melewati
	// pemisahan tugas (yang memeriksa identitas, bukan peran).
	ExtraRole string `json:"extra_role,omitempty"`
	UnitID    *int64 `json:"unit_id,omitempty"` // nil = cakupan semua unit
	Exp       int64  `json:"exp"`
	Iat       int64  `json:"iat"`
	// RBAC dinamis — TIDAK ikut ditandatangani di dalam JWT (nilainya
	// harus selalu segar dari database): AuthChecked mengisinya dari
	// baris pengguna terbaru pada setiap request. Permissions nil
	// berarti "belum dimuat" → pemeriksaan izin jatuh ke matriks
	// bawaan menurut nama peran (lihat rbac.Has).
	Permissions []string `json:"-"`
	Scope       string   `json:"-"` // cakupan data peran utama: semua_unit | unit_sendiri
}

func b64(b []byte) string { return base64.RawURLEncoding.EncodeToString(b) }

// SignJWT membuat token JWT HS256 untuk pengguna yang berhasil login.
func SignJWT(secret string, c Claims, ttlHours int) (string, error) {
	now := time.Now()
	c.Iat = now.Unix()
	c.Exp = now.Add(time.Duration(ttlHours) * time.Hour).Unix()
	header, _ := json.Marshal(map[string]string{"alg": "HS256", "typ": "JWT"})
	payload, _ := json.Marshal(c)
	unsigned := b64(header) + "." + b64(payload)
	mac := hmac.New(sha256.New, []byte(secret))
	mac.Write([]byte(unsigned))
	return unsigned + "." + b64(mac.Sum(nil)), nil
}

// ParseJWT memverifikasi tanda tangan & masa berlaku token.
func ParseJWT(secret, token string) (*Claims, error) {
	parts := strings.Split(token, ".")
	if len(parts) != 3 {
		return nil, errors.New("format token tidak valid")
	}
	unsigned := parts[0] + "." + parts[1]
	mac := hmac.New(sha256.New, []byte(secret))
	mac.Write([]byte(unsigned))
	sig, err := base64.RawURLEncoding.DecodeString(parts[2])
	if err != nil || !hmac.Equal(sig, mac.Sum(nil)) {
		return nil, errors.New("tanda tangan token tidak valid")
	}
	raw, err := base64.RawURLEncoding.DecodeString(parts[1])
	if err != nil {
		return nil, fmt.Errorf("payload token tidak valid: %w", err)
	}
	var c Claims
	if err := json.Unmarshal(raw, &c); err != nil {
		return nil, fmt.Errorf("payload token tidak valid: %w", err)
	}
	if time.Now().Unix() > c.Exp {
		return nil, errors.New("token sudah kedaluwarsa")
	}
	return &c, nil
}
