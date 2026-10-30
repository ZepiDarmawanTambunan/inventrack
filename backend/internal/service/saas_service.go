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
	"fmt"
	"math"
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

// SaasService menampung repo platform SaaS.
type SaasService struct {
	Repo      *repository.SaasRepo
	Users     *repository.UserRepo
	Logs      *repository.LogRepo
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
// jenis_akun "master" (tanpa perusahaan/langganan).
func (s *SaasService) PerkayaUser(u *models.User) {
	if u == nil {
		return
	}
	if u.IsMaster {
		u.JenisAkun = "master"
		return
	}
	u.JenisAkun = "tenant"
	if u.CompanyID == nil {
		return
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
	email := strings.TrimSpace(in.Email)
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

// PaketAktif mengembalikan paket yang sedang dijual (untuk halaman
// Langganan & checkout Fase 2).
func (s *SaasService) PaketAktif() ([]models.Plan, error) {
	return s.Repo.ListPlansAktif()
}

// RingkasanMaster adalah hitungan monitoring platform untuk
// halaman /master: perusahaan per status langganan + total akun
// pengguna di seluruh perusahaan.
type RingkasanMaster struct {
	TotalPerusahaan int `json:"total_perusahaan"`
	Trial           int `json:"trial"`
	Aktif           int `json:"aktif"`
	Kedaluwarsa     int `json:"kedaluwarsa"`
	Suspend         int `json:"suspend"`
	TotalAkun       int `json:"total_akun"`
}

// Ringkasan menyusun ringkasan monitoring dari data perusahaan +
// langganan terakhir masing-masing.
func (s *SaasService) Ringkasan() (*RingkasanMaster, error) {
	comps, err := s.Repo.ListCompanies()
	if err != nil {
		return nil, err
	}
	r := &RingkasanMaster{TotalPerusahaan: len(comps)}
	now := time.Now()
	for _, c := range comps {
		sub, err := s.Repo.SubscriptionTerakhir(c.ID)
		if err != nil {
			return nil, err
		}
		switch LanggananDari(sub, c.Status, now).StatusEfektif {
		case "trial":
			r.Trial++
		case "aktif":
			r.Aktif++
		case "suspend":
			r.Suspend++
		default:
			r.Kedaluwarsa++
		}
	}
	total, err := s.Repo.CountAllTenantUsers()
	if err != nil {
		return nil, err
	}
	r.TotalAkun = total
	return r, nil
}
