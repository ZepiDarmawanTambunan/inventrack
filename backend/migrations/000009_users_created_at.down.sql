-- Migrasi 000009 (turun) — membalikkan penambahan Fase 3 panel Master
-- Perhatian: komentar berkas migrasi TIDAK boleh mengandung titik-koma
-- (aturan runner InvenTrack sejak M4)

ALTER TABLE users DROP COLUMN created_at;
