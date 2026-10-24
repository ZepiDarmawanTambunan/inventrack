-- 000005_dinamis_pengaturan.up.sql — Paket Dinamis: tabel settings
-- menampung pengaturan yang sebelumnya menempel di kode (ambang nilai
-- persetujuan, jumlah jenjang per jenis pengajuan, profil organisasi
-- untuk kop dokumen cetak, template isi notifikasi, ambang hari
-- pengingat garansi). Struktur saja — nilai bawaan hidup di registri
-- kode SettingsService dan baris di tabel ini hanya lahir saat Super
-- Admin mengubah nilai lewat PUT /api/v1/settings, meniru pola lazy
-- notification_settings pada migrasi 000004.
-- Profil organisasi disimpan sebagai kunci org.* di tabel ini, bukan
-- kolom di tabel organizations, karena organizations adalah struktur
-- induk unit kerja sedangkan kop adalah profil tampilan dokumen —
-- satu mekanisme pengaturan, satu jalur validasi dan pencatatan log.

CREATE TABLE IF NOT EXISTS settings (
  id BIGINT PRIMARY KEY AUTO_INCREMENT,
  setting_key VARCHAR(128) NOT NULL UNIQUE,
  setting_value TEXT,
  value_type VARCHAR(32) NOT NULL DEFAULT ('teks'),
  description TEXT,
  updated_by VARCHAR(128) NOT NULL DEFAULT (''),
  updated_at TEXT NOT NULL DEFAULT (CURRENT_TIMESTAMP));
