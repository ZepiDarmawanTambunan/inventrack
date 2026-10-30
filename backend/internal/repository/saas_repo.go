package repository

// SaasRepo mengakses tabel platform SaaS (Fase 1, migrasi 000007):
// companies, plans, subscriptions, payments, platform_settings.
// Berbeda dari repo tenant lain, repo ini memang LINTAS perusahaan —
// pemanggilnya adalah SaasService (pendaftaran, status langganan,
// ringkasan Master), bukan handler tenant biasa.

import (
	"errors"

	"gorm.io/gorm"

	"inventrack/backend/internal/models"
)

type SaasRepo struct{ DB *gorm.DB }

// ---------- Companies ----------

// CreateCompany membuat baris perusahaan baru (status aktif).
func (r *SaasRepo) CreateCompany(nama string) (int64, error) {
	c := &models.Company{Nama: nama, Status: "aktif"}
	if err := r.DB.Create(c).Error; err != nil {
		return 0, err
	}
	return c.ID, nil
}

// FindCompany mencari perusahaan dari ID-nya (nil bila tidak ada).
func (r *SaasRepo) FindCompany(id int64) (*models.Company, error) {
	var c models.Company
	err := r.DB.First(&c, id).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, nil
	}
	return &c, err
}

// ListCompanies mengembalikan semua perusahaan berurutan dibuat.
func (r *SaasRepo) ListCompanies() ([]models.Company, error) {
	out := []models.Company{}
	err := r.DB.Order("id").Find(&out).Error
	return out, err
}

// CountUsersPerCompany menghitung total akun tenant per perusahaan.
func (r *SaasRepo) CountUsersPerCompany() (map[int64]int, error) {
	type row struct {
		CompanyID int64
		N         int
	}
	var rows []row
	err := r.DB.Table("users").
		Select("company_id, COUNT(*) AS n").
		Where("company_id IS NOT NULL").
		Group("company_id").Scan(&rows).Error
	if err != nil {
		return nil, err
	}
	out := map[int64]int{}
	for _, x := range rows {
		out[x.CompanyID] = x.N
	}
	return out, nil
}

// CountAllTenantUsers menghitung seluruh akun tenant (bukan master).
func (r *SaasRepo) CountAllTenantUsers() (int, error) {
	var n int64
	err := r.DB.Table("users").Where("company_id IS NOT NULL").Count(&n).Error
	return int(n), err
}

// ---------- Plans ----------

// ListPlans mengembalikan semua paket berurutan tampil.
func (r *SaasRepo) ListPlans() ([]models.Plan, error) {
	out := []models.Plan{}
	err := r.DB.Order("urutan, id").Find(&out).Error
	return out, err
}

// ListPlansAktif hanya paket yang aktif dijual.
func (r *SaasRepo) ListPlansAktif() ([]models.Plan, error) {
	out := []models.Plan{}
	err := r.DB.Where("aktif = 1").Order("urutan, id").Find(&out).Error
	return out, err
}

// CountPlans menghitung paket yang sudah ada (untuk seed platform).
func (r *SaasRepo) CountPlans() (int, error) {
	var n int64
	err := r.DB.Table("plans").Count(&n).Error
	return int(n), err
}

// InsertPlan menyimpan paket baru.
func (r *SaasRepo) InsertPlan(p *models.Plan) error {
	return r.DB.Create(p).Error
}

// FindPlan mencari paket dari ID-nya.
func (r *SaasRepo) FindPlan(id int64) (*models.Plan, error) {
	var p models.Plan
	err := r.DB.First(&p, id).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, nil
	}
	return &p, err
}

// ---------- Subscriptions ----------

// SubscriptionTerakhir mengambil baris langganan ACUAN sebuah
// perusahaan: baris berstatus 'aktif' dengan id terbesar. Bila tidak
// ada baris aktif, baris terakhir apa pun (agar status efektif tetap
// dapat dihitung sebagai kedaluwarsa).
func (r *SaasRepo) SubscriptionTerakhir(companyID int64) (*models.Subscription, error) {
	var s models.Subscription
	err := r.DB.Where("company_id = ?", companyID).
		Order("CASE WHEN status = 'aktif' THEN 0 ELSE 1 END, id DESC").
		First(&s).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, nil
	}
	return &s, err
}

// InsertSubscription menyimpan periode langganan baru.
func (r *SaasRepo) InsertSubscription(s *models.Subscription) error {
	return r.DB.Create(s).Error
}

// TandaiLanggananSelesai menutup baris langganan aktif perusahaan
// (dipakai sebelum baris baru diterbitkan pada fase billing).
func (r *SaasRepo) TandaiLanggananSelesai(companyID int64) error {
	return r.DB.Table("subscriptions").
		Where("company_id = ? AND status = 'aktif'", companyID).
		Update("status", "selesai").Error
}

// InsertPayment menyimpan transaksi pembayaran (dipakai fase billing).
func (r *SaasRepo) InsertPayment(p *models.Payment) error {
	return r.DB.Create(p).Error
}

// ---------- Payments (Fase 2) ----------

// FindPaymentByOrderID mencari pembayaran dari order_id Midtrans-nya
// (nil bila tidak ada) — jalur webhook.
func (r *SaasRepo) FindPaymentByOrderID(orderID string) (*models.Payment, error) {
	var p models.Payment
	err := r.DB.Where("order_id = ?", orderID).First(&p).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, nil
	}
	return &p, err
}

// ListPaymentsByCompany mengembalikan riwayat pembayaran satu
// perusahaan, terbaru lebih dulu.
func (r *SaasRepo) ListPaymentsByCompany(companyID int64) ([]models.Payment, error) {
	out := []models.Payment{}
	err := r.DB.Where("company_id = ?", companyID).
		Order("id DESC").Find(&out).Error
	return out, err
}

// SimpanPayment memperbarui kolom-kolom hasil proses pada satu
// pembayaran (status, token Snap, payload, paid_at) — dipanggil
// checkout & webhook dengan struct yang sudah dimutasi.
func (r *SaasRepo) SimpanPayment(p *models.Payment) error {
	return r.DB.Model(&models.Payment{}).Where("id = ?", p.ID).Updates(map[string]any{
		"status":       p.Status,
		"snap_token":   p.SnapToken,
		"redirect_url": p.RedirectURL,
		"payload":      p.Payload,
		"paid_at":      p.PaidAt,
	}).Error
}

// ListSubscriptionsByCompany mengembalikan seluruh riwayat langganan
// satu perusahaan, terbaru lebih dulu.
func (r *SaasRepo) ListSubscriptionsByCompany(companyID int64) ([]models.Subscription, error) {
	out := []models.Subscription{}
	err := r.DB.Where("company_id = ?", companyID).
		Order("id DESC").Find(&out).Error
	return out, err
}

// ---------- Platform settings (Fase 2) ----------

// AmbilSemuaPlatformSettings mengembalikan peta kunci → nilai
// TERENKRIPSI mentah dari tabel platform_settings. Dekripsi adalah
// urusan service (ia yang memegang kunci dari env).
func (r *SaasRepo) AmbilSemuaPlatformSettings() (map[string]string, error) {
	rows := []models.PlatformSetting{}
	if err := r.DB.Find(&rows).Error; err != nil {
		return nil, err
	}
	out := map[string]string{}
	for _, row := range rows {
		out[row.Kunci] = row.NilaiTerenkripsi
	}
	return out, nil
}

// SimpanPlatformSetting menulis (atau menimpa) satu nilai terenkripsi.
func (r *SaasRepo) SimpanPlatformSetting(kunci, nilaiTerenkripsi string) error {
	return r.DB.Save(&models.PlatformSetting{
		Kunci: kunci, NilaiTerenkripsi: nilaiTerenkripsi,
	}).Error
}

// HapusPlatformSetting membuang satu kunci (penghapusan kredensial
// oleh Master) — kunci yang tidak ada diabaikan.
func (r *SaasRepo) HapusPlatformSetting(kunci string) error {
	return r.DB.Delete(&models.PlatformSetting{}, "kunci = ?", kunci).Error
}

// ---------- Bawaan tenant ----------

// SeedTenantDefaults mengisi bawaan satu perusahaan: enam peran
// tenant dari matriks kode (rbac.DefaultMatrix — peran puncak
// "Owner") beserta izinnya, dan baris pengaturan org.nama berisi
// nama perusahaan (kop dokumen tenant tidak boleh jatuh ke bawaan
// registri "PT Nusantara Karya"). Idempoten per item: peran yang
// sudah ada tidak ditimpa (pembagian yang diubah Owner berlaku);
// baris settings hanya disisipkan bila belum ada.
func SeedTenantDefaults(db *gorm.DB, companyID int64, namaPerusahaan string) error {
	return db.Transaction(func(tx *gorm.DB) error {
		rr := &RoleRepo{DB: tx}
		if err := rr.EnsureDefaultsFor(companyID); err != nil {
			return err
		}
		// Baris organizations induk unit milik tenant (dibuat sekali).
		var nOrg int64
		if err := tx.Table("organizations").
			Where("company_id = ?", companyID).Count(&nOrg).Error; err != nil {
			return err
		}
		if nOrg == 0 {
			if err := tx.Exec("INSERT INTO organizations (name, company_id) VALUES (?, ?)",
				namaPerusahaan, companyID).Error; err != nil {
				return err
			}
		}
		var n int64
		if err := tx.Table("settings").
			Where("company_id = ? AND setting_key = ?", companyID, "org.nama").
			Count(&n).Error; err != nil {
			return err
		}
		if n == 0 {
			row := &models.Setting{
				CompanyID: companyID, Key: "org.nama", Value: namaPerusahaan,
				Type: "teks", Description: "Nama organisasi pada kop dokumen (diisi otomatis saat pendaftaran perusahaan)",
			}
			if err := tx.Create(row).Error; err != nil {
				return err
			}
		}
		return nil
	})
}
