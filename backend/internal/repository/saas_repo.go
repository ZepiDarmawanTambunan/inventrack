package repository

// SaasRepo mengakses tabel platform SaaS (Fase 1, migrasi 000007):
// companies, plans, subscriptions, payments, platform_settings.
// Berbeda dari repo tenant lain, repo ini memang LINTAS perusahaan —
// pemanggilnya adalah SaasService (pendaftaran, status langganan,
// ringkasan Master), bukan handler tenant biasa.

import (
	"errors"
	"strings"
	"time"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"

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

// UpdateCompanyStatus mengubah status perusahaan (aktif | suspend)
// — penangguhan & pengaktifan oleh Master (Fase 3).
func (r *SaasRepo) UpdateCompanyStatus(id int64, status string) error {
	return r.DB.Model(&models.Company{}).Where("id = ?", id).
		Update("status", status).Error
}

// CountItemsPerCompany menghitung total barang per perusahaan
// (untuk daftar perusahaan panel Master, Fase 3).
func (r *SaasRepo) CountItemsPerCompany() (map[int64]int, error) {
	type row struct {
		CompanyID int64
		N         int
	}
	var rows []row
	err := r.DB.Table("items").
		Select("company_id, COUNT(*) AS n").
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

// OwnerOf mengembalikan akun Owner pertama (id terkecil) sebuah
// perusahaan — pemilik yang mendaftar pertama kali. Nil bila
// perusahaan belum memiliki akun berperan Owner.
func (r *SaasRepo) OwnerOf(companyID int64) (*models.User, error) {
	var u models.User
	err := r.DB.Where("company_id = ? AND role = ?", companyID, models.RoleOwner).
		Order("id").First(&u).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, nil
	}
	return &u, err
}

// HitunganPerusahaan menghitung agregat ringkas satu perusahaan
// untuk halaman detail Master: jumlah barang, peminjaman, dan
// pengajuan persetujuan.
func (r *SaasRepo) HitunganPerusahaan(companyID int64) (barang, peminjaman, pengajuan int, err error) {
	hitung := func(tabel string) (int, error) {
		var n int64
		e := r.DB.Table(tabel).Where("company_id = ?", companyID).Count(&n).Error
		return int(n), e
	}
	if barang, err = hitung("items"); err != nil {
		return
	}
	if peminjaman, err = hitung("loans"); err != nil {
		return
	}
	pengajuan, err = hitung("approvals")
	return
}

// ListUsersOfCompany mengembalikan seluruh akun satu perusahaan
// (untuk detail perusahaan panel Master), berurutan dibuat.
func (r *SaasRepo) ListUsersOfCompany(companyID int64) ([]models.User, error) {
	out := []models.User{}
	err := r.DB.Where("company_id = ?", companyID).Order("id").Find(&out).Error
	return out, err
}

// ListUsersSemua mengembalikan akun Master platform (is_master) —
// dipakai penjaga nonaktifkan di service panel Master.
func (r *SaasRepo) FindUserByID(id int64) (*models.User, error) {
	var u models.User
	err := r.DB.First(&u, id).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, nil
	}
	return &u, err
}

// SetUserAktif mengubah status aktif satu akun (panel Master).
func (r *SaasRepo) SetUserAktif(id int64, aktif bool) error {
	return r.DB.Model(&models.User{}).Where("id = ?", id).
		Update("active", aktif).Error
}

// AkunTenantBaris adalah satu akun tenant + nama perusahaannya,
// hasil join untuk daftar akun global panel Master.
type AkunTenantBaris struct {
	ID             int64  `gorm:"column:id"`
	Nama           string `gorm:"column:nama"`
	Email          string `gorm:"column:email"`
	Peran          string `gorm:"column:peran"`
	PeranTambahan  string `gorm:"column:peran_tambahan"`
	Aktif          bool   `gorm:"column:aktif"`
	DibuatPada     string `gorm:"column:dibuat_pada"`
	CompanyID      int64  `gorm:"column:company_id"`
	NamaPerusahaan string `gorm:"column:nama_perusahaan"`
}

// AkunTenantFilter adalah saringan daftar akun global Master.
type AkunTenantFilter struct {
	Q         string // cocokkan nama / email / nama perusahaan (LIKE)
	CompanyID int64  // 0 = semua perusahaan
	Aktif     *bool  // nil = semua status
	Limit     int
	Offset    int
}

// ListAkunTenant mengembalikan satu halaman akun tenant (BUKAN akun
// Master) beserta total keseluruhan hasil saringan.
func (r *SaasRepo) ListAkunTenant(f AkunTenantFilter) ([]AkunTenantBaris, int, error) {
	q := r.DB.Table("users").
		Joins("JOIN companies ON companies.id = users.company_id")
	if f.Q != "" {
		// Wildcard LIKE dilolapkan — pola yang sama seperti
		// pencarian barang (kalau tidak, q="%" memanen semua akun).
		aman := strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`).Replace(f.Q)
		suka := "%" + aman + "%"
		q = q.Where("users.name LIKE ? OR users.email LIKE ? OR companies.nama LIKE ?", suka, suka, suka)
	}
	if f.CompanyID != 0 {
		q = q.Where("users.company_id = ?", f.CompanyID)
	}
	if f.Aktif != nil {
		q = q.Where("users.active = ?", *f.Aktif)
	}
	var total int64
	if err := q.Count(&total).Error; err != nil {
		return nil, 0, err
	}
	out := []AkunTenantBaris{}
	err := q.Select("users.id AS id, users.name AS nama, users.email AS email, " +
		"users.role AS peran, users.extra_role AS peran_tambahan, users.active AS aktif, " +
		"users.created_at AS dibuat_pada, users.company_id AS company_id, companies.nama AS nama_perusahaan").
		Order("users.id DESC").Limit(f.Limit).Offset(f.Offset).Scan(&out).Error
	return out, int(total), err
}

// ---------- Paket (CRUD Master, Fase 3) ----------

// UpdatePlan memperbarui kolom-kolom paket yang diberikan.
func (r *SaasRepo) UpdatePlan(id int64, kolom map[string]any) error {
	return r.DB.Model(&models.Plan{}).Where("id = ?", id).Updates(kolom).Error
}

// DeletePlan menghapus satu paket (penjaga riwayat ada di service).
func (r *SaasRepo) DeletePlan(id int64) error {
	return r.DB.Delete(&models.Plan{}, id).Error
}

// CountPlanReferences menghitung baris payments + subscriptions yang
// merujuk satu paket — paket bersejarah tidak boleh dihapus.
func (r *SaasRepo) CountPlanReferences(planID int64) (int, error) {
	var nPay, nSub int64
	if err := r.DB.Table("payments").Where("plan_id = ?", planID).Count(&nPay).Error; err != nil {
		return 0, err
	}
	if err := r.DB.Table("subscriptions").Where("plan_id = ?", planID).Count(&nSub).Error; err != nil {
		return 0, err
	}
	return int(nPay + nSub), nil
}

// ---------- Pembayaran lintas perusahaan (Master, Fase 3) ----------

// ListPaymentsSemua mengembalikan satu halaman pembayaran dari
// SEMUA perusahaan (terbaru lebih dulu), tersaring status bila
// diberikan, beserta total hasil saringan.
func (r *SaasRepo) ListPaymentsSemua(status string, limit, offset int) ([]models.Payment, int, error) {
	q := r.DB.Model(&models.Payment{})
	if status != "" {
		q = q.Where("status = ?", status)
	}
	var total int64
	if err := q.Count(&total).Error; err != nil {
		return nil, 0, err
	}
	out := []models.Payment{}
	err := q.Order("id DESC").Limit(limit).Offset(offset).Find(&out).Error
	return out, int(total), err
}

// ListPaymentsTerbaru mengembalikan n pembayaran paling akhir
// (untuk dashboard Master).
func (r *SaasRepo) ListPaymentsTerbaru(n int) ([]models.Payment, error) {
	out := []models.Payment{}
	err := r.DB.Order("id DESC").Limit(n).Find(&out).Error
	return out, err
}

// StatistikPembayaran menyusun agregat pendapatan platform:
// total lunas sepanjang masa, lunas pada bulan berjalan (dari
// paid_at), dan jumlah pembayaran per status.
func (r *SaasRepo) StatistikPembayaran() (totalLunas, lunasBulanIni int64, perStatus map[string]int, err error) {
	if err = r.DB.Table("payments").Where("status = 'lunas'").
		Select("COALESCE(SUM(jumlah), 0)").Scan(&totalLunas).Error; err != nil {
		return
	}
	awalBulan := time.Now().Format("2006-01") + "-01"
	if err = r.DB.Table("payments").
		Where("status = 'lunas' AND paid_at >= ?", awalBulan).
		Select("COALESCE(SUM(jumlah), 0)").Scan(&lunasBulanIni).Error; err != nil {
		return
	}
	type baris struct {
		Status string
		N      int
	}
	var rows []baris
	if err = r.DB.Table("payments").Select("status, COUNT(*) AS n").
		Group("status").Scan(&rows).Error; err != nil {
		return
	}
	perStatus = map[string]int{}
	for _, x := range rows {
		perStatus[x.Status] = x.N
	}
	return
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

// FindPaymentByOrderIDTerkunci seperti FindPaymentByOrderID, tetapi
// SELECT ... FOR UPDATE: bacaan TERKINI (bukan snapshot transaksi)
// sekaligus mengunci baris pembayaran sampai transaksi selesai.
// Dipakai transaksi settlement webhook — tanpa kunci ini, webhook
// yang sama yang tiba bersamaan semuanya membaca status lama
// ("belum lunas") dari snapshot REPEATABLE READ dan masing-masing
// menerbitkan langganan (temuan ronde review 2026-10-30: 8 webhook
// paralel → 8 baris langganan untuk 1 pembayaran).
func (r *SaasRepo) FindPaymentByOrderIDTerkunci(orderID string) (*models.Payment, error) {
	var p models.Payment
	err := r.DB.Clauses(clause.Locking{Strength: "UPDATE"}).
		Where("order_id = ?", orderID).First(&p).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, nil
	}
	return &p, err
}

// KunciPerusahaan mengunci baris perusahaan (SELECT ... FOR UPDATE)
// di dalam transaksi yang sedang berjalan. Semua penerbitan
// langganan untuk satu perusahaan (settlement webhook &
// perpanjangan manual Master) mengambil kunci ini lebih dulu,
// sehingga hitung-tumpuk "baca berakhir terakhir → terbitkan
// periode baru" terserialisasi per perusahaan dan tidak ada
// perpanjangan yang hilang tertimpa balapan (temuan ronde review
// 2026-10-30: dua settlement paralel hanya menumpuk satu bulan).
func (r *SaasRepo) KunciPerusahaan(companyID int64) error {
	var c models.Company
	return r.DB.Clauses(clause.Locking{Strength: "UPDATE"}).First(&c, companyID).Error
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
