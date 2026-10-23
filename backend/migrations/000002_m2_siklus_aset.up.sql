-- 000002_m2_siklus_aset.up.sql — Milestone 2: siklus aset inti.
-- Bukti unggahan, penerimaan barang masuk (GR), BAST, peminjaman,
-- serta kolom benang merah GR & label sementara pada items.

ALTER TABLE items ADD COLUMN gr_ref VARCHAR(32) NOT NULL DEFAULT ('');
ALTER TABLE items ADD COLUMN label_temp INTEGER NOT NULL DEFAULT 0;
ALTER TABLE items ADD COLUMN label_temp_note TEXT;

CREATE TABLE IF NOT EXISTS evidence_files (
  id BIGINT PRIMARY KEY AUTO_INCREMENT,
  ref_type VARCHAR(32) NOT NULL,          -- items | goods_receipts | basts | loans
  ref_id VARCHAR(128) NOT NULL,           -- kode aset / no GR / no BAST / no pinjaman
  kind VARCHAR(64) NOT NULL,              -- foto_penerimaan | surat_jalan | foto_label | ...
  file_name VARCHAR(255) NOT NULL,
  file_path VARCHAR(512) NOT NULL,
  content_type VARCHAR(128) NOT NULL DEFAULT (''),
  size_bytes BIGINT NOT NULL DEFAULT 0,
  asset_code VARCHAR(32) NOT NULL DEFAULT (''),
  note TEXT,
  uploaded_by_id INTEGER,
  uploaded_by_name VARCHAR(128) NOT NULL DEFAULT (''),
  created_at TEXT NOT NULL DEFAULT (CURRENT_TIMESTAMP));

CREATE TABLE IF NOT EXISTS goods_receipts (
  id BIGINT PRIMARY KEY AUTO_INCREMENT,
  gr_no VARCHAR(32) NOT NULL UNIQUE,
  po_no VARCHAR(64) NOT NULL, sender TEXT NOT NULL DEFAULT (''),
  item_name TEXT NOT NULL, category VARCHAR(128) NOT NULL DEFAULT (''),
  kind VARCHAR(32) NOT NULL,              -- habis_pakai | aset_baru
  stock_code VARCHAR(32) NOT NULL DEFAULT (''),
  warehouse_code VARCHAR(64) NOT NULL DEFAULT (''),
  qty_ordered INTEGER NOT NULL DEFAULT 0,
  qty_received INTEGER NOT NULL DEFAULT 0,
  qty_rejected INTEGER NOT NULL DEFAULT 0,
  qty_remaining INTEGER NOT NULL DEFAULT 0,
  po_status VARCHAR(32) NOT NULL DEFAULT ('Tuntas'),  -- Tuntas | Belum Tuntas
  registered_item_id INTEGER,
  registered_count INTEGER NOT NULL DEFAULT 0,
  note TEXT,
  created_by_id INTEGER,
  created_by_name VARCHAR(128) NOT NULL DEFAULT (''),
  created_at TEXT NOT NULL DEFAULT (CURRENT_TIMESTAMP));

CREATE TABLE IF NOT EXISTS basts (
  id BIGINT PRIMARY KEY AUTO_INCREMENT,
  bast_no VARCHAR(32) NOT NULL UNIQUE,
  item_id INTEGER NOT NULL, item_code VARCHAR(32) NOT NULL DEFAULT (''),
  kind VARCHAR(32) NOT NULL,              -- penyerahan | mutasi | peminjaman
  from_party TEXT NOT NULL DEFAULT (''), to_party TEXT NOT NULL DEFAULT (''),
  to_location_code VARCHAR(64) NOT NULL DEFAULT (''),
  bast_date VARCHAR(16) NOT NULL DEFAULT (''), note TEXT,
  status VARCHAR(32) NOT NULL DEFAULT ('Terbit'),
  evidence_condition_id INTEGER, evidence_serial_id INTEGER,
  created_by_id INTEGER,
  created_by_name VARCHAR(128) NOT NULL DEFAULT (''),
  created_at TEXT NOT NULL DEFAULT (CURRENT_TIMESTAMP));

CREATE TABLE IF NOT EXISTS loans (
  id BIGINT PRIMARY KEY AUTO_INCREMENT,
  loan_no VARCHAR(32) NOT NULL UNIQUE,
  item_id INTEGER NOT NULL, item_code VARCHAR(32) NOT NULL DEFAULT (''),
  borrower TEXT NOT NULL DEFAULT (''), borrower_unit TEXT NOT NULL DEFAULT (''),
  due_date VARCHAR(16) NOT NULL DEFAULT (''), purpose TEXT,
  status VARCHAR(32) NOT NULL DEFAULT ('Menunggu Persetujuan'),
  approved_by VARCHAR(128) NOT NULL DEFAULT (''),
  bast_no VARCHAR(32) NOT NULL DEFAULT (''),
  checkout_evidence_id INTEGER, return_evidence_id INTEGER,
  checkout_at VARCHAR(32) NOT NULL DEFAULT (''),
  returned_at VARCHAR(32) NOT NULL DEFAULT (''),
  late_days INTEGER NOT NULL DEFAULT 0,
  created_by_id INTEGER,
  created_by_name VARCHAR(128) NOT NULL DEFAULT (''),
  created_at TEXT NOT NULL DEFAULT (CURRENT_TIMESTAMP));
