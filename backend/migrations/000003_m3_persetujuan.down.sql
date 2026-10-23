-- 000003_m3_persetujuan.down.sql — batalkan migrasi M3 (satu langkah).

DROP TABLE IF EXISTS maintenance_tickets;
DROP TABLE IF EXISTS disposals;
DROP TABLE IF EXISTS mutation_items;
DROP TABLE IF EXISTS mutations;
DROP TABLE IF EXISTS approval_actions;
DROP TABLE IF EXISTS approvals;
ALTER TABLE loans DROP COLUMN approval_id;
ALTER TABLE items DROP COLUMN warranty_until;
