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

// FindByID mengambil satu bukti.
func (r *EvidenceRepo) FindByID(id int64) (*models.Evidence, error) {
	var e models.Evidence
	err := r.DB.First(&e, id).Error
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
func (r *EvidenceRepo) FindKind(refType, refID, kind string) (*models.Evidence, error) {
	var e models.Evidence
	err := r.DB.Where("ref_type = ? AND ref_id = ? AND kind = ?", refType, refID, kind).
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
func (r *EvidenceRepo) ListByAsset(assetCode string) ([]models.Evidence, error) {
	out := []models.Evidence{}
	err := r.DB.Where("asset_code = ?", assetCode).Order("id").Find(&out).Error
	for i := range out {
		watermark(&out[i])
	}
	return out, err
}

// ListByRef mengembalikan bukti untuk satu rujukan (GR/BAST/pinjaman).
func (r *EvidenceRepo) ListByRef(refType, refID string) ([]models.Evidence, error) {
	out := []models.Evidence{}
	err := r.DB.Where("ref_type = ? AND ref_id = ?", refType, refID).Order("id").Find(&out).Error
	for i := range out {
		watermark(&out[i])
	}
	return out, err
}

// ---------- Penerimaan barang masuk (GR) ----------

// GRRepo mengakses tabel goods_receipts.
type GRRepo struct{ DB *gorm.DB }

// nextNo membuat nomor dokumen berikutnya dari pola prefix + urut.
func nextNo(db *gorm.DB, table, column, prefix string, width int) (string, error) {
	var codes []string
	if err := db.Table(table).Where(column+" LIKE ?", prefix+"%").Pluck(column, &codes).Error; err != nil {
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
func (r *GRRepo) NextGRNo(year int) (string, error) {
	return nextNo(r.DB, "goods_receipts", "gr_no", fmt.Sprintf("GR-%d-", year), 3)
}

// Insert menyimpan penerimaan baru.
func (r *GRRepo) Insert(g *models.GoodsReceipt, createdByID int64) (int64, error) {
	g.CreatedByID = createdByID
	if err := r.DB.Create(g).Error; err != nil {
		return 0, err
	}
	return g.ID, nil
}

// FindByID mengambil satu penerimaan.
func (r *GRRepo) FindByID(id int64) (*models.GoodsReceipt, error) {
	var g models.GoodsReceipt
	err := r.DB.First(&g, id).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, nil
	}
	return &g, err
}

// List mengembalikan semua penerimaan, terbaru lebih dulu.
func (r *GRRepo) List() ([]models.GoodsReceipt, error) {
	out := []models.GoodsReceipt{}
	err := r.DB.Order("id DESC").Find(&out).Error
	return out, err
}

// MarkRegistered mencatat bahwa satu aset sudah didaftarkan dari GR ini.
func (r *GRRepo) MarkRegistered(id int64, itemID int64, count int) error {
	return r.DB.Model(&models.GoodsReceipt{}).Where("id = ?", id).
		Updates(map[string]any{"registered_item_id": itemID, "registered_count": count}).Error
}

// ---------- Stok & mutasi item (tambahan di ItemRepo) ----------

// FindStockByCode mencari satu jenis stok dari kodenya.
func (r *ItemRepo) FindStockByCode(code string) (*models.ConsumableStock, error) {
	stocks, err := r.ListStocks()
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
func (r *ItemRepo) AddStockQty(code string, qty int) error {
	return r.DB.Model(&models.ConsumableStock{}).Where("code = ?", code).
		UpdateColumn("qty", gorm.Expr("qty + ?", qty)).Error
}

// SetItemStatus mengubah status satu barang (alur label/BAST/pinjaman).
func (r *ItemRepo) SetItemStatus(id int64, status string) error {
	return r.DB.Model(&models.Item{}).Where("id = ?", id).
		Updates(map[string]any{"status": status, "updated_at": gorm.Expr("CURRENT_TIMESTAMP")}).Error
}

// SetItemPlacement mengubah penanggung jawab & lokasi barang (efek BAST).
func (r *ItemRepo) SetItemPlacement(id int64, custodian, locationCode string, unitID int64, status string) error {
	return r.DB.Model(&models.Item{}).Where("id = ?", id).
		Updates(map[string]any{
			"custodian": custodian, "location_code": locationCode,
			"unit_id": unitID, "status": status,
			"updated_at": gorm.Expr("CURRENT_TIMESTAMP"),
		}).Error
}

// SetLabelTemp menandai label sementara tulis tangan pada satu barang.
func (r *ItemRepo) SetLabelTemp(id int64, note string) error {
	return r.DB.Model(&models.Item{}).Where("id = ?", id).
		Updates(map[string]any{
			"label_temp": true, "label_temp_note": note,
			"updated_at": gorm.Expr("CURRENT_TIMESTAMP"),
		}).Error
}

// ---------- BAST ----------

// BastRepo mengakses tabel basts.
type BastRepo struct{ DB *gorm.DB }

// NextBastNo membuat nomor BAST berikutnya: BAST-<tahun>-<urut 4 digit>.
func (r *BastRepo) NextBastNo(year int) (string, error) {
	return nextNo(r.DB, "basts", "bast_no", fmt.Sprintf("BAST-%d-", year), 4)
}

// Insert menyimpan BAST baru.
func (r *BastRepo) Insert(b *models.Bast, createdByID int64) (int64, error) {
	b.CreatedByID = createdByID
	if err := r.DB.Create(b).Error; err != nil {
		return 0, err
	}
	return b.ID, nil
}

// FindByID mengambil satu BAST.
func (r *BastRepo) FindByID(id int64) (*models.Bast, error) {
	var b models.Bast
	err := r.DB.First(&b, id).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, nil
	}
	return &b, err
}

// List mengembalikan semua BAST, terbaru lebih dulu.
func (r *BastRepo) List() ([]models.Bast, error) {
	out := []models.Bast{}
	err := r.DB.Order("id DESC").Find(&out).Error
	return out, err
}

// ---------- Peminjaman ----------

// LoanRepo mengakses tabel loans.
type LoanRepo struct{ DB *gorm.DB }

// NextLoanNo membuat nomor peminjaman berikutnya: PJ-<tahun>-<urut 3 digit>.
func (r *LoanRepo) NextLoanNo(year int) (string, error) {
	return nextNo(r.DB, "loans", "loan_no", fmt.Sprintf("PJ-%d-", year), 3)
}

// Insert menyimpan pengajuan peminjaman baru.
func (r *LoanRepo) Insert(l *models.Loan, createdByID int64) (int64, error) {
	l.CreatedByID = createdByID
	if err := r.DB.Create(l).Error; err != nil {
		return 0, err
	}
	return l.ID, nil
}

// FindByID mengambil satu peminjaman.
func (r *LoanRepo) FindByID(id int64) (*models.Loan, error) {
	var l models.Loan
	err := r.DB.First(&l, id).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, nil
	}
	return &l, err
}

// List mengembalikan semua peminjaman, terbaru lebih dulu.
func (r *LoanRepo) List() ([]models.Loan, error) {
	out := []models.Loan{}
	err := r.DB.Order("id DESC").Find(&out).Error
	return out, err
}

// Update menyimpan perubahan alur satu peminjaman (persetujuan → keluar → kembali).
func (r *LoanRepo) Update(l *models.Loan) error {
	return r.DB.Model(l).Updates(map[string]any{
		"status": l.Status, "approved_by": l.ApprovedBy, "bast_no": l.BastNo, "approval_id": l.ApprovalID,
		"checkout_evidence_id": l.CheckoutEvidence, "return_evidence_id": l.ReturnEvidence,
		"checkout_at": l.CheckoutAt, "returned_at": l.ReturnedAt, "late_days": l.LateDays,
	}).Error
}
