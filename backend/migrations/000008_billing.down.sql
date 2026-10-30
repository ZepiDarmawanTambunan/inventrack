-- Migrasi 000008 (turun) — membalikkan penambahan Fase 2 billing
-- Perhatian: komentar berkas migrasi TIDAK boleh mengandung titik-koma
-- (aturan runner InvenTrack sejak M4)

DROP INDEX idx_subscriptions_payment ON subscriptions;
ALTER TABLE subscriptions DROP COLUMN payment_id;
ALTER TABLE payments DROP COLUMN redirect_url;
