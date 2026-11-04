package repository

// Repository M2 (GORM): bukti unggahan (evidence_files), penerimaan barang
// masuk (goods_receipts), BAST (basts), dan peminjaman (loans).

import (
	"errors"
	"fmt"
	"strings"

	"gorm.io/gorm"

	"inventrack/backend/internal/models"
)

// ---------- Bukti unggahan ----------

// EvidenceRepo mengakses tabel evidence_files (metadata berkas bukti).
type EvidenceRepo struct{ DB *gorm.DB }

// watermark mengisi label ringkas bukti: KODE ASET • PETUGAS • WAKTU.
func watermark(e *models.Evidence) {
	parts := []string{}
	if e.AssetCode != "" {
		parts = append(parts, e.AssetCode)
	}
	if e.UploadedBy != "" {
		parts = append(parts, e.UploadedBy)
	}
	if e.UploadedAt != "" {
		parts = append(parts, e.UploadedAt)
	}
	e.WatermarkLbl = strings.Join(parts, " • ")
}

// Insert menyimpan metadata berkas bukti.
func (r *EvidenceRepo) Insert(e *models.Evidence, uploadedByID int64) (int64, error) {
	e.UploadedByID = uploadedByID
	if err := r.DB.Create(e).Error; err != nil {
		return 0, err
	}
	return e.ID, nil
}

// FindByID mengambil satu bukti milik tenant.
func (r *EvidenceRepo) FindByID(companyID, id int64) (*models.Evidence, error) {
	var e models.Evidence
	err := r.DB.Where("company_id = ?", companyID).First(&e, id).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	watermark(&e)
	return &e, nil
}

// FindKind mencari bukti terbaru dengan jenis tertentu untuk satu rujukan —
// inilah yang diperiksa gerbang bukti di service.
func (r *EvidenceRepo) FindKind(companyID int64, refType, refID, kind string) (*models.Evidence, error) {
	var e models.Evidence
	err := r.DB.Where("company_id = ? AND ref_type = ? AND ref_id = ? AND kind = ?", companyID, refType, refID, kind).
		Order("id DESC").First(&e).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	watermark(&e)
	return &e, nil
}

// FindKindSince mencari bukti terbaru dengan jenis tertentu untuk satu
// rujukan yang diunggah PADA/AU SESUDAH waktu tertentu (format
// "2006-01-02 15:04[:05]"). Dipakai gerbang bukti peminjaman agar bukti
// dari siklus pinjam SEBELUMNYA tidak bisa dipakai ulang (bukti basi) —
// temuan uji manual Fase B.
func (r *EvidenceRepo) FindKindSince(companyID int64, refType, refID, kind, since string) (*models.Evidence, error) {
	var e models.Evidence
	err := r.DB.Where("company_id = ? AND ref_type = ? AND ref_id = ? AND kind = ? AND created_at >= ?", companyID, refType, refID, kind, since).
		Order("id DESC").First(&e).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	watermark(&e)
	return &e, nil
}

// ListByAsset mengembalikan galeri bukti satu aset (berdasarkan kode aset).
func (r *EvidenceRepo) ListByAsset(companyID int64, assetCode string) ([]models.Evidence, error) {
	out := []models.Evidence{}
	err := r.DB.Where("company_id = ? AND asset_code = ?", companyID, assetCode).Order("id").Find(&out).Error
	for i := range out {
		watermark(&out[i])
	}
	return out, err
}

// ListByRef mengembalikan bukti untuk satu rujukan (GR/BAST/pinjaman).
func (r *EvidenceRepo) ListByRef(companyID int64, refType, refID string) ([]models.Evidence, error) {
	out := []models.Evidence{}
	err := r.DB.Where("company_id = ? AND ref_type = ? AND ref_id = ?", companyID, refType, refID).Order("id").Find(&out).Error
	for i := range out {
		watermark(&out[i])
	}
	return out, err
}

// ---------- Penerimaan barang masuk (GR) ----------

// GRRepo mengakses tabel goods_receipts.
type GRRepo struct{ DB *gorm.DB }

// nextNo membuat nomor dokumen berikutnya dari pola prefix + urut,
// dihitung DALAM satu tenant (penomoran dokumen per perusahaan).
func nextNo(db *gorm.DB, companyID int64, table, column, prefix string, width int) (string, error) {
	var codes []string
	if err := db.Table(table).Where("company_id = ? AND "+column+" LIKE ?", companyID, prefix+"%").Pluck(column, &codes).Error; err != nil {
		return "", err
	}
	max := 0
	for _, no := range codes {
		var n int
		if _, err := fmt.Sscanf(no[len(prefix):], "%d", &n); err == nil && n > max {
			max = n
		}
	}
	return fmt.Sprintf("%s%0*d", prefix, width, max+1), nil
}

// NextGRNo membuat nomor penerimaan berikutnya: GR-<tahun>-<urut 3 digit>.
func (r *GRRepo) NextGRNo(companyID int64, year int) (string, error) {
	return nextNo(r.DB, companyID, "goods_receipts", "gr_no", fmt.Sprintf("GR-%d-", year), 3)
}

// SumByPO menjumlahkan penerimaan untuk satu nomor PO dari SEMUA dokumen
// penerimaan: total diterima baik, total ditolak, dan jumlah dipesan
// menurut dokumen PERTAMA untuk PO itu (otoritatif). Dipakai penjaga
// over-receipt: tanpa ini nomor PO yang sama dapat diterima penuh
// berkali-kali dan stok naik berlipat (temuan uji manual Fase B).
func (r *GRRepo) SumByPO(companyID int64, poNo string) (received, rejected, ordered int64, err error) {
	var agg struct {
		Received int64
		Rejected int64
	}
	row := r.DB.Table("goods_receipts").
		Select("COALESCE(SUM(qty_received),0) AS received, COALESCE(SUM(qty_rejected),0) AS rejected").
		Where("company_id = ? AND po_no = ?", companyID, poNo).Row()
	if err = row.Scan(&agg.Received, &agg.Rejected); err != nil {
		return 0, 0, 0, err
	}
	var first models.GoodsReceipt
	e := r.DB.Where("company_id = ? AND po_no = ?", companyID, poNo).Order("id ASC").First(&first).Error
	if errors.Is(e, gorm.ErrRecordNotFound) {
		return agg.Received, agg.Rejected, 0, nil
	}
	if e != nil {
		return 0, 0, 0, e
	}
	return agg.Received, agg.Rejected, int64(first.QtyOrdered), nil
}

// Insert menyimpan penerimaan baru. Nomor GR dibuat ulang & dicoba
// lagi bila bertabrakan dengan insert bersamaan (lihat nomor.go).
func (r *GRRepo) Insert(g *models.GoodsReceipt, createdByID int64) (int64, error) {
	g.CreatedByID = createdByID
	err := buatBernomor(
		func() error { return r.DB.Create(g).Error },
		func() error {
			no, err := r.NextGRNo(g.CompanyID, tahunNomor(g.GRNo))
			if err == nil {
				g.GRNo = no
			}
			return err
		})
	if err != nil {
		return 0, err
	}
	return g.ID, nil
}

// FindByID mengambil satu penerimaan milik tenant.
func (r *GRRepo) FindByID(companyID, id int64) (*models.GoodsReceipt, error) {
	var g models.GoodsReceipt
	err := r.DB.Where("company_id = ?", companyID).First(&g, id).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, nil
	}
	return &g, err
}

// List mengembalikan penerimaan milik tenant, terbaru lebih dulu.
func (r *GRRepo) List(companyID int64) ([]models.GoodsReceipt, error) {
	out := []models.GoodsReceipt{}
	err := r.DB.Where("company_id = ?", companyID).Order("id DESC").Find(&out).Error
	return out, err
}

// ListHalaman: varian terpaginasi List (S36) — COUNT ter-scope
// perusahaan + LIMIT/OFFSET, urutan sama (id DESC).
func (r *GRRepo) ListHalaman(companyID int64, limit, offset int) ([]models.GoodsReceipt, int64, error) {
	var total int64
	if err := r.DB.Model(&models.GoodsReceipt{}).Where("company_id = ?", companyID).Count(&total).Error; err != nil {
		return nil, 0, err
	}
	out := []models.GoodsReceipt{}
	err := r.DB.Where("company_id = ?", companyID).Order("id DESC").Limit(limit).Offset(offset).Find(&out).Error
	return out, total, err
}

// MarkRegistered mencatat bahwa satu aset sudah didaftarkan dari GR ini.
func (r *GRRepo) MarkRegistered(companyID, id int64, itemID int64, count int) error {
	return r.DB.Model(&models.GoodsReceipt{}).Where("id = ? AND company_id = ?", id, companyID).
		Updates(map[string]any{"registered_item_id": itemID, "registered_count": count}).Error
}

// ---------- Stok & mutasi item (tambahan di ItemRepo) ----------

// FindStockByCode mencari satu jenis stok dari kodenya.
func (r *ItemRepo) FindStockByCode(companyID int64, code string) (*models.ConsumableStock, error) {
	stocks, err := r.ListStocks(companyID)
	if err != nil {
		return nil, err
	}
	for i := range stocks {
		if stocks[i].Code == code {
			return &stocks[i], nil
		}
	}
	return nil, nil
}

// AddStockQty menambah jumlah stok tepat sebesar qty (hasil penerimaan baik).
func (r *ItemRepo) AddStockQty(companyID int64, code string, qty int) error {
	return r.DB.Model(&models.ConsumableStock{}).Where("company_id = ? AND code = ?", companyID, code).
		UpdateColumn("qty", gorm.Expr("qty + ?", qty)).Error
}

// SetItemStatus mengubah status satu barang (alur label/BAST/pinjaman).
func (r *ItemRepo) SetItemStatus(companyID, id int64, status string) error {
	return r.DB.Model(&models.Item{}).Where("id = ? AND company_id = ?", id, companyID).
		Updates(map[string]any{"status": status, "updated_at": gorm.Expr("CURRENT_TIMESTAMP")}).Error
}

// SetItemPlacement mengubah penanggung jawab & lokasi barang (efek BAST).
func (r *ItemRepo) SetItemPlacement(companyID, id int64, custodian, locationCode string, unitID int64, status string) error {
	return r.DB.Model(&models.Item{}).Where("id = ? AND company_id = ?", id, companyID).
		Updates(map[string]any{
			"custodian": custodian, "location_code": locationCode,
			"unit_id": unitID, "status": status,
			"updated_at": gorm.Expr("CURRENT_TIMESTAMP"),
		}).Error
}

// SetLabelTemp menandai label sementara tulis tangan pada satu barang.
func (r *ItemRepo) SetLabelTemp(companyID, id int64, note string) error {
	return r.DB.Model(&models.Item{}).Where("id = ? AND company_id = ?", id, companyID).
		Updates(map[string]any{
			"label_temp": true, "label_temp_note": note,
			"updated_at": gorm.Expr("CURRENT_TIMESTAMP"),
		}).Error
}

// ---------- BAST ----------

// BastRepo mengakses tabel basts.
type BastRepo struct{ DB *gorm.DB }

// NextBastNo membuat nomor BAST berikutnya: BAST-<tahun>-<urut 4 digit>.
func (r *BastRepo) NextBastNo(companyID int64, year int) (string, error) {
	return nextNo(r.DB, companyID, "basts", "bast_no", fmt.Sprintf("BAST-%d-", year), 4)
}

// Insert menyimpan BAST baru (nomor dicoba ulang bila bertabrakan —
// temuan balapan checkout paralel ronde review: dua BAST berebut nomor
// yang sama, satu meledak 1062).
func (r *BastRepo) Insert(b *models.Bast, createdByID int64) (int64, error) {
	b.CreatedByID = createdByID
	err := buatBernomor(
		func() error { return r.DB.Create(b).Error },
		func() error {
			no, err := r.NextBastNo(b.CompanyID, tahunNomor(b.BastNo))
			if err == nil {
				b.BastNo = no
			}
			return err
		})
	if err != nil {
		return 0, err
	}
	return b.ID, nil
}

// Delete menghapus satu BAST — dipakai sebagai kompensasi checkout:
// BAST yang telanjur terbit untuk checkout yang kalah klaim status
// pinjaman dibatalkan lagi agar tidak ada dokumen yatim.
func (r *BastRepo) Delete(id int64) error {
	return r.DB.Delete(&models.Bast{}, id).Error
}

// FindByID mengambil satu BAST milik tenant.
func (r *BastRepo) FindByID(companyID, id int64) (*models.Bast, error) {
	var b models.Bast
	err := r.DB.Where("company_id = ?", companyID).First(&b, id).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, nil
	}
	return &b, err
}

// List mengembalikan BAST milik tenant, terbaru lebih dulu.
func (r *BastRepo) List(companyID int64) ([]models.Bast, error) {
	out := []models.Bast{}
	err := r.DB.Where("company_id = ?", companyID).Order("id DESC").Find(&out).Error
	return out, err
}

// ListHalaman: varian terpaginasi List (S36) — COUNT ter-scope
// perusahaan + LIMIT/OFFSET, urutan sama (id DESC).
func (r *BastRepo) ListHalaman(companyID int64, limit, offset int) ([]models.Bast, int64, error) {
	var total int64
	if err := r.DB.Model(&models.Bast{}).Where("company_id = ?", companyID).Count(&total).Error; err != nil {
		return nil, 0, err
	}
	out := []models.Bast{}
	err := r.DB.Where("company_id = ?", companyID).Order("id DESC").Limit(limit).Offset(offset).Find(&out).Error
	return out, total, err
}

// ---------- Peminjaman ----------

// LoanRepo mengakses tabel loans.
type LoanRepo struct{ DB *gorm.DB }

// NextLoanNo membuat nomor peminjaman berikutnya: PJ-<tahun>-<urut 3 digit>.
func (r *LoanRepo) NextLoanNo(companyID int64, year int) (string, error) {
	return nextNo(r.DB, companyID, "loans", "loan_no", fmt.Sprintf("PJ-%d-", year), 3)
}

// Insert menyimpan pengajuan peminjaman baru (nomor PJ dicoba ulang
// bila bertabrakan dengan insert bersamaan).
func (r *LoanRepo) Insert(l *models.Loan, createdByID int64) (int64, error) {
	l.CreatedByID = createdByID
	err := buatBernomor(
		func() error { return r.DB.Create(l).Error },
		func() error {
			no, err := r.NextLoanNo(l.CompanyID, tahunNomor(l.LoanNo))
			if err == nil {
				l.LoanNo = no
			}
			return err
		})
	if err != nil {
		return 0, err
	}
	return l.ID, nil
}

// FindByID mengambil satu peminjaman milik tenant.
func (r *LoanRepo) FindByID(companyID, id int64) (*models.Loan, error) {
	var l models.Loan
	err := r.DB.Where("company_id = ?", companyID).First(&l, id).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, nil
	}
	return &l, err
}

// FindActiveByItem mencari peminjaman AKTIF (menunggu persetujuan,
// disetujui, atau sedang keluar) untuk satu barang. Satu barang fisik
// hanya boleh memiliki satu peminjaman aktif — tanpa penjaga ini dua
// pengajuan dapat sama-sama disetujui dan sama-sama dikeluarkan
// (BAST ganda; temuan uji manual Fase B).
func (r *LoanRepo) FindActiveByItem(companyID, itemID int64) (*models.Loan, error) {
	var l models.Loan
	err := r.DB.Where("company_id = ? AND item_id = ? AND status IN ?", companyID, itemID,
		[]string{"Menunggu Persetujuan", "Disetujui", "Dipinjam"}).
		Order("id DESC").First(&l).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, nil
	}
	return &l, err
}

// MaxBuktiKonsumsi mengembalikan ID bukti terbesar yang sudah dikonsumsi
// peminjaman LAIN atas barang yang sama — kolom "checkout" untuk bukti
// keluar, "return" untuk bukti masuk (0 bila belum ada). Inilah penanda
// urutan anti bukti-basi yang kebal presisi detik/menit pada cap waktu
// teks: ID bukti naik monoton mengikuti urutan unggah yang sebenarnya,
// jadi bukti siklus lama selalu kalah dari penanda ini.
func (r *LoanRepo) MaxBuktiKonsumsi(companyID, itemID, excludeLoanID int64, kolom string) (int64, error) {
	namaKolom := "checkout_evidence_id"
	if kolom == "return" {
		namaKolom = "return_evidence_id"
	}
	var terbesar int64
	row := r.DB.Model(&models.Loan{}).
		Where("company_id = ? AND item_id = ? AND id <> ?", companyID, itemID, excludeLoanID).
		Select("COALESCE(MAX(" + namaKolom + "), 0)").Row()
	if err := row.Scan(&terbesar); err != nil {
		return 0, err
	}
	return terbesar, nil
}

// UpdateBilaStatus adalah klaim atomik transisi peminjaman
// (checkout/pengembalian): update hanya berlaku bila status baris
// masih statusHarapan — dua checkout bersamaan hanya dimenangkan
// satu; sisanya ditolak bersih, bukan 500 (temuan ronde review).
func (r *LoanRepo) UpdateBilaStatus(l *models.Loan, statusHarapan string) (bool, error) {
	res := r.DB.Model(&models.Loan{}).
		Where("id = ? AND company_id = ? AND status = ?", l.ID, l.CompanyID, statusHarapan).
		Updates(map[string]any{
			"status": l.Status, "approved_by": l.ApprovedBy, "bast_no": l.BastNo, "approval_id": l.ApprovalID,
			"checkout_evidence_id": l.CheckoutEvidence, "return_evidence_id": l.ReturnEvidence,
			"checkout_at": l.CheckoutAt, "returned_at": l.ReturnedAt, "late_days": l.LateDays,
		})
	return res.RowsAffected == 1, res.Error
}

// List mengembalikan peminjaman milik tenant, terbaru lebih dulu.
func (r *LoanRepo) List(companyID int64) ([]models.Loan, error) {
	out := []models.Loan{}
	err := r.DB.Where("company_id = ?", companyID).Order("id DESC").Find(&out).Error
	return out, err
}

// ListHalaman: varian terpaginasi List (S36) — COUNT ter-scope
// perusahaan + LIMIT/OFFSET, urutan sama (id DESC).
func (r *LoanRepo) ListHalaman(companyID int64, limit, offset int) ([]models.Loan, int64, error) {
	var total int64
	if err := r.DB.Model(&models.Loan{}).Where("company_id = ?", companyID).Count(&total).Error; err != nil {
		return nil, 0, err
	}
	out := []models.Loan{}
	err := r.DB.Where("company_id = ?", companyID).Order("id DESC").Limit(limit).Offset(offset).Find(&out).Error
	return out, total, err
}

// Update menyimpan perubahan alur satu peminjaman (persetujuan → keluar → kembali).
func (r *LoanRepo) Update(l *models.Loan) error {
	return r.DB.Model(&models.Loan{}).Where("id = ? AND company_id = ?", l.ID, l.CompanyID).Updates(map[string]any{
		"status": l.Status, "approved_by": l.ApprovedBy, "bast_no": l.BastNo, "approval_id": l.ApprovalID,
		"checkout_evidence_id": l.CheckoutEvidence, "return_evidence_id": l.ReturnEvidence,
		"checkout_at": l.CheckoutAt, "returned_at": l.ReturnedAt, "late_days": l.LateDays,
	}).Error
}
