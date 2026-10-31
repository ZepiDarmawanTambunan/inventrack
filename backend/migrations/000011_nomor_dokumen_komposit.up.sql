-- Migrasi 000011 — nomor dokumen transaksi unik PER PERUSAHAAN
-- Bug yang diperbaiki (simulasi browser 2 Owner, 30 Okt 2026):
-- generator nomor dokumen menghitung urutan ter-scope company_id
-- (setiap perusahaan mulai dari 001 — perilaku yang benar untuk
-- nomor yang terlihat tenant), tetapi indeks unik nomor dokumennya
-- masih GLOBAL dari migrasi 000002–000004, sehingga perusahaan kedua
-- menabrak nomor perusahaan pertama dan gagal 500
-- (Duplicate entry 'PJ-2026-001' dan kawan-kawan)
-- Migrasi 000007 dulu sudah mengubah indeks kode data master menjadi
-- komposit (company_id, kode) — delapan indeks nomor dokumen
-- transaksi ini tertinggal dan kini disamakan polanya:
-- goods_receipts.gr_no, basts.bast_no, loans.loan_no,
-- approvals.approval_no, mutations.mutation_no, disposals.disposal_no,
-- maintenance_tickets.ticket_no, opname_sessions.opname_no
-- Generator goods_receipts memakai helper nextNo yang sama dan
-- ter-scope perusahaan, jadi gr_no ikut diubah (bukan global-by-design)
-- Perhatian: komentar berkas migrasi TIDAK boleh mengandung titik-koma
-- (aturan runner InvenTrack sejak M4)

ALTER TABLE goods_receipts DROP INDEX gr_no;
ALTER TABLE goods_receipts ADD UNIQUE KEY uq_goods_receipts_company_gr_no (company_id, gr_no);

ALTER TABLE basts DROP INDEX bast_no;
ALTER TABLE basts ADD UNIQUE KEY uq_basts_company_bast_no (company_id, bast_no);

ALTER TABLE loans DROP INDEX loan_no;
ALTER TABLE loans ADD UNIQUE KEY uq_loans_company_loan_no (company_id, loan_no);

ALTER TABLE approvals DROP INDEX approval_no;
ALTER TABLE approvals ADD UNIQUE KEY uq_approvals_company_approval_no (company_id, approval_no);

ALTER TABLE mutations DROP INDEX mutation_no;
ALTER TABLE mutations ADD UNIQUE KEY uq_mutations_company_mutation_no (company_id, mutation_no);

ALTER TABLE disposals DROP INDEX disposal_no;
ALTER TABLE disposals ADD UNIQUE KEY uq_disposals_company_disposal_no (company_id, disposal_no);

ALTER TABLE maintenance_tickets DROP INDEX ticket_no;
ALTER TABLE maintenance_tickets ADD UNIQUE KEY uq_mtickets_company_ticket_no (company_id, ticket_no);

ALTER TABLE opname_sessions DROP INDEX opname_no;
ALTER TABLE opname_sessions ADD UNIQUE KEY uq_opname_company_opname_no (company_id, opname_no);
