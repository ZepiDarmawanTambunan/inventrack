// Package config membaca konfigurasi aplikasi dari environment variable.
// Semua nilai punya default yang aman untuk pengembangan lokal, sehingga
// server bisa langsung jalan tanpa file .env.
package config

import (
	"fmt"
	"os"
	"strconv"
	"strings"
)

// Config adalah konfigurasi runtime backend InvenTrack.
type Config struct {
	Port         string // port HTTP server, default 8080
	DBDriver     string // "mysql" (utama) atau "sqlite" (hanya tes cepat)
	DBDSN        string // DSN/alamat database sesuai driver
	JWTSecret    string // kunci tanda tangan JWT — WAJIB diganti di production
	JWTTTLHours  int    // masa berlaku token login (jam)
	SeedEnabled  bool   // SEED=true → jalankan seeder setelah migrasi (opt-in)
	UploadDir    string // folder berkas bukti unggahan (di luar database)
	AllowOrigins string // origin CORS untuk frontend
	// PlatformSecretKey (SaaS Fase 2): frasa rahasia env untuk
	// menurunkan kunci enkripsi AES-256 bagi pengaturan platform
	// (token Midtrans & kredensial Google terenkripsi di
	// platform_settings). WAJIB diganti di production — menggantinya
	// membuat nilai lama tidak dapat didekripsi (isi ulang dari
	// panel Master).
	PlatformSecretKey string
	// AppPublicURL (SaaS Fase 4): origin PUBLIK aplikasi web
	// (tempat browser pengguna berada) — tujuan pengalihan setelah
	// Login dengan Google selesai/gagal dan basis bawaan
	// redirect_uri Google. Bawaan http://localhost:3000.
	AppPublicURL string
	// GoogleRedirectBase (SaaS Fase 4, opsional): basis alternatif
	// untuk redirect_uri Google bila origin yang terdaftar di
	// Google Cloud Console berbeda dari AppPublicURL (mis. API
	// di domain sendiri). Kosong → memakai AppPublicURL.
	GoogleRedirectBase string
}

// WebOrigin mengembalikan origin web tanpa garis miring ekor —
// tujuan pengalihan alur Google (selesai & galat).
func (c Config) WebOrigin() string {
	return strings.TrimRight(c.AppPublicURL, "/")
}

// GoogleRedirectURI mengembalikan redirect_uri OAuth Google yang
// efektif: basis (GOOGLE_REDIRECT_BASE bila diisi, selain itu
// APP_PUBLIC_URL) + jalur callback API. Nilai inilah yang WAJIB
// didaftarkan persis di Google Cloud Console dan yang ditampilkan
// panel Master.
func (c Config) GoogleRedirectURI() string {
	basis := c.GoogleRedirectBase
	if basis == "" {
		basis = c.AppPublicURL
	}
	return strings.TrimRight(basis, "/") + "/api/v1/auth/google/callback"
}

// Load membaca konfigurasi dari environment.
// Jalur utama adalah MySQL lokal (database inventrack_db); SQLite dipilih
// eksplisit lewat DB_DRIVER=sqlite untuk tes cepat.
func Load() Config {
	c := Config{
		Port:         getEnv("PORT", "8080"),
		DBDriver:     getEnv("DB_DRIVER", "mysql"),
		JWTSecret:    getEnv("JWT_SECRET", "inventrack-dev-secret-ganti-di-production"),
		JWTTTLHours:  getEnvInt("JWT_TTL_HOURS", 12),
		SeedEnabled:  getEnvBool("SEED", false),
		UploadDir:    getEnv("UPLOAD_DIR", "uploads"),
		AllowOrigins: getEnv("CORS_ORIGIN", "http://localhost:3000"),
		PlatformSecretKey: getEnv("PLATFORM_SECRET_KEY",
			"inventrack-platform-dev-secret-ganti-di-production"),
		AppPublicURL:       getEnv("APP_PUBLIC_URL", "http://localhost:3000"),
		GoogleRedirectBase: getEnv("GOOGLE_REDIRECT_BASE", ""),
	}
	// DSN default menyesuaikan driver.
	if v := os.Getenv("DB_DSN"); v != "" {
		c.DBDSN = v
	} else if c.DBDriver == "mysql" {
		c.DBDSN = "inventrack:inventrack@tcp(localhost:3306)/inventrack_db?parseTime=true"
	} else {
		c.DBDSN = "inventrack.db"
	}
	return c
}

// Validate memeriksa konfigurasi minimum sebelum server menyala,
// agar kesalahan konfigurasi gagal cepat dengan pesan yang jelas.
func (c Config) Validate() error {
	if c.DBDriver != "mysql" && c.DBDriver != "sqlite" {
		return fmt.Errorf("DB_DRIVER tidak dikenal: %q (pilihan: mysql | sqlite)", c.DBDriver)
	}
	if _, err := strconv.Atoi(c.Port); err != nil {
		return fmt.Errorf("PORT tidak valid: %q", c.Port)
	}
	if c.JWTSecret == "" {
		return fmt.Errorf("JWT_SECRET tidak boleh kosong")
	}
	if c.PlatformSecretKey == "" {
		return fmt.Errorf("PLATFORM_SECRET_KEY tidak boleh kosong")
	}
	if c.UploadDir == "" {
		return fmt.Errorf("UPLOAD_DIR tidak boleh kosong")
	}
	return nil
}

func getEnv(key, def string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return def
}

func getEnvInt(key string, def int) int {
	if v := os.Getenv(key); v != "" {
		if n, err := strconv.Atoi(v); err == nil {
			return n
		}
	}
	return def
}

func getEnvBool(key string, def bool) bool {
	if v := os.Getenv(key); v != "" {
		if b, err := strconv.ParseBool(v); err == nil {
			return b
		}
	}
	return def
}
