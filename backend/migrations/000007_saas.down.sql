-- Turun 000007 — batalkan fondasi SaaS Fase 1
-- Mengembalikan skema ke keadaan 000006 (satu perusahaan implisit)
-- Catatan: penurunan ini memang ditujukan untuk database uji/segar —
-- mengembalikan indeks unik global akan gagal bila data multi-tenant
-- dengan kode/nama yang sama antar perusahaan sudah terlanjur ada
-- Perhatian: komentar berkas migrasi TIDAK boleh mengandung titik-koma

DROP TABLE IF EXISTS platform_settings;
DROP TABLE IF EXISTS payments;
DROP TABLE IF EXISTS subscriptions;
DROP TABLE IF EXISTS plans;

UPDATE roles SET name = 'Super Admin' WHERE name = 'Owner';
UPDATE users SET role = 'Super Admin' WHERE role = 'Owner';
UPDATE users SET extra_role = 'Super Admin' WHERE extra_role = 'Owner';

ALTER TABLE settings DROP INDEX uq_settings_company_key;
ALTER TABLE settings ADD UNIQUE KEY setting_key (setting_key);
ALTER TABLE roles DROP INDEX uq_roles_company_name;
ALTER TABLE roles ADD UNIQUE KEY name (name);
ALTER TABLE consumable_stocks DROP INDEX uq_stocks_company_code;
ALTER TABLE consumable_stocks ADD UNIQUE KEY code (code);
ALTER TABLE items DROP INDEX uq_items_company_code;
ALTER TABLE items ADD UNIQUE KEY code (code);
ALTER TABLE warehouses DROP INDEX uq_warehouses_company_code;
ALTER TABLE warehouses ADD UNIQUE KEY code (code);
ALTER TABLE rooms DROP INDEX uq_rooms_company_code;
ALTER TABLE rooms ADD UNIQUE KEY code (code);
ALTER TABLE categories DROP INDEX uq_categories_company_name;
ALTER TABLE categories ADD UNIQUE KEY name (name);

DROP INDEX idx_settings_company ON settings;
DROP INDEX idx_roles_company ON roles;
DROP INDEX idx_items_company ON items;
DROP INDEX idx_users_company ON users;

ALTER TABLE settings DROP COLUMN company_id;
ALTER TABLE roles DROP COLUMN company_id;
ALTER TABLE notification_settings DROP COLUMN company_id;
ALTER TABLE notifications DROP COLUMN company_id;
ALTER TABLE opname_items DROP COLUMN company_id;
ALTER TABLE opname_sessions DROP COLUMN company_id;
ALTER TABLE maintenance_tickets DROP COLUMN company_id;
ALTER TABLE disposals DROP COLUMN company_id;
ALTER TABLE mutation_items DROP COLUMN company_id;
ALTER TABLE mutations DROP COLUMN company_id;
ALTER TABLE approval_actions DROP COLUMN company_id;
ALTER TABLE approvals DROP COLUMN company_id;
ALTER TABLE loans DROP COLUMN company_id;
ALTER TABLE basts DROP COLUMN company_id;
ALTER TABLE goods_receipts DROP COLUMN company_id;
ALTER TABLE evidence_files DROP COLUMN company_id;
ALTER TABLE activity_logs DROP COLUMN company_id;
ALTER TABLE consumable_stocks DROP COLUMN company_id;
ALTER TABLE items DROP COLUMN company_id;
ALTER TABLE vendors DROP COLUMN company_id;
ALTER TABLE categories DROP COLUMN company_id;
ALTER TABLE warehouse_zones DROP COLUMN company_id;
ALTER TABLE warehouses DROP COLUMN company_id;
ALTER TABLE rooms DROP COLUMN company_id;
ALTER TABLE floors DROP COLUMN company_id;
ALTER TABLE buildings DROP COLUMN company_id;
ALTER TABLE units DROP COLUMN company_id;
ALTER TABLE organizations DROP COLUMN company_id;
ALTER TABLE users DROP COLUMN is_master;
ALTER TABLE users DROP COLUMN company_id;

DROP TABLE IF EXISTS companies;
