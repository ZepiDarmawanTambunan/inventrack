-- Migrasi 000009 — SaaS Fase 3: waktu pembuatan akun pengguna
-- Panel Master menampilkan kapan tiap akun dibuat (monitoring akun
-- lintas perusahaan) tetapi tabel users sejak 000001 tidak memiliki
-- kolom waktu — kolom ini menambahkannya dengan pola yang sama
-- seperti tabel lain (nilai bawaan CURRENT_TIMESTAMP untuk baris
-- lama dan untuk sisipan baru yang tidak menyebutkannya)
-- Perhatian: komentar berkas migrasi TIDAK boleh mengandung titik-koma
-- (aturan runner InvenTrack sejak M4)

ALTER TABLE users ADD COLUMN created_at TEXT NOT NULL DEFAULT (CURRENT_TIMESTAMP);
