// Perintah migrasi skema InvenTrack (modern style, gaya golang-migrate).
//
//	go run ./cmd/migrate up       # terapkan semua migrasi yang belum jalan
//	go run ./cmd/migrate down     # turunkan satu versi teratas
//	go run ./cmd/migrate version  # tampilkan versi skema saat ini
//
// Migrasi juga berjalan otomatis saat server start (untuk dev), tetapi
// perintah terpisah ini yang dipakai untuk deployment & verifikasi.
package main

import (
	"fmt"
	"log/slog"
	"os"

	"inventrack/backend/internal/config"
	"inventrack/backend/internal/database"
)

func main() {
	if len(os.Args) < 2 {
		fmt.Println("pakai: migrate up|down|version")
		os.Exit(2)
	}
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

	switch os.Args[1] {
	case "up":
		err = database.MigrateUp(sqlDB, cfg.DBDriver)
	case "down":
		err = database.MigrateDown(sqlDB, cfg.DBDriver)
	case "version":
		// hanya baca
	default:
		fmt.Println("perintah tidak dikenal:", os.Args[1])
		os.Exit(2)
	}
	if err != nil {
		slog.Error("migrasi", "error", err)
		os.Exit(1)
	}
	ver, dirty, err := database.SchemaVersion(sqlDB)
	if err != nil {
		slog.Error("baca versi", "error", err)
		os.Exit(1)
	}
	fmt.Printf("versi skema: %d (dirty: %v)\n", ver, dirty)
}
