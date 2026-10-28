package repository

// Repository M3 (GORM): pengajuan persetujuan generik + riwayat
// keputusannya, batch mutasi/migrasi, usulan penghapusan, tiket
// perawatan, dan vendor Data Master. GORM tetap HANYA hidup di lapisan
// ini — service memanggil method-method di bawah, tidak menulis query.

import (
	"errors"
	"strconv"

	"gorm.io/gorm"

	"inventrack/backend/internal/models"
)

// ---------- Persetujuan generik ----------

// ApprovalRepo mengakses tabel approvals & approval_actions.
type ApprovalRepo struct{ DB *gorm.DB }

// NextApprovalNo membuat nomor pengajuan: APR-<tahun>-<urut 3 digit>.
func (r *ApprovalRepo) NextApprovalNo(year int) (string, error) {
	return nextNo(r.DB, "approvals", "approval_no", "APR-"+itoa(year)+"-", 3)
}

func itoa(v int) string { return strconv.Itoa(v) }

// Insert menyimpan pengajuan baru (nomor APR dicoba ulang bila
// bertabrakan dengan insert bersamaan).
func (r *ApprovalRepo) Insert(a *models.Approval) (int64, error) {
	err := buatBernomor(
		func() error { return r.DB.Create(a).Error },
		func() error {
			no, err := r.NextApprovalNo(tahunNomor(a.ApprovalNo))
			if err == nil {
				a.ApprovalNo = no
			}
			return err
		})
	if err != nil {
		return 0, err
	}
	return a.ID, nil
}

// UpdateBilaJenjang adalah KLAIM ATOMIK satu keputusan jenjang:
// update hanya berlaku bila baris masih "Menunggu" pada jenjang yang
// diharapkan pemanggil. Dua putusan bersamaan pada jenjang yang sama →
// tepat satu yang mengklaim (true); sisanya false dan WAJIB ditolak
// sebagai keputusan ganda. Menutup temuan ronde review: putusan akhir
// paralel tercatat dua kali untuk jenjang yang sama.
func (r *ApprovalRepo) UpdateBilaJenjang(a *models.Approval, stageHarapan int) (bool, error) {
	res := r.DB.Model(&models.Approval{}).
		Where("id = ? AND status = ? AND stage = ?", a.ID, "Menunggu", stageHarapan).
		Updates(map[string]any{
			"stage": a.Stage, "current_role": a.CurrentRole, "status": a.Status,
			"reject_reason": a.RejectReason, "last_decided_by": a.LastDecidedBy,
			"last_decided_at": a.LastDecidedAt,
		})
	return res.RowsAffected == 1, res.Error
}

// DeleteAction menghapus satu catatan keputusan — kompensasi bila
// klaim jenjang (UpdateBilaJenjang) ternyata kalah: catatan keputusan
// yang telanjur ditulis untuk putusan ganda dibatalkan lagi.
func (r *ApprovalRepo) DeleteAction(id int64) error {
	return r.DB.Delete(&models.ApprovalAction{}, id).Error
}

// FindByID mengambil satu pengajuan.
func (r *ApprovalRepo) FindByID(id int64) (*models.Approval, error) {
	var a models.Approval
	err := r.DB.First(&a, id).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, nil
	}
	return &a, err
}

// FindByRef mengambil pengajuan TERBARU untuk satu objek (loans/mutations/
// disposals/…) — satu objek hanya punya satu pengajuan aktif pada satu waktu.
func (r *ApprovalRepo) FindByRef(refType string, refID int64) (*models.Approval, error) {
	var a models.Approval
	err := r.DB.Where("ref_type = ? AND ref_id = ?", refType, refID).
		Order("id DESC").First(&a).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, nil
	}
	return &a, err
}

// ApprovalFilter menyaring daftar pengajuan.
type ApprovalFilter struct {
	Status string
	Kind   string
}

// List mengembalikan pengajuan (terbaru lebih dulu), dapat disaring.
func (r *ApprovalRepo) List(f ApprovalFilter) ([]models.Approval, error) {
	q := r.DB.Model(&models.Approval{})
	if f.Status != "" {
		q = q.Where("status = ?", f.Status)
	}
	if f.Kind != "" {
		q = q.Where("kind = ?", f.Kind)
	}
	out := []models.Approval{}
	err := q.Order("id DESC").Find(&out).Error
	return out, err
}

// Update menyimpan keadaan mesin jenjang satu pengajuan.
func (r *ApprovalRepo) Update(a *models.Approval) error {
	return r.DB.Model(a).Updates(map[string]any{
		"stage": a.Stage, "current_role": a.CurrentRole, "status": a.Status,
		"reject_reason": a.RejectReason, "last_decided_by": a.LastDecidedBy,
		"last_decided_at": a.LastDecidedAt,
	}).Error
}

// InsertAction mencatat satu keputusan pada satu jenjang.
func (r *ApprovalRepo) InsertAction(act *models.ApprovalAction) error {
	return r.DB.Create(act).Error
}

// ListActions mengembalikan riwayat keputusan satu pengajuan (berurutan).
func (r *ApprovalRepo) ListActions(approvalID int64) ([]models.ApprovalAction, error) {
	out := []models.ApprovalAction{}
	err := r.DB.Where("approval_id = ?", approvalID).Order("id").Find(&out).Error
	return out, err
}

// ---------- Mutasi / migrasi massal ----------

// MutationRepo mengakses tabel mutations & mutation_items.
type MutationRepo struct{ DB *gorm.DB }

// NextMutationNo: MIG-<tahun>-<urut 3 digit>.
func (r *MutationRepo) NextMutationNo(year int) (string, error) {
	return nextNo(r.DB, "mutations", "mutation_no", "MIG-"+itoa(year)+"-", 3)
}

// NextBANo: nomor Berita Acara Mutasi BAM-<tahun>-<urut 4 digit>
// (diambil dari kolom bast_no tabel mutations).
func (r *MutationRepo) NextBANo(year int) (string, error) {
	return nextNo(r.DB, "mutations", "bast_no", "BAM-"+itoa(year)+"-", 4)
}

// Insert menyimpan batch + baris barangnya dalam satu transaksi
// (nomor batch dicoba ulang di luar transaksi bila bertabrakan).
func (r *MutationRepo) Insert(m *models.Mutation, items []models.MutationItem) (int64, error) {
	err := buatBernomor(
		func() error {
			return r.DB.Transaction(func(tx *gorm.DB) error {
				if err := tx.Create(m).Error; err != nil {
					return err
				}
				for i := range items {
					items[i].MutationID = m.ID
					if err := tx.Create(&items[i]).Error; err != nil {
						return err
					}
				}
				return nil
			})
		},
		func() error {
			no, err := r.NextMutationNo(tahunNomor(m.MutationNo))
			if err == nil {
				m.MutationNo = no
			}
			return err
		})
	return m.ID, err
}

// UpdateBilaStatus adalah klaim atomik transisi batch (eksekusi):
// update hanya berlaku bila status baris masih statusHarapan.
func (r *MutationRepo) UpdateBilaStatus(m *models.Mutation, statusHarapan string) (bool, error) {
	res := r.DB.Model(&models.Mutation{}).
		Where("id = ? AND status = ?", m.ID, statusHarapan).
		Updates(map[string]any{
			"status": m.Status, "approval_id": m.ApprovalID, "bast_no": m.BastNo,
			"executed_at": m.ExecutedAt,
		})
	return res.RowsAffected == 1, res.Error
}

// BatchAktifUntukItem mencari batch mutasi yang MASIH berjalan
// (Menunggu Persetujuan / Disetujui, belum Dieksekusi/Ditolak) yang
// memuat barang ini — penjaga agar satu barang tidak dijanjikan ke
// dua tujuan sekaligus oleh dua batch berbeda.
func (r *MutationRepo) BatchAktifUntukItem(itemID int64) (*models.Mutation, error) {
	var m models.Mutation
	err := r.DB.Model(&models.Mutation{}).
		Joins("JOIN mutation_items ON mutation_items.mutation_id = mutations.id").
		Where("mutation_items.item_id = ? AND mutations.status IN ?", itemID,
			[]string{"Menunggu Persetujuan", "Disetujui"}).
		First(&m).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, nil
	}
	return &m, err
}

// FindByID mengambil satu batch (tanpa baris barang).
func (r *MutationRepo) FindByID(id int64) (*models.Mutation, error) {
	var m models.Mutation
	err := r.DB.First(&m, id).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, nil
	}
	return &m, err
}

// Items mengambil baris barang satu batch.
func (r *MutationRepo) Items(mutationID int64) ([]models.MutationItem, error) {
	out := []models.MutationItem{}
	err := r.DB.Where("mutation_id = ?", mutationID).Order("id").Find(&out).Error
	return out, err
}

// List mengembalikan semua batch mutasi (terbaru lebih dulu).
func (r *MutationRepo) List() ([]models.Mutation, error) {
	out := []models.Mutation{}
	err := r.DB.Order("id DESC").Find(&out).Error
	return out, err
}

// Update menyimpan perubahan keadaan satu batch.
func (r *MutationRepo) Update(m *models.Mutation) error {
	return r.DB.Model(m).Updates(map[string]any{
		"status": m.Status, "approval_id": m.ApprovalID, "bast_no": m.BastNo,
		"executed_at": m.ExecutedAt,
	}).Error
}

// SetItemEvidence mencatat bukti verifikasi penempatan pada satu baris batch.
func (r *MutationRepo) SetItemEvidence(mutationItemID int64, evidenceID int64) error {
	return r.DB.Model(&models.MutationItem{}).Where("id = ?", mutationItemID).
		Update("evidence_id", evidenceID).Error
}

// ---------- Penghapusan aset ----------

// DisposalRepo mengakses tabel disposals.
type DisposalRepo struct{ DB *gorm.DB }

// NextDisposalNo: DSP-<tahun>-<urut 3 digit>.
func (r *DisposalRepo) NextDisposalNo(year int) (string, error) {
	return nextNo(r.DB, "disposals", "disposal_no", "DSP-"+itoa(year)+"-", 3)
}

// NextBANo: nomor Berita Acara Penghapusan BAH-<tahun>-<urut 4 digit>.
func (r *DisposalRepo) NextBANo(year int) (string, error) {
	return nextNo(r.DB, "disposals", "ba_no", "BAH-"+itoa(year)+"-", 4)
}

// Insert menyimpan usulan penghapusan baru (nomor dicoba ulang bila
// bertabrakan dengan insert bersamaan).
func (r *DisposalRepo) Insert(d *models.Disposal) (int64, error) {
	err := buatBernomor(
		func() error { return r.DB.Create(d).Error },
		func() error {
			no, err := r.NextDisposalNo(tahunNomor(d.DisposalNo))
			if err == nil {
				d.DisposalNo = no
			}
			return err
		})
	if err != nil {
		return 0, err
	}
	return d.ID, nil
}

// FindByID mengambil satu usulan.
func (r *DisposalRepo) FindByID(id int64) (*models.Disposal, error) {
	var d models.Disposal
	err := r.DB.First(&d, id).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, nil
	}
	return &d, err
}

// FindActiveByItem mencari usulan yang masih berjalan untuk satu barang
// (mencegah dua usulan penghapusan untuk barang yang sama).
func (r *DisposalRepo) FindActiveByItem(itemID int64) (*models.Disposal, error) {
	var d models.Disposal
	err := r.DB.Where("item_id = ? AND status = ?", itemID, "Menunggu Persetujuan").
		Order("id DESC").First(&d).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, nil
	}
	return &d, err
}

// List mengembalikan semua usulan penghapusan (terbaru lebih dulu).
func (r *DisposalRepo) List() ([]models.Disposal, error) {
	out := []models.Disposal{}
	err := r.DB.Order("id DESC").Find(&out).Error
	return out, err
}

// Update menyimpan perubahan keadaan satu usulan.
func (r *DisposalRepo) Update(d *models.Disposal) error {
	return r.DB.Model(d).Updates(map[string]any{
		"status": d.Status, "approval_id": d.ApprovalID, "ba_no": d.BANo,
		"evidence_last_id": d.EvidenceLast, "evidence_destruction_id": d.EvidenceDestroy,
	}).Error
}

// ---------- Perawatan / servis ----------

// MaintenanceRepo mengakses tabel maintenance_tickets.
type MaintenanceRepo struct{ DB *gorm.DB }

// NextTicketNo: SRV-<tahun>-<urut 3 digit>.
func (r *MaintenanceRepo) NextTicketNo(year int) (string, error) {
	return nextNo(r.DB, "maintenance_tickets", "ticket_no", "SRV-"+itoa(year)+"-", 3)
}

// Insert menyimpan tiket perawatan baru (nomor tiket dicoba ulang
// bila bertabrakan dengan insert bersamaan).
func (r *MaintenanceRepo) Insert(t *models.MaintenanceTicket) (int64, error) {
	err := buatBernomor(
		func() error { return r.DB.Create(t).Error },
		func() error {
			no, err := r.NextTicketNo(tahunNomor(t.TicketNo))
			if err == nil {
				t.TicketNo = no
			}
			return err
		})
	if err != nil {
		return 0, err
	}
	return t.ID, nil
}

// FindByID mengambil satu tiket.
func (r *MaintenanceRepo) FindByID(id int64) (*models.MaintenanceTicket, error) {
	var t models.MaintenanceTicket
	err := r.DB.First(&t, id).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, nil
	}
	return &t, err
}

// List mengembalikan tiket perawatan, dapat disaring status.
func (r *MaintenanceRepo) List(status string) ([]models.MaintenanceTicket, error) {
	q := r.DB.Model(&models.MaintenanceTicket{})
	if status != "" {
		q = q.Where("status = ?", status)
	}
	out := []models.MaintenanceTicket{}
	err := q.Order("id DESC").Find(&out).Error
	return out, err
}

// FindActiveByItem mencari tiket yang masih berjalan untuk satu barang.
func (r *MaintenanceRepo) FindActiveByItem(itemID int64) (*models.MaintenanceTicket, error) {
	var t models.MaintenanceTicket
	err := r.DB.Where("item_id = ? AND status = ?", itemID, "Dalam Perbaikan").
		Order("id DESC").First(&t).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, nil
	}
	return &t, err
}

// Update menyimpan perubahan keadaan satu tiket.
func (r *MaintenanceRepo) Update(t *models.MaintenanceTicket) error {
	return r.DB.Model(t).Updates(map[string]any{
		"status": t.Status, "cost": t.Cost, "evidence_after_id": t.EvidenceAfter,
		"invoice_evidence_id": t.InvoiceEvidence, "cert_evidence_id": t.CertEvidence,
		"closed_at": t.ClosedAt,
	}).Error
}

// CostSummary menggabungkan biaya perawatan per barang (untuk laporan
// biaya sederhana di Detail Barang & halaman Perawatan).
func (r *MaintenanceRepo) CostSummary() ([]models.MaintenanceCost, error) {
	type row struct {
		ItemID    int64
		ItemCode  string
		TicketCnt int
		TotalCost int64
	}
	var rows []row
	err := r.DB.Table("maintenance_tickets").
		Select("item_id, item_code, COUNT(*) AS ticket_cnt, COALESCE(SUM(cost),0) AS total_cost").
		Group("item_id, item_code").Order("total_cost DESC").Scan(&rows).Error
	if err != nil {
		return nil, err
	}
	out := []models.MaintenanceCost{}
	for _, rw := range rows {
		out = append(out, models.MaintenanceCost{
			ItemID: rw.ItemID, ItemCode: rw.ItemCode,
			TicketCnt: rw.TicketCnt, TotalCost: rw.TotalCost,
		})
	}
	return out, nil
}

// ---------- Vendor (Data Master) ----------

// VendorRepo mengakses tabel vendors.
type VendorRepo struct{ DB *gorm.DB }

// List mengembalikan semua vendor perawatan dari Data Master.
func (r *VendorRepo) List() ([]models.Vendor, error) {
	out := []models.Vendor{}
	err := r.DB.Order("name").Find(&out).Error
	return out, err
}

// FindByID mengambil satu vendor.
func (r *VendorRepo) FindByID(id int64) (*models.Vendor, error) {
	var v models.Vendor
	err := r.DB.First(&v, id).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, nil
	}
	return &v, err
}

// ---------- Tambahan ItemRepo untuk M3 ----------

// SetItemLocation memindahkan lokasi & unit satu barang (efek eksekusi
// mutasi — penanggung jawab tidak berubah).
func (r *ItemRepo) SetItemLocation(id int64, locationCode string, unitID int64) error {
	return r.DB.Model(&models.Item{}).Where("id = ?", id).
		Updates(map[string]any{
			"location_code": locationCode, "unit_id": unitID,
			"updated_at": gorm.Expr("CURRENT_TIMESTAMP"),
		}).Error
}

// ---------- Tambahan EvidenceRepo untuk M3 ----------

// FindKindForAsset mencari bukti jenis tertentu untuk satu rujukan DAN
// satu kode aset — dipakai gerbang foto per barang (verifikasi penempatan
// mutasi, foto kondisi terakhir penghapusan, foto sebelum/sesudah servis).
func (r *EvidenceRepo) FindKindForAsset(refType, refID, kind, assetCode string) (*models.Evidence, error) {
	var e models.Evidence
	err := r.DB.Where("ref_type = ? AND ref_id = ? AND kind = ? AND asset_code = ?",
		refType, refID, kind, assetCode).Order("id DESC").First(&e).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	watermark(&e)
	return &e, nil
}
