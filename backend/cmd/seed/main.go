// Perintah seeder InvenTrack: mengisi data contoh kanonik prototipe.
//
//	go run ./cmd/seed
//
// Seeder TERPISAH dari migrasi: migrasi mengelola struktur, seeder
// mengelola data contoh. Seeder idempoten — berjalan hanya bila tabel
// pengguna masih kosong, jadi aman dijalankan berulang.
package main

import (
	"log/slog"
	"os"

	"inventrack/backend/internal/config"
	"inventrack/backend/internal/database"
)

func main() {
	cfg := config.Load()
	gdb, err := database.Open(cfg.DBDriver, cfg.DBDSN)
	if err != nil {
		slog.Error("database", "error", err)
		os.Exit(1)
	}
	sqlDB, err := database.SQLDB(gdb)
	if err != nil {
		slog.Error("database", "error", err)
		os.Exit(1)
	}
	defer sqlDB.Close()

	// Pastikan struktur ada dulu (migrasi), baru isi data (seed).
	if err := database.MigrateUp(sqlDB, cfg.DBDriver); err != nil {
		slog.Error("migrasi", "error", err)
		os.Exit(1)
	}
	if err := database.Seed(sqlDB); err != nil {
		slog.Error("seed", "error", err)
		os.Exit(1)
	}
	slog.Info("seed selesai (atau dilewati karena data sudah ada)")
}
