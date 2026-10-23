-- 000004_m4_audit_laporan.up.sql — Milestone 4: stock opname/audit,
-- outbox notifikasi + pengaturan pemicu, peran tambahan pengguna
-- (unit kecil), dan penanggung jawab ruangan/gudang untuk DBR.
-- Struktur saja (data contoh tetap urusan seeder).

-- Peran tambahan: satu pengguna boleh memegang peran kedua di unit
-- kecil (mis. Admin Inventaris merangkap penanggung jawab gudang).
-- Pemisahan tugas pengusul vs penyetuju TIDAK ikut digabung: tetap
-- ditegakkan per pengguna di mesin persetujuan (service).
ALTER TABLE users ADD COLUMN extra_role VARCHAR(64) NOT NULL DEFAULT ('');

-- Penanggung jawab ruangan/gudang — tampil di DBR (Daftar Barang
-- Ruangan). Bila kosong, laporan mengambil penanggung jawab dari
-- barang yang tercatat di lokasi itu.
ALTER TABLE rooms ADD COLUMN custodian TEXT;
ALTER TABLE warehouses ADD COLUMN custodian TEXT;

CREATE TABLE IF NOT EXISTS opname_sessions (
  id BIGINT PRIMARY KEY AUTO_INCREMENT,
  opname_no VARCHAR(32) NOT NULL UNIQUE,       -- OPN-<tahun>-<urut 3 digit>
  title TEXT NOT NULL,
  scope_type VARCHAR(16) NOT NULL DEFAULT ('semua'), -- lokasi | unit | semua
  scope_location_code VARCHAR(64) NOT NULL DEFAULT (''),
  scope_unit_id INTEGER,
  audit_date VARCHAR(16) NOT NULL DEFAULT (''),
  leader_id INTEGER,                            -- petugas pemimpin (Auditor)
  leader_name VARCHAR(128) NOT NULL DEFAULT (''),
  status VARCHAR(16) NOT NULL DEFAULT ('Draf'), -- Draf | Final
  ba_no VARCHAR(32) NOT NULL DEFAULT (''),      -- BAO-<tahun>-<urut 4 digit>, terbit saat finalisasi
  finalized_by VARCHAR(128) NOT NULL DEFAULT (''),
  finalized_at VARCHAR(32) NOT NULL DEFAULT (''),
  created_by_id INTEGER,
  created_by_name VARCHAR(128) NOT NULL DEFAULT (''),
  created_at TEXT NOT NULL DEFAULT (CURRENT_TIMESTAMP));

CREATE TABLE IF NOT EXISTS opname_items (
  id BIGINT PRIMARY KEY AUTO_INCREMENT,
  session_id BIGINT NOT NULL,
  item_id INTEGER NOT NULL,
  item_code VARCHAR(32) NOT NULL DEFAULT (''),
  location_code VARCHAR(64) NOT NULL DEFAULT (''), -- potret lokasi saat sesi dibuat
  check_status VARCHAR(32) NOT NULL DEFAULT ('Belum Dicek'), -- Ditemukan | Tidak Ditemukan | Selisih Kondisi
  condition_found VARCHAR(64) NOT NULL DEFAULT (''),         -- kondisi fisik saat ditemukan (untuk Selisih Kondisi)
  note TEXT,
  evidence_id BIGINT,                           -- foto temuan / foto lokasi kosong
  checked_by_name VARCHAR(128) NOT NULL DEFAULT (''), -- siapa terakhir memeriksa (boleh berganti shift)
  checked_at VARCHAR(32) NOT NULL DEFAULT (''),
  created_at TEXT NOT NULL DEFAULT (CURRENT_TIMESTAMP));

-- Outbox notifikasi: setiap peristiwa membuat BARIS di sini. Pengiriman
-- keluar (WhatsApp/Email) TIDAK dilakukan dari aplikasi ini — belum ada
-- kredensial Fonnte/SMTP — status mencatat kejujuran itu: kanal internal
-- "Tercatat", kanal WA/Email "Menunggu Pengiriman" di outbox.
CREATE TABLE IF NOT EXISTS notifications (
  id BIGINT PRIMARY KEY AUTO_INCREMENT,
  event_type VARCHAR(64) NOT NULL,              -- persetujuan_menunggu | peminjaman_terlambat | stok_menipis | garansi_mendekati_habis | jadwal_perawatan | jadwal_opname | laporan_rusak
  title TEXT NOT NULL,
  body TEXT,
  recipient_role VARCHAR(64) NOT NULL DEFAULT (''), -- penerima berdasarkan peran
  recipient_user_id INTEGER,                        -- atau penerima per pengguna (opsional)
  channel VARCHAR(16) NOT NULL DEFAULT ('internal'), -- internal | whatsapp | email
  status VARCHAR(32) NOT NULL DEFAULT ('Tercatat'),  -- Tercatat | Menunggu Pengiriman | Dibaca
  ref_type VARCHAR(32) NOT NULL DEFAULT (''),
  ref_id VARCHAR(128) NOT NULL DEFAULT (''),
  read_at VARCHAR(32) NOT NULL DEFAULT (''),
  created_at TEXT NOT NULL DEFAULT (CURRENT_TIMESTAMP));

-- Pengaturan pemicu notifikasi (toggle per pemicu & kanal). Baris
-- bawaan dibuat service saat pertama dipakai (PastikanPengaturan) —
-- ia pengaturan sistem, bukan data contoh, jadi bukan urusan seeder.
CREATE TABLE IF NOT EXISTS notification_settings (
  id BIGINT PRIMARY KEY AUTO_INCREMENT,
  event_type VARCHAR(64) NOT NULL UNIQUE,
  label VARCHAR(128) NOT NULL DEFAULT (''),
  channel VARCHAR(16) NOT NULL DEFAULT ('internal'),
  enabled INTEGER NOT NULL DEFAULT 1);
