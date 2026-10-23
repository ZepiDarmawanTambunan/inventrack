-- 000002_m2_siklus_aset.down.sql — membatalkan skema M2.
DROP TABLE IF EXISTS loans;
DROP TABLE IF EXISTS basts;
DROP TABLE IF EXISTS goods_receipts;
DROP TABLE IF EXISTS evidence_files;
ALTER TABLE items DROP COLUMN label_temp_note;
ALTER TABLE items DROP COLUMN label_temp;
ALTER TABLE items DROP COLUMN gr_ref;
