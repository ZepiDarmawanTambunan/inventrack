package util

// Enkripsi nilai pengaturan platform (SaaS Fase 2): token Midtrans
// dan kredensial Google TIDAK PERNAH disimpan sebagai teks biasa di
// database. Skema: AES-256-GCM dengan kunci 32 byte yang diturunkan
// SHA-256 dari env PLATFORM_SECRET_KEY; setiap nilai memakai nonce
// acak sendiri; hasil disimpan base64(nonce || ciphertext). Kunci
// tidak pernah ditulis ke database/logs — ia hidup hanya di env
// server, sehingga kebocoran dump database saja tidak membocorkan
// token (pola yang sama seperti penyimpanan terenkripsi proyek
// tiket: nilai hanya bisa dibaca proses yang memegang kuncinya).

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"io"
)

// TurunkanKunciPlatform mengubah frasa rahasia env menjadi kunci
// AES-256 yang stabil (SHA-256 atas frasa).
func TurunkanKunciPlatform(frasa string) []byte {
	h := sha256.Sum256([]byte(frasa))
	out := make([]byte, sha256.Size)
	copy(out, h[:])
	return out
}

// EnkripsiPlatform mengenkripsi satu nilai teks; hasil base64 siap
// disimpan di kolom platform_settings.nilai_terenkripsi.
func EnkripsiPlatform(kunci []byte, teks string) (string, error) {
	gcm, err := gcmDari(kunci)
	if err != nil {
		return "", err
	}
	nonce := make([]byte, gcm.NonceSize())
	if _, err := io.ReadFull(rand.Reader, nonce); err != nil {
		return "", err
	}
	segel := gcm.Seal(nonce, nonce, []byte(teks), nil)
	return base64.StdEncoding.EncodeToString(segel), nil
}

// DekripsiPlatform membalikkan EnkripsiPlatform. Gagal (kunci salah
// atau data rusak) membalas error — pemanggil memperlakukannya
// sebagai "tidak terkonfigurasi", bukan membocorkan apa pun.
func DekripsiPlatform(kunci []byte, sandi string) (string, error) {
	gcm, err := gcmDari(kunci)
	if err != nil {
		return "", err
	}
	mentah, err := base64.StdEncoding.DecodeString(sandi)
	if err != nil {
		return "", err
	}
	ns := gcm.NonceSize()
	if len(mentah) < ns {
		return "", errors.New("data terenkripsi terlalu pendek")
	}
	teks, err := gcm.Open(nil, mentah[:ns], mentah[ns:], nil)
	if err != nil {
		return "", err
	}
	return string(teks), nil
}

func gcmDari(kunci []byte) (cipher.AEAD, error) {
	blok, err := aes.NewCipher(kunci)
	if err != nil {
		return nil, err
	}
	return cipher.NewGCM(blok)
}
