-- Migrasi 000010 (turun) — membalikkan penambahan Fase 4:
-- tabel tiket pengaduan dibuang beserta utasnya dan tautan akun
-- Google pada pengguna dilepas lagi
-- Perhatian: komentar berkas migrasi TIDAK boleh mengandung titik-koma
-- (aturan runner InvenTrack sejak M4)

DROP TABLE ticket_messages;
DROP TABLE tickets;
ALTER TABLE users DROP COLUMN google_sub;
