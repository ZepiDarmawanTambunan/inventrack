// Package migrations menampung berkas migrasi skema berversi InvenTrack.
//
// Pola penamaan mengikuti gaya golang-migrate:
//
//	000001_init_schema.up.sql / 000001_init_schema.down.sql
//	000002_m2_siklus_aset.up.sql / .down.sql
//	000003_m3_persetujuan.up.sql / .down.sql
//	000004_m4_audit_laporan.up.sql / .down.sql
//	000005_dinamis_pengaturan.up.sql / .down.sql
//
// Berkas disematkan ke biner lewat embed.FS dan dijalankan oleh runner
// migrasi di internal/database (mencatat versi di tabel schema_migrations).
// PENTING: migrasi = struktur saja. Data contoh diisi oleh seeder terpisah
// (cmd/seed) — jangan pernah menaruh INSERT data contoh di berkas migrasi.
package migrations

import "embed"

// FS berisi seluruh berkas .sql migrasi.
//
//go:embed *.sql
var FS embed.FS
