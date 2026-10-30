-- Migrasi 000007 — SaaS Fase 1: fondasi multi-tenant
-- Satu baris companies mewakili satu perusahaan penyewa (tenant)
-- Semua tabel data tenant mendapat company_id dan baris lama di-backfill
-- ke perusahaan pertama (PT Nusantara Karya, id 1)
-- Indeks unik yang semula global dilonggarkan menjadi per-tenant agar
-- tiap perusahaan boleh memakai kode dan nama yang sama
-- Tabel platform disiapkan sekarang (plans, subscriptions, payments,
-- platform_settings) walau logika billing penuh menyusul di fase berikut
-- Peran puncak tenant berganti nama dari Super Admin menjadi Owner
-- (baris yang sama, pengguna yang sama — hanya namanya yang berubah)
-- Perhatian: komentar berkas migrasi TIDAK boleh mengandung titik-koma
-- (aturan runner InvenTrack sejak M4)

CREATE TABLE companies (
  id BIGINT PRIMARY KEY AUTO_INCREMENT,
  nama TEXT NOT NULL,
  status VARCHAR(20) NOT NULL DEFAULT 'aktif',
  dibuat_pada TEXT NOT NULL DEFAULT (CURRENT_TIMESTAMP)
);

INSERT INTO companies (id, nama, status) VALUES (1, 'PT Nusantara Karya', 'aktif');

ALTER TABLE users ADD COLUMN company_id BIGINT NULL;
ALTER TABLE users ADD COLUMN is_master INTEGER NOT NULL DEFAULT 0;

ALTER TABLE organizations ADD COLUMN company_id BIGINT NOT NULL DEFAULT 1;
ALTER TABLE units ADD COLUMN company_id BIGINT NOT NULL DEFAULT 1;
ALTER TABLE buildings ADD COLUMN company_id BIGINT NOT NULL DEFAULT 1;
ALTER TABLE floors ADD COLUMN company_id BIGINT NOT NULL DEFAULT 1;
ALTER TABLE rooms ADD COLUMN company_id BIGINT NOT NULL DEFAULT 1;
ALTER TABLE warehouses ADD COLUMN company_id BIGINT NOT NULL DEFAULT 1;
ALTER TABLE warehouse_zones ADD COLUMN company_id BIGINT NOT NULL DEFAULT 1;
ALTER TABLE categories ADD COLUMN company_id BIGINT NOT NULL DEFAULT 1;
ALTER TABLE vendors ADD COLUMN company_id BIGINT NOT NULL DEFAULT 1;
ALTER TABLE items ADD COLUMN company_id BIGINT NOT NULL DEFAULT 1;
ALTER TABLE consumable_stocks ADD COLUMN company_id BIGINT NOT NULL DEFAULT 1;
ALTER TABLE activity_logs ADD COLUMN company_id BIGINT NOT NULL DEFAULT 1;
ALTER TABLE evidence_files ADD COLUMN company_id BIGINT NOT NULL DEFAULT 1;
ALTER TABLE goods_receipts ADD COLUMN company_id BIGINT NOT NULL DEFAULT 1;
ALTER TABLE basts ADD COLUMN company_id BIGINT NOT NULL DEFAULT 1;
ALTER TABLE loans ADD COLUMN company_id BIGINT NOT NULL DEFAULT 1;
ALTER TABLE approvals ADD COLUMN company_id BIGINT NOT NULL DEFAULT 1;
ALTER TABLE approval_actions ADD COLUMN company_id BIGINT NOT NULL DEFAULT 1;
ALTER TABLE mutations ADD COLUMN company_id BIGINT NOT NULL DEFAULT 1;
ALTER TABLE mutation_items ADD COLUMN company_id BIGINT NOT NULL DEFAULT 1;
ALTER TABLE disposals ADD COLUMN company_id BIGINT NOT NULL DEFAULT 1;
ALTER TABLE maintenance_tickets ADD COLUMN company_id BIGINT NOT NULL DEFAULT 1;
ALTER TABLE opname_sessions ADD COLUMN company_id BIGINT NOT NULL DEFAULT 1;
ALTER TABLE opname_items ADD COLUMN company_id BIGINT NOT NULL DEFAULT 1;
ALTER TABLE notifications ADD COLUMN company_id BIGINT NOT NULL DEFAULT 1;
ALTER TABLE notification_settings ADD COLUMN company_id BIGINT NOT NULL DEFAULT 1;
ALTER TABLE roles ADD COLUMN company_id BIGINT NOT NULL DEFAULT 1;
ALTER TABLE settings ADD COLUMN company_id BIGINT NOT NULL DEFAULT 1;

CREATE INDEX idx_users_company ON users (company_id);
CREATE INDEX idx_items_company ON items (company_id);
CREATE INDEX idx_roles_company ON roles (company_id);
CREATE INDEX idx_settings_company ON settings (company_id);

ALTER TABLE categories DROP INDEX name;
ALTER TABLE categories ADD UNIQUE KEY uq_categories_company_name (company_id, name);
ALTER TABLE rooms DROP INDEX code;
ALTER TABLE rooms ADD UNIQUE KEY uq_rooms_company_code (company_id, code);
ALTER TABLE warehouses DROP INDEX code;
ALTER TABLE warehouses ADD UNIQUE KEY uq_warehouses_company_code (company_id, code);
ALTER TABLE items DROP INDEX code;
ALTER TABLE items ADD UNIQUE KEY uq_items_company_code (company_id, code);
ALTER TABLE consumable_stocks DROP INDEX code;
ALTER TABLE consumable_stocks ADD UNIQUE KEY uq_stocks_company_code (company_id, code);
ALTER TABLE roles DROP INDEX name;
ALTER TABLE roles ADD UNIQUE KEY uq_roles_company_name (company_id, name);
ALTER TABLE settings DROP INDEX setting_key;
ALTER TABLE settings ADD UNIQUE KEY uq_settings_company_key (company_id, setting_key);

UPDATE users SET company_id = 1 WHERE company_id IS NULL;
UPDATE roles SET name = 'Owner' WHERE name = 'Super Admin';
UPDATE users SET role = 'Owner' WHERE role = 'Super Admin';
UPDATE users SET extra_role = 'Owner' WHERE extra_role = 'Super Admin';

CREATE TABLE plans (
  id BIGINT PRIMARY KEY AUTO_INCREMENT,
  nama VARCHAR(128) NOT NULL,
  durasi_bulan INTEGER NOT NULL DEFAULT 1,
  harga BIGINT NOT NULL DEFAULT 0,
  keterangan TEXT,
  aktif INTEGER NOT NULL DEFAULT 1,
  urutan INTEGER NOT NULL DEFAULT 0,
  dibuat_pada TEXT NOT NULL DEFAULT (CURRENT_TIMESTAMP)
);

CREATE TABLE subscriptions (
  id BIGINT PRIMARY KEY AUTO_INCREMENT,
  company_id BIGINT NOT NULL,
  plan_id BIGINT NULL,
  jenis VARCHAR(20) NOT NULL DEFAULT 'trial',
  status VARCHAR(20) NOT NULL DEFAULT 'aktif',
  mulai TEXT NOT NULL DEFAULT (CURRENT_TIMESTAMP),
  berakhir TEXT NOT NULL DEFAULT (CURRENT_TIMESTAMP),
  dibuat_pada TEXT NOT NULL DEFAULT (CURRENT_TIMESTAMP)
);

CREATE INDEX idx_subscriptions_company ON subscriptions (company_id);

CREATE TABLE payments (
  id BIGINT PRIMARY KEY AUTO_INCREMENT,
  company_id BIGINT NOT NULL,
  plan_id BIGINT NULL,
  order_id VARCHAR(64) NOT NULL UNIQUE,
  jumlah BIGINT NOT NULL DEFAULT 0,
  status VARCHAR(20) NOT NULL DEFAULT 'pending',
  snap_token TEXT,
  payload TEXT,
  paid_at TEXT NULL,
  dibuat_pada TEXT NOT NULL DEFAULT (CURRENT_TIMESTAMP)
);

CREATE INDEX idx_payments_company ON payments (company_id);

CREATE TABLE platform_settings (
  kunci VARCHAR(128) PRIMARY KEY,
  nilai_terenkripsi TEXT,
  diperbarui TEXT NOT NULL DEFAULT (CURRENT_TIMESTAMP)
);
