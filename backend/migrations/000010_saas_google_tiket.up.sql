-- Migrasi 000010 — SaaS Fase 4: Login dengan Google & tiket pengaduan
-- Dua tambahan yang saling bebas:
-- (1) users.google_sub — pengenal subjek (sub) akun Google yang
-- tertaut ke pengguna, diisi saat pertama kali masuk lewat Google
-- (NULL untuk akun yang belum pernah menautkan Google)
-- (2) tickets + ticket_messages — tiket pengaduan perusahaan (tenant)
-- kepada Master platform beserta utas pesannya: owner/master/sistem
-- Perhatian: komentar berkas migrasi TIDAK boleh mengandung titik-koma
-- (aturan runner InvenTrack sejak M4)

ALTER TABLE users ADD COLUMN google_sub VARCHAR(255) NULL;
CREATE INDEX idx_users_google_sub ON users (google_sub);

CREATE TABLE tickets (
  id BIGINT PRIMARY KEY AUTO_INCREMENT,
  company_id BIGINT NOT NULL,
  dibuat_oleh BIGINT NOT NULL,
  kategori VARCHAR(30) NOT NULL,
  prioritas VARCHAR(20) NOT NULL DEFAULT 'Sedang',
  judul TEXT NOT NULL,
  status VARCHAR(20) NOT NULL DEFAULT 'baru',
  progres INTEGER NOT NULL DEFAULT 0,
  dibuat_pada TEXT NOT NULL DEFAULT (CURRENT_TIMESTAMP),
  diperbarui_pada TEXT NOT NULL DEFAULT (CURRENT_TIMESTAMP),
  ditutup_pada TEXT NULL
);
CREATE INDEX idx_tickets_company ON tickets (company_id, status);
CREATE INDEX idx_tickets_status ON tickets (status);

CREATE TABLE ticket_messages (
  id BIGINT PRIMARY KEY AUTO_INCREMENT,
  ticket_id BIGINT NOT NULL,
  pengirim_id BIGINT NULL,
  sisi VARCHAR(10) NOT NULL,
  isi TEXT NOT NULL,
  dibuat_pada TEXT NOT NULL DEFAULT (CURRENT_TIMESTAMP)
);
CREATE INDEX idx_ticket_messages_ticket ON ticket_messages (ticket_id, id);
