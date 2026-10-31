-- Turun 000011 — kembalikan indeks unik nomor dokumen menjadi global
-- Catatan: penurunan ini memang ditujukan untuk database uji/segar —
-- mengembalikan indeks unik global akan gagal bila data multi-tenant
-- dengan nomor dokumen yang sama antar perusahaan sudah terlanjur ada
-- (sama seperti catatan pada turun 000007)
-- Perhatian: komentar berkas migrasi TIDAK boleh mengandung titik-koma
-- (aturan runner InvenTrack sejak M4)

ALTER TABLE opname_sessions DROP INDEX uq_opname_company_opname_no;
ALTER TABLE opname_sessions ADD UNIQUE KEY opname_no (opname_no);

ALTER TABLE maintenance_tickets DROP INDEX uq_mtickets_company_ticket_no;
ALTER TABLE maintenance_tickets ADD UNIQUE KEY ticket_no (ticket_no);

ALTER TABLE disposals DROP INDEX uq_disposals_company_disposal_no;
ALTER TABLE disposals ADD UNIQUE KEY disposal_no (disposal_no);

ALTER TABLE mutations DROP INDEX uq_mutations_company_mutation_no;
ALTER TABLE mutations ADD UNIQUE KEY mutation_no (mutation_no);

ALTER TABLE approvals DROP INDEX uq_approvals_company_approval_no;
ALTER TABLE approvals ADD UNIQUE KEY approval_no (approval_no);

ALTER TABLE loans DROP INDEX uq_loans_company_loan_no;
ALTER TABLE loans ADD UNIQUE KEY loan_no (loan_no);

ALTER TABLE basts DROP INDEX uq_basts_company_bast_no;
ALTER TABLE basts ADD UNIQUE KEY bast_no (bast_no);

ALTER TABLE goods_receipts DROP INDEX uq_goods_receipts_company_gr_no;
ALTER TABLE goods_receipts ADD UNIQUE KEY gr_no (gr_no);
