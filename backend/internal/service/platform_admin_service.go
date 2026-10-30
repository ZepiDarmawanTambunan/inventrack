package service

// PlatformAdminService (SaaS Fase 3): panel Master penuh —
// monitoring & pengelolaan perusahaan, akun lintas perusahaan,
// CRUD paket langganan, dan daftar pembayaran platform.
//
// Berbeda dari service tenant, service ini LINTAS perusahaan:
// pemanggilnya selalu akun Master (dijaga RequireMaster di router).
// Tindakan Master yang menyentuh satu perusahaan dicatat di log
// aktivitas perusahaan itu (terlihat oleh Owner-nya) DAN di log
// server (slog) — tidak ada perubahan senyap dari level platform.

import (
	"fmt"
	"log/slog"
	"strings"
	"time"

	"golang.org/x/crypto/bcrypt"
	"gorm.io/gorm"

	"inventrack/backend/internal/models"
	"inventrack/backend/internal/repository"
	"inventrack/backend/internal/util"
)

// PlatformAdminService menampung repo platform untuk panel Master.
type PlatformAdminService struct {
	Repo  *repository.SaasRepo
	Saas  *SaasService
	Logs  *repository.LogRepo
	Users *repository.UserRepo
}

// ErrSandiSalah menandai verifikasi kata sandi SAAT INI yang gagal
// pada ganti sandi Master — dipetakan handler ke 401 (berbeda dari
// sesi berakhir: token pemanggil tetap sah, hanya sandinya keliru).
type ErrSandiSalah struct{ Msg string }

func (e ErrSandiSalah) Error() string { return e.Msg }

// GantiSandiMaster mengubah kata sandi akun Master yang sedang
// masuk (PUT /master/sandi — celah yang dicatat PANDUAN §12.1 &
// PENJELASAN_KODE §22.11 kini tertutup):
//   - sandi saat ini diverifikasi bcrypt → keliru: ErrSandiSalah
//     (401) berpesan "Kata sandi saat ini salah."
//   - sandi baru minimal 8 karakter & tidak boleh sama dengan
//     sandi saat ini → ErrValidasi (422).
//   - sukses: hash baru disimpan; sesi pemanggil TIDAK diakhiri
//     (token lama tetap berlaku — AuthChecked memuat akun per
//     request, bukan sandinya). Perubahan dicatat di log server
//     TANPA nilai sandi apa pun.
func (s *PlatformAdminService) GantiSandiMaster(actor *util.Claims, sandiSaatIni, sandiBaru string) error {
	u, err := s.Users.FindByID(actor.UserID)
	if err != nil {
		return err
	}
	if u == nil || !u.IsMaster {
		// Pertahanan berlapis di balik RequireMaster di router.
		return &ErrTidakBerhak{Msg: "Hanya akun Master yang dapat mengubah sandi Master."}
	}
	if bcrypt.CompareHashAndPassword([]byte(u.PasswordHash), []byte(sandiSaatIni)) != nil {
		return ErrSandiSalah{Msg: "Kata sandi saat ini salah."}
	}
	if len([]rune(sandiBaru)) < 8 {
		return ErrValidasi{Msg: "Kata sandi baru minimal 8 karakter."}
	}
	if strings.TrimSpace(sandiBaru) == "" {
		return ErrValidasi{Msg: "Kata sandi baru tidak boleh hanya berisi spasi."}
	}
	if sandiBaru == sandiSaatIni {
		return ErrValidasi{Msg: "Kata sandi baru tidak boleh sama dengan kata sandi saat ini."}
	}
	hash, err := bcrypt.GenerateFromPassword([]byte(sandiBaru), bcrypt.DefaultCost)
	if err != nil {
		return err
	}
	if err := s.Users.UpdatePasswordHash(u.ID, string(hash)); err != nil {
		return err
	}
	slog.Info("kata sandi akun Master diubah dari panel platform",
		"user_id", u.ID, "email", u.Email)
	return nil
}

// ---------- Bentuk tampilan (view) panel Master ----------

// PerusahaanMasterView adalah satu baris daftar perusahaan.
type PerusahaanMasterView struct {
	ID         int64                     `json:"id"`
	Nama       string                    `json:"nama"`
	Status     string                    `json:"status"` // companies.status: aktif | suspend
	Owner      *models.PerusahaanRingkas `json:"owner,omitempty"`
	OwnerEmail string                    `json:"owner_email,omitempty"`
	JmlAkun    int                       `json:"jml_akun"`
	JmlBarang  int                       `json:"jml_barang"`
	Langganan  *models.LanggananRingkas  `json:"langganan"`
	DibuatPada string                    `json:"dibuat_pada"`
}

// DaftarPerusahaanView adalah satu halaman daftar perusahaan.
type DaftarPerusahaanView struct {
	Daftar     []PerusahaanMasterView `json:"daftar"`
	Total      int                    `json:"total"`
	Halaman    int                    `json:"halaman"`
	PerHalaman int                    `json:"per_halaman"`
}

// AkunMasterView adalah satu akun tenant pada panel Master.
type AkunMasterView struct {
	ID            int64                     `json:"id"`
	Nama          string                    `json:"nama"`
	Email         string                    `json:"email"`
	Peran         string                    `json:"peran"`
	PeranTambahan string                    `json:"peran_tambahan,omitempty"`
	Aktif         bool                      `json:"aktif"`
	DibuatPada    string                    `json:"dibuat_pada,omitempty"`
	Perusahaan    *models.PerusahaanRingkas `json:"perusahaan,omitempty"`
}

// DaftarAkunView adalah satu halaman daftar akun global.
type DaftarAkunView struct {
	Daftar     []AkunMasterView `json:"daftar"`
	Total      int              `json:"total"`
	Halaman    int              `json:"halaman"`
	PerHalaman int              `json:"per_halaman"`
}

// LanggananRiwayatView adalah satu baris riwayat langganan lengkap
// dengan nama paketnya (bila berasal dari paket).
type LanggananRiwayatView struct {
	ID        int64  `json:"id"`
	Jenis     string `json:"jenis"`
	Status    string `json:"status"`
	Mulai     string `json:"mulai"`
	Berakhir  string `json:"berakhir"`
	PlanID    *int64 `json:"plan_id,omitempty"`
	NamaPaket string `json:"nama_paket,omitempty"`
	PaymentID *int64 `json:"payment_id,omitempty"`
}

// DetailPerusahaanView adalah halaman detail satu perusahaan.
type DetailPerusahaanView struct {
	Perusahaan        *models.Company          `json:"perusahaan"`
	Owner             *AkunMasterView          `json:"owner,omitempty"`
	Langganan         *models.LanggananRingkas `json:"langganan"`
	Akun              []AkunMasterView         `json:"akun"`
	Hitungan          HitunganPerusahaanView   `json:"hitungan"`
	RiwayatLangganan  []LanggananRiwayatView   `json:"riwayat_langganan"`
	RiwayatPembayaran []PembayaranMasterView   `json:"riwayat_pembayaran"`
}

// HitunganPerusahaanView adalah agregat isi satu perusahaan.
type HitunganPerusahaanView struct {
	Barang     int `json:"barang"`
	Peminjaman int `json:"peminjaman"`
	Pengajuan  int `json:"pengajuan"`
}

// PembayaranMasterView adalah satu baris pembayaran lintas
// perusahaan (dipakai daftar pembayaran & dashboard Master).
type PembayaranMasterView struct {
	ID         int64                     `json:"id"`
	Perusahaan *models.PerusahaanRingkas `json:"perusahaan"`
	PlanID     *int64                    `json:"plan_id,omitempty"`
	NamaPaket  string                    `json:"nama_paket,omitempty"`
	OrderID    string                    `json:"order_id"`
	Jumlah     int64                     `json:"jumlah"`
	Status     string                    `json:"status"`
	DibuatPada string                    `json:"dibuat_pada,omitempty"`
	PaidAt     string                    `json:"paid_at,omitempty"`
}

// PembayaranMasterViewDari menyusun tampilan satu pembayaran.
func PembayaranMasterViewDari(p models.Payment, namaPerusahaan string, namaPaket map[int64]string) PembayaranMasterView {
	v := PembayaranMasterView{
		ID: p.ID, PlanID: p.PlanID, OrderID: p.OrderID, Jumlah: p.Jumlah,
		Status: p.Status, DibuatPada: p.Dibuat, PaidAt: p.PaidAt,
		Perusahaan: &models.PerusahaanRingkas{ID: p.CompanyID, Nama: namaPerusahaan},
	}
	if p.PlanID != nil {
		v.NamaPaket = namaPaket[*p.PlanID]
	}
	return v
}

// PembayaranRingkasanView adalah agregat pendapatan untuk halaman
// pembayaran Master.
type PembayaranRingkasanView struct {
	TotalLunas    int64          `json:"total_lunas"`
	LunasBulanIni int64          `json:"lunas_bulan_ini"`
	PerStatus     map[string]int `json:"per_status"`
}

// DaftarPembayaranView adalah ringkasan + satu halaman pembayaran.
type DaftarPembayaranView struct {
	Ringkasan  PembayaranRingkasanView `json:"ringkasan"`
	Daftar     []PembayaranMasterView  `json:"daftar"`
	Total      int                     `json:"total"`
	Halaman    int                     `json:"halaman"`
	PerHalaman int                     `json:"per_halaman"`
}

// HasilPerpanjangView adalah keadaan langganan sesudah perpanjangan
// manual oleh Master.
type HasilPerpanjangView struct {
	Jenis     string                   `json:"jenis"`
	Mulai     string                   `json:"mulai"`
	Berakhir  string                   `json:"berakhir"`
	Langganan *models.LanggananRingkas `json:"langganan"`
}

// ---------- Pembantu ----------

func (s *PlatformAdminService) petaNamaPaket() map[int64]string {
	out := map[int64]string{}
	if plans, err := s.Repo.ListPlans(); err == nil {
		for _, p := range plans {
			out[p.ID] = p.Nama
		}
	}
	return out
}

func (s *PlatformAdminService) petaNamaPerusahaan() map[int64]string {
	out := map[int64]string{}
	if comps, err := s.Repo.ListCompanies(); err == nil {
		for _, c := range comps {
			out[c.ID] = c.Nama
		}
	}
	return out
}

// logKePerusahaan mencatat tindakan Master ke log aktivitas
// perusahaan sasaran (CompanyID = perusahaan sasaran, pelaku =
// akun Master) — Owner perusahaan itu dapat melihatnya di menu
// Log Aktivitas, dan tindakan yang sama juga masuk log server.
func (s *PlatformAdminService) logKePerusahaan(actor *util.Claims, companyID int64, action, desc string) {
	_ = s.Logs.Insert(models.ActivityLog{
		CompanyID: companyID,
		UserID:    &actor.UserID, UserName: actor.Name,
		Action: action, Entity: "companies", EntityID: fmt.Sprint(companyID),
		Description: desc,
	})
	slog.Info("tindakan master pada perusahaan",
		"aksi", action, "company_id", companyID, "oleh", actor.Email, "keterangan", desc)
}

func akunViewDari(u *models.User, namaPerusahaan string) AkunMasterView {
	v := AkunMasterView{
		ID: u.ID, Nama: u.Name, Email: u.Email, Peran: u.Role,
		PeranTambahan: u.ExtraRole, Aktif: u.Active, DibuatPada: u.DibuatPada,
	}
	if u.CompanyID != nil {
		v.Perusahaan = &models.PerusahaanRingkas{ID: *u.CompanyID, Nama: namaPerusahaan}
	}
	return v
}

// ---------- Perusahaan ----------

// DaftarPerusahaan menyusun daftar perusahaan untuk panel Master:
// cari bebas (nama perusahaan / nama / email owner), saring status
// EFEKTIF langganan, dan paginasi. Penyaringan status dilakukan di
// memori sesudah status efektif dihitung per perusahaan — jumlah
// perusahaan platform masih kecil dan cara ini menjamin saringan
// selalu konsisten dengan status yang ditampilkan.
func (s *PlatformAdminService) DaftarPerusahaan(q, status string, halaman, perHalaman int) (*DaftarPerusahaanView, error) {
	comps, err := s.Repo.ListCompanies()
	if err != nil {
		return nil, err
	}
	jmlAkun, err := s.Repo.CountUsersPerCompany()
	if err != nil {
		return nil, err
	}
	jmlBarang, err := s.Repo.CountItemsPerCompany()
	if err != nil {
		return nil, err
	}
	q = strings.ToLower(strings.TrimSpace(q))
	semua := []PerusahaanMasterView{}
	now := time.Now()
	for _, c := range comps {
		owner, err := s.Repo.OwnerOf(c.ID)
		if err != nil {
			return nil, err
		}
		sub, err := s.Repo.SubscriptionTerakhir(c.ID)
		if err != nil {
			return nil, err
		}
		v := PerusahaanMasterView{
			ID: c.ID, Nama: c.Nama, Status: c.Status,
			JmlAkun: jmlAkun[c.ID], JmlBarang: jmlBarang[c.ID],
			Langganan: LanggananDari(sub, c.Status, now), DibuatPada: c.DibuatPada,
		}
		if owner != nil {
			v.Owner = &models.PerusahaanRingkas{ID: owner.ID, Nama: owner.Name}
			v.OwnerEmail = owner.Email
		}
		if status != "" && v.Langganan.StatusEfektif != status {
			continue
		}
		if q != "" {
			cocok := strings.Contains(strings.ToLower(c.Nama), q) ||
				(owner != nil && (strings.Contains(strings.ToLower(owner.Name), q) ||
					strings.Contains(strings.ToLower(owner.Email), q)))
			if !cocok {
				continue
			}
		}
		semua = append(semua, v)
	}
	total := len(semua)
	mulai := (halaman - 1) * perHalaman
	if mulai > total {
		mulai = total
	}
	akhir := mulai + perHalaman
	if akhir > total {
		akhir = total
	}
	return &DaftarPerusahaanView{
		Daftar: semua[mulai:akhir], Total: total,
		Halaman: halaman, PerHalaman: perHalaman,
	}, nil
}

// DetailPerusahaan menyusun halaman detail satu perusahaan.
func (s *PlatformAdminService) DetailPerusahaan(id int64) (*DetailPerusahaanView, error) {
	comp, err := s.Repo.FindCompany(id)
	if err != nil {
		return nil, err
	}
	if comp == nil {
		return nil, ErrTidakKetemu{"perusahaan tidak ditemukan"}
	}
	lang, _, err := s.Saas.StatusLangganan(id)
	if err != nil {
		return nil, err
	}
	owner, err := s.Repo.OwnerOf(id)
	if err != nil {
		return nil, err
	}
	users, err := s.Repo.ListUsersOfCompany(id)
	if err != nil {
		return nil, err
	}
	barang, peminjaman, pengajuan, err := s.Repo.HitunganPerusahaan(id)
	if err != nil {
		return nil, err
	}
	subs, err := s.Repo.ListSubscriptionsByCompany(id)
	if err != nil {
		return nil, err
	}
	pays, err := s.Repo.ListPaymentsByCompany(id)
	if err != nil {
		return nil, err
	}
	namaPaket := s.petaNamaPaket()
	v := &DetailPerusahaanView{
		Perusahaan: comp, Langganan: lang,
		Akun:              []AkunMasterView{},
		Hitungan:          HitunganPerusahaanView{Barang: barang, Peminjaman: peminjaman, Pengajuan: pengajuan},
		RiwayatLangganan:  []LanggananRiwayatView{},
		RiwayatPembayaran: []PembayaranMasterView{},
	}
	if owner != nil {
		ov := akunViewDari(owner, comp.Nama)
		v.Owner = &ov
	}
	for _, u := range users {
		u2 := u
		v.Akun = append(v.Akun, akunViewDari(&u2, comp.Nama))
	}
	for _, sb := range subs {
		rv := LanggananRiwayatView{
			ID: sb.ID, Jenis: sb.Jenis, Status: sb.Status, Mulai: sb.Mulai,
			Berakhir: sb.Berakhir, PlanID: sb.PlanID, PaymentID: sb.PaymentID,
		}
		if sb.PlanID != nil {
			rv.NamaPaket = namaPaket[*sb.PlanID]
		}
		v.RiwayatLangganan = append(v.RiwayatLangganan, rv)
	}
	for _, p := range pays {
		v.RiwayatPembayaran = append(v.RiwayatPembayaran,
			PembayaranMasterViewDari(p, comp.Nama, namaPaket))
	}
	return v, nil
}

// UbahStatusPerusahaan menangguhkan (suspend) atau mengaktifkan
// kembali satu perusahaan. Status perusahaan menang atas hitungan
// langganan: perusahaan suspend langsung terkunci (lihat
// SubscriptionGuard — allowlist-nya menyempit ke /auth/me + /tiket).
func (s *PlatformAdminService) UbahStatusPerusahaan(actor *util.Claims, id int64, statusBaru, alasan string) (*models.Company, error) {
	comp, err := s.Repo.FindCompany(id)
	if err != nil {
		return nil, err
	}
	if comp == nil {
		return nil, ErrTidakKetemu{"perusahaan tidak ditemukan"}
	}
	if statusBaru != "aktif" && statusBaru != "suspend" {
		return nil, ErrValidasi{"status perusahaan tidak sah: " + statusBaru}
	}
	if err := s.Repo.UpdateCompanyStatus(id, statusBaru); err != nil {
		return nil, err
	}
	comp.Status = statusBaru
	if statusBaru == "suspend" {
		desc := "Master menangguhkan perusahaan " + comp.Nama
		if a := strings.TrimSpace(alasan); a != "" {
			desc += " — alasan: " + a
		}
		s.logKePerusahaan(actor, id, "COMPANY_SUSPEND", desc)
	} else {
		s.logKePerusahaan(actor, id, "COMPANY_ACTIVATE",
			"Master mengaktifkan kembali perusahaan "+comp.Nama)
	}
	return comp, nil
}

// PerpanjangInput adalah body perpanjangan manual: tepat SATU dari
// Bulan / Tanggal yang diisi.
type PerpanjangInput struct {
	Bulan   *int    `json:"bulan"`
	Tanggal *string `json:"tanggal"`
	Catatan *string `json:"catatan"`
}

// PerpanjangManual menerbitkan langganan jenis 'manual' untuk satu
// perusahaan: dengan Bulan, masa baru MENUMPUK dari berakhir
// langganan berjalan bila masih berlaku (selain itu dari sekarang);
// dengan Tanggal, berakhir menjadi tanggal itu (mulai mengikuti
// kaidah menumpuk yang sama). Baris lama ditandai selesai lebih
// dulu — pola yang sama dengan penerbitan langganan oleh webhook.
func (s *PlatformAdminService) PerpanjangManual(actor *util.Claims, id int64, in PerpanjangInput) (*HasilPerpanjangView, error) {
	comp, err := s.Repo.FindCompany(id)
	if err != nil {
		return nil, err
	}
	if comp == nil {
		return nil, ErrTidakKetemu{"perusahaan tidak ditemukan"}
	}
	if (in.Bulan == nil) == (in.Tanggal == nil) {
		return nil, ErrValidasi{"isi tepat satu: jumlah bulan ATAU tanggal berakhir"}
	}
	if in.Bulan != nil {
		if *in.Bulan <= 0 {
			return nil, ErrValidasi{"jumlah bulan harus lebih dari 0"}
		}
		if *in.Bulan > 120 {
			return nil, ErrValidasi{"jumlah bulan maksimal 120 (10 tahun) per perpanjangan"}
		}
	}
	var tglBerakhir time.Time
	if in.Tanggal != nil {
		tgl, err := time.ParseInLocation("2006-01-02", strings.TrimSpace(*in.Tanggal), time.Local)
		if err != nil {
			return nil, ErrValidasi{"format tanggal harus YYYY-MM-DD"}
		}
		// Tanggal yang dipilih berlaku sampai AKHIR harinya.
		tglBerakhir = tgl.Add(23*time.Hour + 59*time.Minute + 59*time.Second)
		if tglBerakhir.Before(time.Now()) {
			return nil, ErrValidasi{"tanggal berakhir tidak boleh di masa lalu"}
		}
	}
	now := time.Now()
	fmtT := "2006-01-02 15:04:05"
	var sub *models.Subscription
	// Baca-tumpuk-terbit dalam SATU transaksi dengan baris
	// perusahaan TERKUNCI: tanpa ini, perpanjangan manual yang
	// berjalan bersamaan (atau bersamaan dengan settlement
	// webhook) membaca titik tumpuk yang sama dan salah satu
	// perpanjangan hilang tertimpa (temuan ronde review
	// 2026-10-30: 6 perpanjangan paralel hanya menumpuk 1 bulan).
	err = s.Repo.DB.Transaction(func(tx *gorm.DB) error {
		txRepo := &repository.SaasRepo{DB: tx}
		if err := txRepo.KunciPerusahaan(id); err != nil {
			return err
		}
		ref, err := txRepo.SubscriptionTerakhir(id)
		if err != nil {
			return err
		}
		// Titik tumpuk: berakhir langganan berjalan bila masih di
		// masa depan; selain itu sekarang.
		mulai := now
		if ref != nil {
			if akhirRef, err := time.ParseInLocation(fmtT, ref.Berakhir, time.Local); err == nil && akhirRef.After(now) {
				mulai = akhirRef
			}
		}
		var berakhir time.Time
		if in.Bulan != nil {
			berakhir = mulai.AddDate(0, *in.Bulan, 0)
		} else {
			berakhir = tglBerakhir
		}
		sub = &models.Subscription{
			CompanyID: id, Jenis: "manual", Status: "aktif",
			Mulai: mulai.Format(fmtT), Berakhir: berakhir.Format(fmtT),
		}
		if err := txRepo.TandaiLanggananSelesai(id); err != nil {
			return err
		}
		return txRepo.InsertSubscription(sub)
	})
	if err != nil {
		return nil, err
	}
	desc := fmt.Sprintf("Master memperpanjang langganan %s secara manual — periode baru %s s.d. %s",
		comp.Nama, sub.Mulai, sub.Berakhir)
	if in.Catatan != nil && strings.TrimSpace(*in.Catatan) != "" {
		desc += " — catatan: " + strings.TrimSpace(*in.Catatan)
	}
	s.logKePerusahaan(actor, id, "SUBSCRIPTION_EXTEND", desc)
	lang, _, err := s.Saas.StatusLangganan(id)
	if err != nil {
		return nil, err
	}
	return &HasilPerpanjangView{
		Jenis: "manual", Mulai: sub.Mulai, Berakhir: sub.Berakhir, Langganan: lang,
	}, nil
}

// ---------- Atur jangka waktu langganan (permintaan Master) ----------

// Mode-mode AturJangkaWaktu: satu-satunya jalan Master MENGURANGI
// masa langganan atau MENETAPKAN tanggal berakhir lampau —
// PerpanjangManual sengaja hanya menambah & menolak tanggal lalu.
const (
	ModeTambahHari      = "tambah_hari"
	ModeTambahBulan     = "tambah_bulan"
	ModeKurangiHari     = "kurangi_hari"
	ModeKurangiBulan    = "kurangi_bulan"
	ModeTetapkanTanggal = "tetapkan_tanggal"
)

// Batas durasi penyesuaian (selaras batas perpanjangan manual:
// 120 bulan; hari dibatasi setara ±10 tahun).
const (
	MaksAturBulan = 120
	MaksAturHari  = 3650
)

// AturLanggananInput adalah body POST
// /master/perusahaan/:id/langganan/atur. Tepat satu isian dipakai
// sesuai Mode: Hari (mode *_hari), Bulan (mode *_bulan), atau
// Tanggal (mode tetapkan_tanggal). Konfirmasi wajib bernilai true
// bila pengurangan menghasilkan masa berakhir di masa lalu —
// dialog konfirmasi UI adalah pemicunya, server menegakkan
// sisanya (tanpa konfirmasi → 422).
type AturLanggananInput struct {
	Mode       string  `json:"mode"`
	Hari       *int    `json:"hari"`
	Bulan      *int    `json:"bulan"`
	Tanggal    *string `json:"tanggal"`
	Konfirmasi bool    `json:"konfirmasi"`
	Catatan    *string `json:"catatan"`
}

// LabelModeAtur menerjemahkan mode penyesuaian untuk log.
func LabelModeAtur(mode string) string {
	switch mode {
	case ModeTambahHari:
		return "tambah hari"
	case ModeTambahBulan:
		return "tambah bulan"
	case ModeKurangiHari:
		return "kurangi hari"
	case ModeKurangiBulan:
		return "kurangi bulan"
	case ModeTetapkanTanggal:
		return "tetapkan tanggal berakhir"
	}
	return mode
}

// AturJangkaWaktu menyesuaikan masa langganan berjalan satu
// perusahaan dan menerbitkannya sebagai baris langganan jenis
// 'penyesuaian' (baris lama ditandai selesai, pola yang sama
// dengan penerbitan lain), di dalam SATU transaksi dengan baris
// perusahaan terkunci — penyesuaian paralel tidak saling
// menimpa. Kaidah per mode:
//
//   - tambah_*: menumpuk dari berakhir berjalan bila masih di
//     masa depan (mulai tetap awal periode berjalan), selain itu
//     periode baru mulai sekarang — sama seperti PerpanjangManual.
//   - kurangi_*: berakhir berjalan digeser mundur. PENJAGA:
//     hasilnya TIDAK boleh mendahului awal periode berjalan
//     (mulai baris acuan) → 422, arahkan ke tetapkan_tanggal
//     bila memang disengaja; dan bila hasilnya di masa lalu,
//     Konfirmasi wajib true → perusahaan terkunci SEKETIKA
//     oleh gerbang 402 (kecuali jalur langganan/tiket).
//   - tetapkan_tanggal: berakhir menjadi akhir hari tanggal itu,
//     termasuk tanggal lampau (kunci seketika) — satu-satunya
//     mode yang boleh melangkahi awal periode berjalan.
//
// Status perusahaan TIDAK disentuh: memperpanjang perusahaan
// suspend tidak mencabut suspend-nya (aturan Fase 3 tetap
// menang), dan hasil akhirnya langsung terbaca StatusLangganan.
func (s *PlatformAdminService) AturJangkaWaktu(actor *util.Claims, id int64, in AturLanggananInput) (*HasilPerpanjangView, error) {
	comp, err := s.Repo.FindCompany(id)
	if err != nil {
		return nil, err
	}
	if comp == nil {
		return nil, ErrTidakKetemu{"perusahaan tidak ditemukan"}
	}
	tambah := in.Mode == ModeTambahHari || in.Mode == ModeTambahBulan
	kurangi := in.Mode == ModeKurangiHari || in.Mode == ModeKurangiBulan
	var tglTetapkan time.Time
	switch in.Mode {
	case ModeTambahHari, ModeKurangiHari:
		if in.Hari == nil {
			return nil, ErrValidasi{"mode " + in.Mode + " membutuhkan jumlah hari"}
		}
		if *in.Hari <= 0 {
			return nil, ErrValidasi{"jumlah hari harus lebih dari 0"}
		}
		if *in.Hari > MaksAturHari {
			return nil, ErrValidasi{"jumlah hari maksimal 3650 (10 tahun) per penyesuaian"}
		}
	case ModeTambahBulan, ModeKurangiBulan:
		if in.Bulan == nil {
			return nil, ErrValidasi{"mode " + in.Mode + " membutuhkan jumlah bulan"}
		}
		if *in.Bulan <= 0 {
			return nil, ErrValidasi{"jumlah bulan harus lebih dari 0"}
		}
		if *in.Bulan > MaksAturBulan {
			return nil, ErrValidasi{"jumlah bulan maksimal 120 (10 tahun) per penyesuaian"}
		}
	case ModeTetapkanTanggal:
		if in.Tanggal == nil {
			return nil, ErrValidasi{"mode tetapkan_tanggal membutuhkan tanggal berakhir"}
		}
		tgl, err := time.ParseInLocation("2006-01-02", strings.TrimSpace(*in.Tanggal), time.Local)
		if err != nil {
			return nil, ErrValidasi{"format tanggal harus YYYY-MM-DD"}
		}
		// Tanggal yang dipilih berlaku sampai AKHIR harinya
		// (kaidah yang sama dengan perpanjangan tanggal khusus).
		tglTetapkan = tgl.Add(23*time.Hour + 59*time.Minute + 59*time.Second)
	default:
		return nil, ErrValidasi{"mode penyesuaian tidak dikenal: " + in.Mode +
			" (pilihan: tambah_hari | tambah_bulan | kurangi_hari | kurangi_bulan | tetapkan_tanggal)"}
	}
	now := time.Now()
	fmtT := "2006-01-02 15:04:05"
	parseT := func(s string) (time.Time, error) {
		if t, err := time.ParseInLocation(fmtT, s, time.Local); err == nil {
			return t, nil
		}
		return time.ParseInLocation("2006-01-02 15:04", s, time.Local)
	}
	var sub *models.Subscription
	var berakhirLama string
	err = s.Repo.DB.Transaction(func(tx *gorm.DB) error {
		txRepo := &repository.SaasRepo{DB: tx}
		if err := txRepo.KunciPerusahaan(id); err != nil {
			return err
		}
		ref, err := txRepo.SubscriptionTerakhir(id)
		if err != nil {
			return err
		}
		var mulaiRef, akhirRef time.Time
		if ref != nil {
			berakhirLama = ref.Berakhir
			if t, err := parseT(ref.Mulai); err == nil {
				mulaiRef = t
			}
			if t, err := parseT(ref.Berakhir); err == nil {
				akhirRef = t
			}
		}
		var mulai, berakhir time.Time
		switch {
		case tambah:
			// Titik tumpuk: berakhir berjalan bila masih berlaku
			// (periode berjalan dipertahankan — mulai tetap awal
			// periodenya), selain itu periode baru dari sekarang.
			mulai, berakhir = now, now
			if ref != nil && akhirRef.After(now) {
				mulai, berakhir = mulaiRef, akhirRef
			}
			if in.Hari != nil {
				berakhir = berakhir.AddDate(0, 0, *in.Hari)
			} else {
				berakhir = berakhir.AddDate(0, *in.Bulan, 0)
			}
		case kurangi:
			if ref == nil {
				return ErrValidasi{"perusahaan ini belum memiliki langganan yang dapat dikurangi"}
			}
			berakhir = akhirRef
			if in.Hari != nil {
				berakhir = berakhir.AddDate(0, 0, -*in.Hari)
			} else {
				berakhir = berakhir.AddDate(0, -*in.Bulan, 0)
			}
			// PENJAGA AWAL PERIODE: pengurangan tidak boleh
			// mengembalikan berakhir ke sebelum periode berjalan
			// dimulai — itu wilayah penetapan tanggal eksplisit.
			if !berakhir.After(mulaiRef) {
				return ErrValidasi{"hasil pengurangan mendahului awal periode berjalan (" +
					mulaiRef.Format("2006-01-02") + ") — gunakan mode tetapkan_tanggal bila memang disengaja"}
			}
			// PENJAGA KONFIRMASI: berakhir lampau = perusahaan
			// terkunci seketika; Master harus menegaskan.
			if berakhir.Before(now) && !in.Konfirmasi {
				return ErrValidasi{"pengurangan ini membuat langganan berakhir di masa lalu (" +
					berakhir.Format("2006-01-02") + ") dan perusahaan terkunci seketika — kirim konfirmasi:true setelah dipastikan"}
			}
			mulai = mulaiRef
		default: // tetapkan_tanggal
			berakhir = tglTetapkan
			mulai = now
			if ref != nil {
				mulai = mulaiRef
			}
		}
		sub = &models.Subscription{
			CompanyID: id, Jenis: "penyesuaian", Status: "aktif",
			Mulai: mulai.Format(fmtT), Berakhir: berakhir.Format(fmtT),
		}
		if err := txRepo.TandaiLanggananSelesai(id); err != nil {
			return err
		}
		return txRepo.InsertSubscription(sub)
	})
	if err != nil {
		return nil, err
	}
	lama := berakhirLama
	if lama == "" {
		lama = "—"
	}
	desc := fmt.Sprintf("Master mengatur jangka waktu langganan %s (%s) — berakhir %s → %s",
		comp.Nama, LabelModeAtur(in.Mode), lama, sub.Berakhir)
	if in.Catatan != nil && strings.TrimSpace(*in.Catatan) != "" {
		desc += " — catatan: " + strings.TrimSpace(*in.Catatan)
	}
	s.logKePerusahaan(actor, id, "SUBSCRIPTION_ADJUST", desc)
	lang, _, err := s.Saas.StatusLangganan(id)
	if err != nil {
		return nil, err
	}
	return &HasilPerpanjangView{
		Jenis: "penyesuaian", Mulai: sub.Mulai, Berakhir: sub.Berakhir, Langganan: lang,
	}, nil
}

// ---------- Akun lintas perusahaan ----------

// DaftarAkun menyusun satu halaman akun tenant dari semua
// perusahaan (akun Master TIDAK ikut — ia bukan akun tenant).
func (s *PlatformAdminService) DaftarAkun(q string, companyID int64, aktif *bool, halaman, perHalaman int) (*DaftarAkunView, error) {
	rows, total, err := s.Repo.ListAkunTenant(repository.AkunTenantFilter{
		Q: q, CompanyID: companyID, Aktif: aktif,
		Limit: perHalaman, Offset: (halaman - 1) * perHalaman,
	})
	if err != nil {
		return nil, err
	}
	daftar := []AkunMasterView{}
	for _, r := range rows {
		v := AkunMasterView{
			ID: r.ID, Nama: r.Nama, Email: r.Email, Peran: r.Peran,
			PeranTambahan: r.PeranTambahan, Aktif: r.Aktif, DibuatPada: r.DibuatPada,
			Perusahaan: &models.PerusahaanRingkas{ID: r.CompanyID, Nama: r.NamaPerusahaan},
		}
		daftar = append(daftar, v)
	}
	return &DaftarAkunView{
		Daftar: daftar, Total: total, Halaman: halaman, PerHalaman: perHalaman,
	}, nil
}

// SetAktifAkun menonaktifkan/mengaktifkan satu akun tenant dari
// panel Master. Penjaga: akun Master tidak dapat diubah dari sini
// (ia lapis platform, bukan akun tenant), dan akun sendiri tidak
// dapat diubah. Token akun yang dinonaktifkan langsung mati lewat
// pemeriksaan AuthChecked per request — tanpa perlu menunggu
// kedaluwarsa token.
func (s *PlatformAdminService) SetAktifAkun(actor *util.Claims, id int64, aktif bool) (*AkunMasterView, error) {
	target, err := s.Repo.FindUserByID(id)
	if err != nil {
		return nil, err
	}
	if target == nil {
		return nil, ErrTidakKetemu{"akun tidak ditemukan"}
	}
	if target.IsMaster {
		return nil, ErrValidasi{"akun Master platform tidak dapat dinonaktifkan/diaktifkan dari panel ini"}
	}
	if target.ID == actor.UserID {
		return nil, ErrValidasi{"Anda tidak dapat mengubah status akun Anda sendiri"}
	}
	if err := s.Repo.SetUserAktif(id, aktif); err != nil {
		return nil, err
	}
	target.Active = aktif
	namaPerusahaan := ""
	if target.CompanyID != nil {
		if comp, err := s.Repo.FindCompany(*target.CompanyID); err == nil && comp != nil {
			namaPerusahaan = comp.Nama
		}
		aksi := "USER_ACTIVATE_BY_MASTER"
		desc := "Master mengaktifkan kembali akun " + target.Email + " (" + target.Name + ")"
		if !aktif {
			aksi = "USER_DEACTIVATE_BY_MASTER"
			desc = "Master menonaktifkan akun " + target.Email + " (" + target.Name + ")"
		}
		s.logKePerusahaan(actor, *target.CompanyID, aksi, desc)
	}
	v := akunViewDari(target, namaPerusahaan)
	return &v, nil
}

// ---------- Paket langganan ----------

// PaketInput adalah body pembuatan paket oleh Master.
type PaketInput struct {
	Nama        string `json:"nama"`
	DurasiBulan int    `json:"durasi_bulan"`
	Harga       int64  `json:"harga"`
	Keterangan  string `json:"keterangan"`
	Urutan      int    `json:"urutan"`
	Aktif       *bool  `json:"aktif"`
}

// BuatPaket membuat paket langganan baru.
func (s *PlatformAdminService) BuatPaket(in PaketInput) (*models.Plan, error) {
	if strings.TrimSpace(in.Nama) == "" {
		return nil, ErrValidasi{"nama paket wajib diisi"}
	}
	if in.DurasiBulan <= 0 {
		return nil, ErrValidasi{"durasi paket harus lebih dari 0 bulan"}
	}
	if in.Harga < 0 {
		return nil, ErrValidasi{"harga paket tidak boleh negatif"}
	}
	// Batas kolom & kewajaran (ronde review lanjutan): nama muat di
	// VARCHAR(128) dan durasi maksimal 120 bulan (sama dengan batas
	// perpanjangan manual) — pelanggaran adalah 422, BUKAN 500 dari
	// galat DB "data too long" atau langganan ribuan tahun.
	if len([]rune(strings.TrimSpace(in.Nama))) > 128 {
		return nil, ErrValidasi{"nama paket maksimal 128 karakter"}
	}
	if in.DurasiBulan > 120 {
		return nil, ErrValidasi{"durasi paket maksimal 120 bulan"}
	}
	p := &models.Plan{
		Nama: strings.TrimSpace(in.Nama), DurasiBulan: in.DurasiBulan,
		Harga: in.Harga, Keterangan: strings.TrimSpace(in.Keterangan),
		Urutan: in.Urutan, Aktif: true,
	}
	if in.Aktif != nil {
		p.Aktif = *in.Aktif
	}
	if err := s.Repo.InsertPlan(p); err != nil {
		return nil, err
	}
	slog.Info("master membuat paket langganan", "paket", p.Nama, "durasi_bulan", p.DurasiBulan, "harga", p.Harga)
	return p, nil
}

// PaketUbahInput adalah body perubahan paket (parsial — field nil
// tidak diubah), termasuk sakelar aktif.
type PaketUbahInput struct {
	Nama        *string `json:"nama"`
	DurasiBulan *int    `json:"durasi_bulan"`
	Harga       *int64  `json:"harga"`
	Keterangan  *string `json:"keterangan"`
	Urutan      *int    `json:"urutan"`
	Aktif       *bool   `json:"aktif"`
}

// UbahPaket mengubah paket yang sudah ada.
func (s *PlatformAdminService) UbahPaket(id int64, in PaketUbahInput) (*models.Plan, error) {
	p, err := s.Repo.FindPlan(id)
	if err != nil {
		return nil, err
	}
	if p == nil {
		return nil, ErrTidakKetemu{"paket tidak ditemukan"}
	}
	kolom := map[string]any{}
	if in.Nama != nil {
		if strings.TrimSpace(*in.Nama) == "" {
			return nil, ErrValidasi{"nama paket wajib diisi"}
		}
		if len([]rune(strings.TrimSpace(*in.Nama))) > 128 {
			return nil, ErrValidasi{"nama paket maksimal 128 karakter"}
		}
		kolom["nama"] = strings.TrimSpace(*in.Nama)
	}
	if in.DurasiBulan != nil {
		if *in.DurasiBulan <= 0 {
			return nil, ErrValidasi{"durasi paket harus lebih dari 0 bulan"}
		}
		if *in.DurasiBulan > 120 {
			return nil, ErrValidasi{"durasi paket maksimal 120 bulan"}
		}
		kolom["durasi_bulan"] = *in.DurasiBulan
	}
	if in.Harga != nil {
		if *in.Harga < 0 {
			return nil, ErrValidasi{"harga paket tidak boleh negatif"}
		}
		kolom["harga"] = *in.Harga
	}
	if in.Keterangan != nil {
		kolom["keterangan"] = strings.TrimSpace(*in.Keterangan)
	}
	if in.Urutan != nil {
		kolom["urutan"] = *in.Urutan
	}
	if in.Aktif != nil {
		kolom["aktif"] = *in.Aktif
	}
	if len(kolom) > 0 {
		if err := s.Repo.UpdatePlan(id, kolom); err != nil {
			return nil, err
		}
	}
	slog.Info("master mengubah paket langganan", "paket_id", id, "kolom", fmt.Sprint(kolom))
	return s.Repo.FindPlan(id)
}

// HapusPaket menghapus paket yang BELUM pernah dipakai. Paket yang
// sudah dirujuk payments/subscriptions tidak boleh hilang (riwayat
// keuangan & langganan akan yatim) — Master diarahkan menonaktifkan.
func (s *PlatformAdminService) HapusPaket(id int64) error {
	p, err := s.Repo.FindPlan(id)
	if err != nil {
		return err
	}
	if p == nil {
		return ErrTidakKetemu{"paket tidak ditemukan"}
	}
	refs, err := s.Repo.CountPlanReferences(id)
	if err != nil {
		return err
	}
	if refs > 0 {
		return ErrValidasi{"paket sudah memiliki riwayat — nonaktifkan saja"}
	}
	if err := s.Repo.DeletePlan(id); err != nil {
		return err
	}
	slog.Info("master menghapus paket langganan", "paket_id", id, "paket", p.Nama)
	return nil
}

// ---------- Pembayaran ----------

// DaftarPembayaran menyusun ringkasan pendapatan + satu halaman
// pembayaran lintas perusahaan, tersaring status bila diberikan.
func (s *PlatformAdminService) DaftarPembayaran(status string, halaman, perHalaman int) (*DaftarPembayaranView, error) {
	switch status {
	case "", "menunggu", "lunas", "gagal", "kedaluwarsa":
	default:
		return nil, ErrValidasi{"status pembayaran tidak dikenal: " + status}
	}
	totalLunas, lunasBulanIni, perStatus, err := s.Repo.StatistikPembayaran()
	if err != nil {
		return nil, err
	}
	rows, total, err := s.Repo.ListPaymentsSemua(status, perHalaman, (halaman-1)*perHalaman)
	if err != nil {
		return nil, err
	}
	namaPerusahaan := s.petaNamaPerusahaan()
	namaPaket := s.petaNamaPaket()
	daftar := []PembayaranMasterView{}
	for _, p := range rows {
		daftar = append(daftar, PembayaranMasterViewDari(p, namaPerusahaan[p.CompanyID], namaPaket))
	}
	return &DaftarPembayaranView{
		Ringkasan: PembayaranRingkasanView{
			TotalLunas: totalLunas, LunasBulanIni: lunasBulanIni, PerStatus: perStatus,
		},
		Daftar: daftar, Total: total, Halaman: halaman, PerHalaman: perHalaman,
	}, nil
}
