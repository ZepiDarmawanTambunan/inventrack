-- 000003_m3_persetujuan.up.sql — Milestone 3: persetujuan berjenjang &
-- pemisahan tugas, migrasi/mutasi massal, penghapusan aset, dan
-- perawatan/servis. Struktur saja (data contoh tetap urusan seeder).

-- Tanggal akhir garansi per aset — dasar daftar pengingat garansi
-- "mendekati habis 90/30/7 hari" pada modul Perawatan.
ALTER TABLE items ADD COLUMN warranty_until VARCHAR(16) NOT NULL DEFAULT ('');
-- Peminjaman M3 terhubung ke pengajuan persetujuan generiknya.
ALTER TABLE loans ADD COLUMN approval_id BIGINT;

CREATE TABLE IF NOT EXISTS approvals (
  id BIGINT PRIMARY KEY AUTO_INCREMENT,
  approval_no VARCHAR(32) NOT NULL UNIQUE,
  kind VARCHAR(32) NOT NULL,             -- Peminjaman | Mutasi | Penghapusan | Serah Terima
  ref_type VARCHAR(32) NOT NULL,          -- loans | mutations | disposals | basts
  ref_id BIGINT NOT NULL,
  title TEXT NOT NULL,
  applicant_id INTEGER,
  applicant_name VARCHAR(128) NOT NULL DEFAULT (''),
  applicant_unit_id INTEGER,
  total_value BIGINT NOT NULL DEFAULT 0,  -- total nilai buku objek pengajuan
  stage INTEGER NOT NULL DEFAULT 1,       -- jenjang yang sedang berjalan
  stages_total INTEGER NOT NULL DEFAULT 1,
  current_role VARCHAR(64) NOT NULL DEFAULT (''), -- peran penanggung jenjang berjalan
  status VARCHAR(32) NOT NULL DEFAULT ('Menunggu'), -- Menunggu | Disetujui | Ditolak
  reject_reason TEXT,
  last_decided_by VARCHAR(128) NOT NULL DEFAULT (''),
  last_decided_at VARCHAR(32) NOT NULL DEFAULT (''),
  created_at TEXT NOT NULL DEFAULT (CURRENT_TIMESTAMP));

CREATE TABLE IF NOT EXISTS approval_actions (
  id BIGINT PRIMARY KEY AUTO_INCREMENT,
  approval_id BIGINT NOT NULL,
  stage INTEGER NOT NULL,
  actor_id INTEGER,
  actor_name VARCHAR(128) NOT NULL DEFAULT (''),
  actor_role VARCHAR(64) NOT NULL DEFAULT (''),
  decision VARCHAR(32) NOT NULL,          -- Disetujui | Ditolak
  note TEXT,
  created_at TEXT NOT NULL DEFAULT (CURRENT_TIMESTAMP));

CREATE TABLE IF NOT EXISTS mutations (
  id BIGINT PRIMARY KEY AUTO_INCREMENT,
  mutation_no VARCHAR(32) NOT NULL UNIQUE,
  title TEXT NOT NULL,
  to_location_code VARCHAR(64) NOT NULL,
  schedule_date VARCHAR(16) NOT NULL DEFAULT (''),
  note TEXT,
  status VARCHAR(32) NOT NULL DEFAULT ('Menunggu Persetujuan'), -- | Disetujui | Ditolak | Dieksekusi
  approval_id BIGINT,
  bast_no VARCHAR(32) NOT NULL DEFAULT (''), -- nomor Berita Acara Mutasi (terbit saat eksekusi)
  executed_at VARCHAR(32) NOT NULL DEFAULT (''),
  total_value BIGINT NOT NULL DEFAULT 0,
  created_by_id INTEGER,
  created_by_name VARCHAR(128) NOT NULL DEFAULT (''),
  created_at TEXT NOT NULL DEFAULT (CURRENT_TIMESTAMP));

CREATE TABLE IF NOT EXISTS mutation_items (
  id BIGINT PRIMARY KEY AUTO_INCREMENT,
  mutation_id BIGINT NOT NULL,
  item_id INTEGER NOT NULL,
  item_code VARCHAR(32) NOT NULL DEFAULT (''),
  from_location_code VARCHAR(64) NOT NULL DEFAULT (''),
  to_location_code VARCHAR(64) NOT NULL DEFAULT (''),
  evidence_id BIGINT,                      -- foto verifikasi penempatan
  created_at TEXT NOT NULL DEFAULT (CURRENT_TIMESTAMP));

CREATE TABLE IF NOT EXISTS disposals (
  id BIGINT PRIMARY KEY AUTO_INCREMENT,
  disposal_no VARCHAR(32) NOT NULL UNIQUE,
  item_id INTEGER NOT NULL,
  item_code VARCHAR(32) NOT NULL DEFAULT (''),
  reason VARCHAR(64) NOT NULL,             -- Rusak Berat | Hilang | Usang | Tidak Ekonomis Diperbaiki | Dijual / Lelang
  note TEXT,
  book_value BIGINT NOT NULL DEFAULT 0,    -- potret nilai buku saat diusulkan
  status VARCHAR(32) NOT NULL DEFAULT ('Menunggu Persetujuan'), -- | Ditolak | BA Terbit
  approval_id BIGINT,
  ba_no VARCHAR(32) NOT NULL DEFAULT (''), -- nomor Berita Acara Penghapusan
  evidence_last_id BIGINT,                 -- foto kondisi terakhir (wajib)
  evidence_destruction_id BIGINT,          -- foto pemusnahan/lelang (wajib-bersyarat)
  created_by_id INTEGER,
  created_by_name VARCHAR(128) NOT NULL DEFAULT (''),
  created_at TEXT NOT NULL DEFAULT (CURRENT_TIMESTAMP));

CREATE TABLE IF NOT EXISTS maintenance_tickets (
  id BIGINT PRIMARY KEY AUTO_INCREMENT,
  ticket_no VARCHAR(32) NOT NULL UNIQUE,
  item_id INTEGER NOT NULL,
  item_code VARCHAR(32) NOT NULL DEFAULT (''),
  kind VARCHAR(32) NOT NULL,               -- servis_berkala | kalibrasi | perbaikan
  vendor_id INTEGER,
  vendor_name VARCHAR(128) NOT NULL DEFAULT (''),
  description TEXT,
  schedule_date VARCHAR(16) NOT NULL DEFAULT (''),
  status VARCHAR(32) NOT NULL DEFAULT ('Dalam Perbaikan'), -- | Selesai
  cost BIGINT NOT NULL DEFAULT 0,
  item_status_before VARCHAR(64) NOT NULL DEFAULT (''),
  evidence_before_id BIGINT,               -- foto sebelum (wajib)
  evidence_after_id BIGINT,                -- foto sesudah (wajib saat penutupan)
  invoice_evidence_id BIGINT,              -- invoice vendor (wajib saat penutupan)
  cert_evidence_id BIGINT,                 -- sertifikat kalibrasi (wajib-bersyarat: jenis kalibrasi)
  started_at VARCHAR(32) NOT NULL DEFAULT (''),
  closed_at VARCHAR(32) NOT NULL DEFAULT (''),
  created_by_id INTEGER,
  created_by_name VARCHAR(128) NOT NULL DEFAULT (''),
  created_at TEXT NOT NULL DEFAULT (CURRENT_TIMESTAMP));
