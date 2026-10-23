// Package database membuka koneksi database lewat GORM.
//
// Skema TIDAK dikelola GORM: AutoMigrate sengaja tidak dipakai. Skema hidup
// sebagai berkas migrasi .sql berversi di backend/migrations/ dan dijalankan
// runner di migrate.go (gaya golang-migrate, tabel schema_migrations) —
// supaya perubahan skema terkontrol, bisa di-review, dan punya jalur turun
// (down). GORM di sini murni lapisan akses data untuk repository.
//
// Driver utama: MySQL 8. SQLite hanya untuk tes cepat lokal.
package database

import (
	"database/sql"
	"fmt"

	"gorm.io/driver/mysql"
	"gorm.io/driver/sqlite"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

// Open membuka koneksi GORM sesuai driver ("mysql" utama, "sqlite" tes).
func Open(driver, dsn string) (*gorm.DB, error) {
	var dialector gorm.Dialector
	switch driver {
	case "mysql":
		dialector = mysql.Open(dsn)
	case "sqlite":
		dialector = sqlite.Open(dsn)
	default:
		return nil, fmt.Errorf("driver tidak dikenal: %q", driver)
	}
	db, err := gorm.Open(dialector, &gorm.Config{
		Logger: logger.Default.LogMode(logger.Warn),
	})
	if err != nil {
		return nil, fmt.Errorf("buka database: %w", err)
	}
	sqlDB, err := db.DB()
	if err != nil {
		return nil, err
	}
	if driver == "sqlite" {
		// SQLite hanya aman dengan satu koneksi tulis pada satu waktu.
		sqlDB.SetMaxOpenConns(1)
		if _, err := sqlDB.Exec("PRAGMA foreign_keys = ON"); err != nil {
			return nil, err
		}
	}
	if err := sqlDB.Ping(); err != nil {
		return nil, fmt.Errorf("ping database: %w", err)
	}
	return db, nil
}

// SQLDB mengambil *sql.DB dari GORM — dipakai runner migrasi & seeder,
// dua komponen yang memang bekerja di tingkat SQL mentah.
func SQLDB(db *gorm.DB) (*sql.DB, error) { return db.DB() }
