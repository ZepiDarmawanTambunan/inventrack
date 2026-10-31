package service

// SaasService (SaaS Fase 1): pendaftaran perusahaan + trial,
// status langganan efektif, daftar paket publik-terautentikasi,
// dan ringkasan monitoring untuk akun Master.
//
// Status langganan TIDAK disimpan sebagai satu kolom "kebenaran":
// ia dihitung dari baris langganan terakhir perusahaan + status
// perusahaan (suspend), supaya perpanjangan (Fase 2) cukup menambah
// baris baru dan semua pembaca langsung melihat keadaan terbaru.

import (
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"math"
	"sort"
	"strings"
	"time"

	"golang.org/x/crypto/bcrypt"
	"gorm.io/gorm"

	"inventrack/backend/internal/models"
	"inventrack/backend/internal/repository"
	"inventrack/backend/internal/util"
)

// ErrKonflik: masukan bertabrakan dengan keadaan yang sudah ada
// (mis. email terdaftar) — dipetakan handler ke HTTP 409.
type ErrKonflik struct{ Msg string }

func (e *ErrKonflik) Error() string { return e.Msg }

// duplikatEmail melaporkan apakah err adalah pelanggaran indeks
// unik users.email (MySQL 1062 pada kunci itu). Muncul saat dua
// permintaan bersamaan sama-sama lolos pra-cek "email sudah
// terdaftar": satu insert menang, yang lain menabrak indeks —
// dan harus diterjemahkan menjadi konflik yang ramah (409/422
// sesuai jalur), BUKAN 500 berisi error SQL mentah (temuan ronde
// review 2026-10-30: register paralel 6× → lima 500).
func duplikatEmail(err error) bool {
	return err != nil && strings.Contains(err.Error(), "1062") &&
		strings.Contains(err.Error(), "users.email")
}

// SaasService menampung repo platform SaaS.
type SaasService struct {
	Repo  *repository.SaasRepo
	Users *repository.UserRepo
	Logs  *repository.LogRepo
	// Tiket (SaaS Fase 4, opsional): sumber hitungan tiket terbuka
	// untuk ringkasan Master. Boleh kosong (hitungan 0).
	Tiket *repository.TicketRepo
	// Branding (2026-10-31, opsional): resolusi branding efektif
	// untuk disematkan ke profil /auth/me & login. Boleh kosong.
	Branding  *BrandingService
	JWTSecret string
	JWTTTL    int
}

// LanggananDari menghitung status efektif dari satu baris langganan
// (nil = perusahaan belum punya langganan sama sekali) + status
// perusahaan. Suspend MENANG atas segalanya (penangguhan oleh Master
// berlaku seketika); sesudah itu masa berakhir menentukan
// kedaluwarsa; sisanya trial bila jenisnya trial, aktif bila bukan.
func LanggananDari(sub *models.Subscription, statusPerusahaan string, sekarang time.Time) *models.LanggananRingkas {
	l := &models.LanggananRingkas{}
	if statusPerusahaan == "suspend" {
		l.StatusEfektif = "suspend"
	}
	if sub == nil {
		if l.StatusEfektif == "" {
			l.StatusEfektif = "kedaluwarsa"
		}
		return l
	}
	l.Jenis = sub.Jenis
	l.Berakhir = sub.Berakhir
	berakhir, err := time.ParseInLocation("2006-01-02 15:04:05", sub.Berakhir, time.Local)
	if err != nil {
		berakhir, _ = time.ParseInLocation("2006-01-02 15:04", sub.Berakhir, time.Local)
	}
	// Sisa hari dibulatkan KE ATAS: langganan yang berakhir 30 hari
	// dari pendaftaran memang bersisa 30 hari (bukan 29 karena
	// selisih detik perhitungan), dan sisa setengah hari tetap
	// terhitung 1 hari — lencana frontend membaca angka ini.
	sisa := int(math.Ceil(berakhir.Sub(sekarang).Hours() / 24))
	if sisa < 0 {
		sisa = 0
	}
	l.SisaHari = sisa
	if l.StatusEfektif == "suspend" {
		return l
	}
	if berakhir.Before(sekarang) {
		l.StatusEfektif = "kedaluwarsa"
	} else if sub.Jenis == "trial" {
		l.StatusEfektif = "trial"
	} else {
		l.StatusEfektif = "aktif"
	}
	return l
}

// StatusLangganan mengembalikan ringkasan langganan efektif satu
// perusahaan (nil bila perusahaan tidak ditemukan).
func (s *SaasService) StatusLangganan(companyID int64) (*models.LanggananRingkas, *models.Company, error) {
	comp, err := s.Repo.FindCompany(companyID)
	if err != nil || comp == nil {
		return nil, comp, err
	}
	sub, err := s.Repo.SubscriptionTerakhir(companyID)
	if err != nil {
		return nil, comp, err
	}
	return LanggananDari(sub, comp.Status, time.Now()), comp, nil
}

// PerkayaUser menempelkan jenis akun + perusahaan + langganan ke
// profil pengguna untuk /auth/me & login. Untuk Master: hanya
// jenis_akun "master" (tanpa perusahaan/langganan). Branding
// ditempelkan untuk KEDUA jenis akun: tenant memakai branding
// perusahaannya (berlaku untuk semua akun perusahaan itu, bukan
// hanya Owner), Master memakai branding global platform.
func (s *SaasService) PerkayaUser(u *models.User) {
	if u == nil {
		return
	}
	if u.IsMaster {
		u.JenisAkun = "master"
		if s.Branding != nil {
			if b, err := s.Branding.EfektifGlobal(); err == nil {
				u.Branding = &b
			}
		}
		return
	}
	u.JenisAkun = "tenant"
	if u.CompanyID == nil {
		return
	}
	if s.Branding != nil {
		if b, err := s.Branding.Efektif(*u.CompanyID); err == nil {
			u.Branding = &b
		}
	}
	lang, comp, err := s.StatusLangganan(*u.CompanyID)
	if err != nil || comp == nil {
		return
	}
	u.Perusahaan = &models.PerusahaanRingkas{ID: comp.ID, Nama: comp.Nama}
	u.Langganan = lang
}

// RegisterInput adalah data pendaftaran perusahaan baru.
type RegisterInput struct {
	NamaPerusahaan string `json:"nama_perusahaan"`
	Nama           string `json:"nama"`
	Email          string `json:"email"`
	Password       string `json:"kata_sandi"`
}

// RegisterResult adalah hasil pendaftaran (auto-login).
type RegisterResult struct {
	Token string       `json:"token"`
	User  *models.User `json:"user"`
}

// Register membuat perusahaan baru + bawaan tenant-nya + akun Owner
// pertamanya + langganan TRIAL 30 hari, dalam SATU transaksi:
// kegagalan di tengah tidak menyisakan perusahaan yatim tanpa
// pemilik. Email unik GLOBAL (satu alamat = satu akun di seluruh
// platform).
func (s *SaasService) Register(in RegisterInput) (*RegisterResult, error) {
	namaPerusahaan := strings.TrimSpace(in.NamaPerusahaan)
	nama := strings.TrimSpace(in.Nama)
	email := strings.ToLower(strings.TrimSpace(in.Email))
	if namaPerusahaan == "" {
		return nil, ErrValidasi{"nama perusahaan wajib diisi"}
	}
	if nama == "" {
		return nil, ErrValidasi{"nama Anda wajib diisi"}
	}
	if !emailSah(email) {
		return nil, ErrValidasi{"format email tidak sah: " + email}
	}
	if len(in.Password) < 8 {
		return nil, ErrValidasi{"kata sandi minimal 8 karakter"}
	}
	if strings.TrimSpace(in.Password) == "" {
		return nil, ErrValidasi{"kata sandi tidak boleh hanya berisi spasi"}
	}
	if existing, err := s.Users.FindByEmail(email); err != nil {
		return nil, err
	} else if existing != nil {
		return nil, &ErrKonflik{Msg: "email sudah terdaftar: " + email + " — gunakan email lain atau masuk dengan akun yang ada"}
	}
	hash, err := bcrypt.GenerateFromPassword([]byte(in.Password), bcrypt.DefaultCost)
	if err != nil {
		return nil, err
	}

	db := s.Repo.DB
	var companyID, userID int64
	err = db.Transaction(func(tx *gorm.DB) error {
		saasTx := &repository.SaasRepo{DB: tx}
		cid, err := saasTx.CreateCompany(namaPerusahaan)
		if err != nil {
			return err
		}
		companyID = cid
		if err := repository.SeedTenantDefaults(tx, cid, namaPerusahaan); err != nil {
			return err
		}
		usersTx := &repository.UserRepo{DB: tx}
		uid, err := usersTx.InsertUser(&models.User{
			CompanyID: &cid, Name: nama, Email: email,
			PasswordHash: string(hash), Role: models.RoleOwner, Active: true,
		})
		if err != nil {
			return err
		}
		userID = uid
		now := time.Now()
		return saasTx.InsertSubscription(&models.Subscription{
			CompanyID: cid, Jenis: "trial", Status: "aktif",
			Mulai:    now.Format("2006-01-02 15:04:05"),
			Berakhir: now.AddDate(0, 0, 30).Format("2006-01-02 15:04:05"),
		})
	})
	if err != nil {
		if duplikatEmail(err) {
			// Pra-cek di atas terlewati balapan: permintaan lain
			// mendaftarkan email yang sama lebih dulu.
			return nil, &ErrKonflik{Msg: "email sudah terdaftar: " + email + " — gunakan email lain atau masuk dengan akun yang ada"}
		}
		return nil, err
	}

	u, err := s.Users.FindByID(userID)
	if err != nil || u == nil {
		return nil, err
	}
	token, err := util.SignJWT(s.JWTSecret, util.Claims{
		UserID: u.ID, Name: u.Name, Email: u.Email, Role: u.Role,
		CompanyID: companyID,
	}, s.JWTTTL)
	if err != nil {
		return nil, err
	}
	_ = s.Logs.Insert(models.ActivityLog{
		CompanyID: u.CompanyIDValue(), UserID: &u.ID, UserName: u.Name,
		Action: "REGISTER", Entity: "companies",
		EntityID:    fmt.Sprint(u.CompanyIDValue()),
		Description: "Mendaftarkan perusahaan " + namaPerusahaan + " (trial 30 hari) dan menjadi Owner pertamanya",
	})
	u.PasswordHash = ""
	s.PerkayaUser(u)
	return &RegisterResult{Token: token, User: u}, nil
}

// DaftarkanDariGoogle (SaaS Fase 4) adalah PROVISIONING OTOMATIS
// untuk pengguna Google yang emailnya belum dikenal: dalam SATU
// transaksi dibuat perusahaan baru (nama bawaan dari profil
// Google — dapat diganti Owner kemudian), peran & unit bawaan
// tenant, akun Owner dengan google_sub tertaut, dan langganan
// trial 30 hari — persis hasil akhir Register, hanya saja tanpa
// kata sandi yang dipilih pengguna: kata sandinya ACAK dan tidak
// pernah dipakai (masuk selalu lewat Google; pengguna dapat
// menggantinya dari halaman Profil bila ingin punya kata sandi).
// Token diterbitkan pemanggil (GoogleService) agar pembangun
// klaimnya satu.
func (s *SaasService) DaftarkanDariGoogle(email, namaPerusahaan, namaPemilik, googleSub string) (*models.User, error) {
	email = strings.ToLower(strings.TrimSpace(email))
	namaPerusahaan = strings.TrimSpace(namaPerusahaan)
	if namaPerusahaan == "" {
		namaPerusahaan = "Perusahaan Baru"
	}
	namaPemilik = strings.TrimSpace(namaPemilik)
	if namaPemilik == "" {
		namaPemilik = email
	}
	acak := make([]byte, 24)
	if _, err := rand.Read(acak); err != nil {
		return nil, err
	}
	hash, err := bcrypt.GenerateFromPassword([]byte(hex.EncodeToString(acak)), bcrypt.DefaultCost)
	if err != nil {
		return nil, err
	}
	db := s.Repo.DB
	var userID int64
	err = db.Transaction(func(tx *gorm.DB) error {
		saasTx := &repository.SaasRepo{DB: tx}
		cid, err := saasTx.CreateCompany(namaPerusahaan)
		if err != nil {
			return err
		}
		if err := repository.SeedTenantDefaults(tx, cid, namaPerusahaan); err != nil {
			return err
		}
		usersTx := &repository.UserRepo{DB: tx}
		uid, err := usersTx.InsertUser(&models.User{
			CompanyID: &cid, Name: namaPemilik, Email: email,
			PasswordHash: string(hash), Role: models.RoleOwner, Active: true,
		})
		if err != nil {
			return err
		}
		userID = uid
		if err := tx.Table("users").Where("id = ?", uid).
			Update("google_sub", googleSub).Error; err != nil {
			return err
		}
		now := time.Now()
		return saasTx.InsertSubscription(&models.Subscription{
			CompanyID: cid, Jenis: "trial", Status: "aktif",
			Mulai:    now.Format("2006-01-02 15:04:05"),
			Berakhir: now.AddDate(0, 0, 30).Format("2006-01-02 15:04:05"),
		})
	})
	if err != nil {
		if duplikatEmail(err) {
			// Balapan provisioning: dua login Google pertama yang
			// bersamaan untuk email yang sama — yang kalah cukup
			// mengambil akun yang dibuat pemenang (insert pemenang
			// sudah ter-commit saat kunci unik menolak yang kalah).
			if u, ferr := s.Users.FindByEmail(email); ferr == nil && u != nil {
				return u, nil
			}
		}
		return nil, err
	}
	u, err := s.Users.FindByID(userID)
	if err != nil || u == nil {
		return nil, err
	}
	_ = s.Logs.Insert(models.ActivityLog{
		CompanyID: u.CompanyIDValue(), UserID: &u.ID, UserName: u.Name,
		Action: "REGISTER_GOOGLE", Entity: "companies",
		EntityID:    fmt.Sprint(u.CompanyIDValue()),
		Description: "Mendaftarkan perusahaan " + namaPerusahaan + " lewat Google (trial 30 hari) dan menjadi Owner pertamanya",
	})
	u.PasswordHash = ""
	s.PerkayaUser(u)
	return u, nil
}

// PaketAktif mengembalikan paket yang sedang dijual (untuk halaman
// Langganan & checkout Fase 2).
func (s *SaasService) PaketAktif() ([]models.Plan, error) {
	return s.Repo.ListPlansAktif()
}

// PendapatanRingkas adalah agregat pembayaran lunas platform.
type PendapatanRingkas struct {
	TotalLunas int64 `json:"total_lunas"`
	BulanIni   int64 `json:"bulan_ini"`
}

// BerakhirDekatView adalah satu perusahaan yang langganannya akan
// berakhir dalam ≤ 7 hari (untuk daftar peringatan dashboard Master).
type BerakhirDekatView struct {
	ID       int64  `json:"id"`
	Nama     string `json:"nama"`
	Berakhir string `json:"berakhir"`
	SisaHari int    `json:"sisa_hari"`
}

// PerusahaanTerbaruView adalah satu perusahaan yang baru mendaftar.
type PerusahaanTerbaruView struct {
	ID            int64  `json:"id"`
	Nama          string `json:"nama"`
	StatusEfektif string `json:"status_efektif"`
	DibuatPada    string `json:"dibuat_pada"`
}

// RingkasanMaster adalah monitoring platform untuk dashboard
// /platform: perusahaan per status langganan, total akun, pendapatan,
// dan daftar-daftar terbaru (Fase 3 memperluas bentuk Fase 1).
type RingkasanMaster struct {
	TotalPerusahaan int `json:"total_perusahaan"`
	Trial           int `json:"trial"`
	Aktif           int `json:"aktif"`
	Kedaluwarsa     int `json:"kedaluwarsa"`
	Suspend         int `json:"suspend"`
	TotalAkun       int `json:"total_akun"`
	// TiketTerbuka (SaaS Fase 4): tiket pengaduan yang masih
	// menunggu tindak lanjut Master (baru + diproses + menunggu).
	TiketTerbuka       int                     `json:"tiket_terbuka"`
	Pendapatan         PendapatanRingkas       `json:"pendapatan"`
	Berakhir7Hari      []BerakhirDekatView     `json:"berakhir_7_hari"`
	PendaftaranTerbaru []PerusahaanTerbaruView `json:"pendaftaran_terbaru"`
	PembayaranTerbaru  []PembayaranMasterView  `json:"pembayaran_terbaru"`
}

// Ringkasan menyusun ringkasan monitoring dari data perusahaan +
// langganan terakhir masing-masing + agregat pembayaran.
func (s *SaasService) Ringkasan() (*RingkasanMaster, error) {
	comps, err := s.Repo.ListCompanies()
	if err != nil {
		return nil, err
	}
	r := &RingkasanMaster{
		TotalPerusahaan:    len(comps),
		Berakhir7Hari:      []BerakhirDekatView{},
		PendaftaranTerbaru: []PerusahaanTerbaruView{},
		PembayaranTerbaru:  []PembayaranMasterView{},
	}
	now := time.Now()
	statusPerusahaan := map[int64]string{}
	for _, c := range comps {
		sub, err := s.Repo.SubscriptionTerakhir(c.ID)
		if err != nil {
			return nil, err
		}
		lang := LanggananDari(sub, c.Status, now)
		statusPerusahaan[c.ID] = lang.StatusEfektif
		switch lang.StatusEfektif {
		case "trial":
			r.Trial++
		case "aktif":
			r.Aktif++
		case "suspend":
			r.Suspend++
		default:
			r.Kedaluwarsa++
		}
		// Berakhir dekat: hanya yang masih berjalan (trial/aktif)
		// dengan sisa ≤ 7 hari — yang sudah kedaluwarsa/suspend
		// bukan "akan berakhir" lagi.
		if (lang.StatusEfektif == "trial" || lang.StatusEfektif == "aktif") &&
			lang.SisaHari <= 7 && lang.Berakhir != "" {
			r.Berakhir7Hari = append(r.Berakhir7Hari, BerakhirDekatView{
				ID: c.ID, Nama: c.Nama, Berakhir: lang.Berakhir, SisaHari: lang.SisaHari,
			})
		}
	}
	sort.Slice(r.Berakhir7Hari, func(i, j int) bool {
		return r.Berakhir7Hari[i].Berakhir < r.Berakhir7Hari[j].Berakhir
	})
	if len(r.Berakhir7Hari) > 10 {
		r.Berakhir7Hari = r.Berakhir7Hari[:10]
	}
	// Pendaftaran terbaru: 5 perusahaan terakhir yang mendaftar
	// (ListCompanies berurutan id menaik — ambil dari ujung).
	for i := len(comps) - 1; i >= 0 && len(r.PendaftaranTerbaru) < 5; i-- {
		c := comps[i]
		r.PendaftaranTerbaru = append(r.PendaftaranTerbaru, PerusahaanTerbaruView{
			ID: c.ID, Nama: c.Nama,
			StatusEfektif: statusPerusahaan[c.ID], DibuatPada: c.DibuatPada,
		})
	}
	total, err := s.Repo.CountAllTenantUsers()
	if err != nil {
		return nil, err
	}
	r.TotalAkun = total
	// Tiket terbuka (Fase 4): best-effort dari repo tiket bila
	// terpasang — kegagalannya tidak menggagalkan ringkasan.
	if s.Tiket != nil {
		if n, err := s.Tiket.HitunganTerbuka(); err == nil {
			r.TiketTerbuka = n
		}
	}
	totalLunas, lunasBulanIni, _, err := s.Repo.StatistikPembayaran()
	if err != nil {
		return nil, err
	}
	r.Pendapatan = PendapatanRingkas{TotalLunas: totalLunas, BulanIni: lunasBulanIni}
	terbaru, err := s.Repo.ListPaymentsTerbaru(5)
	if err != nil {
		return nil, err
	}
	if len(terbaru) > 0 {
		namaPerusahaan := map[int64]string{}
		for _, c := range comps {
			namaPerusahaan[c.ID] = c.Nama
		}
		namaPaket := map[int64]string{}
		if plans, err := s.Repo.ListPlans(); err == nil {
			for _, p := range plans {
				namaPaket[p.ID] = p.Nama
			}
		}
		for _, p := range terbaru {
			r.PembayaranTerbaru = append(r.PembayaranTerbaru,
				PembayaranMasterViewDari(p, namaPerusahaan[p.CompanyID], namaPaket))
		}
	}
	return r, nil
}
