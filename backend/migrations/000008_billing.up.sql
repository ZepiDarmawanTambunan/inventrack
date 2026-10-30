-- Migrasi 000008 — SaaS Fase 2: billing Midtrans
-- payments menyimpan redirect_url dari respons Snap (tautan halaman
-- pembayaran yang bisa dibuka ulang selama token berlaku)
-- subscriptions menunjuk payments yang membiayainya lewat payment_id
-- (payment lahir lebih dulu saat checkout, subscription lahir saat
-- webhook menyatakan lunas — jadi arah panahnya dari subscription)
-- Perhatian: komentar berkas migrasi TIDAK boleh mengandung titik-koma
-- (aturan runner InvenTrack sejak M4)

ALTER TABLE payments ADD COLUMN redirect_url TEXT;
ALTER TABLE subscriptions ADD COLUMN payment_id BIGINT NULL;
CREATE INDEX idx_subscriptions_payment ON subscriptions (payment_id);
