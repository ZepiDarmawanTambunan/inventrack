-- 000004_m4_audit_laporan.down.sql — batalkan migrasi M4 (satu langkah).

DROP TABLE IF EXISTS notification_settings;
DROP TABLE IF EXISTS notifications;
DROP TABLE IF EXISTS opname_items;
DROP TABLE IF EXISTS opname_sessions;
ALTER TABLE warehouses DROP COLUMN custodian;
ALTER TABLE rooms DROP COLUMN custodian;
ALTER TABLE users DROP COLUMN extra_role;
