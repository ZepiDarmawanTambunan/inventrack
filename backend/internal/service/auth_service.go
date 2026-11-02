// Package service berisi aturan bisnis InvenTrack. Handler hanya menerjemahkan
// HTTP ↔ service; semua keputusan (validasi, gerbang bukti, kode otomatis,
// pemisahan cakupan) hidup di lapisan ini agar bisa diuji tanpa HTTP.
package service

import (
	"errors"
	"log/slog"
	"strings"

	"golang.org/x/crypto/bcrypt"

	"inventrack/backend/internal/models"
	"inventrack/backend/internal/repository"
	"inventrack/backend/internal/util"
)

// ErrKredensial adalah error login gagal (email tak dikenal / sandi salah / nonaktif).
var ErrKredensial = errors.New("email atau kata sandi salah")

// AuthService melayani login & profil pengguna.
type AuthService struct {
	Users     *repository.UserRepo
	Logs      *repository.LogRepo
	JWTSecret string
	JWTTTL    int
	// Saas (SaaS Fase 1, opsional): memperkaya profil login & /me
	// dengan jenis akun, perusahaan, dan status langganan.
	Saas *SaasService
}

// LoginResult adalah hasil login: token + profil pengguna.
type LoginResult struct {
	Token string       `json:"token"`
	User  *models.User `json:"user"`
}

// hashPenyeimbang adalah hash bcrypt sekali-pakai untuk menyamakan
// WAKTU respons login: tanpa ini, email tak terdaftar dijawab jauh
// lebih cepat daripada sandi salah (bcrypt dilewati), sehingga
// penyerang dapat menebak email mana yang terdaftar dari waktu
// respons walau pesan errornya identik (temuan ronde review).
var hashPenyeimbang, _ = bcrypt.GenerateFromPassword([]byte("penyeimbang-waktu-login"), bcrypt.DefaultCost)

// KlaimUntuk menyusun klaim JWT dari baris pengguna — SATU sumber
// untuk login & register: memuat konteks tenant (company_id,
// is_master) yang dipakai middleware membatasi data.
func KlaimUntuk(u *models.User) util.Claims {
	return util.Claims{
		UserID: u.ID, Name: u.Name, Email: u.Email, Role: u.Role,
		ExtraRole: u.ExtraRole, UnitID: u.UnitID,
		CompanyID: u.CompanyIDValue(), IsMaster: u.IsMaster,
	}
}

// Login memverifikasi email + kata sandi (bcrypt) dan menerbitkan JWT.
func (s *AuthService) Login(email, password string) (*LoginResult, error) {
	u, err := s.Users.FindByEmail(email)
	if err != nil {
		return nil, err
	}
	if u == nil || !u.Active {
		_ = bcrypt.CompareHashAndPassword(hashPenyeimbang, []byte(password))
		return nil, ErrKredensial
	}
	if bcrypt.CompareHashAndPassword([]byte(u.PasswordHash), []byte(password)) != nil {
		return nil, ErrKredensial
	}
	token, err := util.SignJWT(s.JWTSecret, KlaimUntuk(u), s.JWTTTL)
	if err != nil {
		return nil, err
	}
	_ = s.Logs.Insert(models.ActivityLog{
		CompanyID: u.CompanyIDValue(),
		UserID:    &u.ID, UserName: u.Name, Action: "LOGIN", Entity: "auth",
		Description: "Login ke InvenTrack sebagai " + u.Role,
	})
	u.PasswordHash = ""
	if s.Saas != nil {
		s.Saas.PerkayaUser(u)
	}
	return &LoginResult{Token: token, User: u}, nil
}

// GantiSandiSendiri mengubah kata sandi pengguna yang sedang masuk
// (PUT /auth/sandi — ganti sandi MANDIRI pengguna tenant, meniru pola
// ganti sandi Master di PlatformAdminService):
//   - sandi saat ini diverifikasi bcrypt → keliru: ErrSandiSalah
//     (401) berpesan "Kata sandi saat ini salah." — sesi pemanggil
//     tetap sah, jadi frontend memakai fetch khusus agar 401 ini
//     tidak memicu penangan sesi-berakhir.
//   - sandi baru minimal 8 karakter, tidak hanya spasi, dan tidak
//     boleh sama dengan sandi saat ini → ErrValidasi (422).
//   - sukses: hash baru disimpan; token pemanggil TIDAK diakhiri
//     (AuthChecked memuat akun per request, bukan sandinya).
//   - perubahan dicatat di log aktivitas perusahaan pengguna TANPA
//     nilai sandi apa pun.
func (s *AuthService) GantiSandiSendiri(userID int64, sandiSaatIni, sandiBaru string) error {
	u, err := s.Users.FindByID(userID)
	if err != nil {
		return err
	}
	if u == nil {
		return ErrTidakKetemu{"pengguna tidak ditemukan"}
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
	if s.Logs != nil {
		_ = s.Logs.Insert(models.ActivityLog{
			CompanyID: u.CompanyIDValue(),
			UserID:    &u.ID, UserName: u.Name, Action: "PASSWORD_CHANGE", Entity: "users",
			EntityID: u.Email, Description: "Mengubah kata sandi akunnya sendiri",
		})
	}
	slog.Info("kata sandi pengguna diubah sendiri dari halaman profil",
		"user_id", u.ID, "email", u.Email)
	return nil
}

// UbahNamaSendiri mengubah NAMA TAMPIL pengguna yang sedang masuk
// (PUT /auth/profil). Hanya nama: email, peran, dan unit tetap
// wewenang admin (Owner lewat UbahPengguna) — pengguna tidak dapat
// mengubah identitas aksesnya sendiri.
func (s *AuthService) UbahNamaSendiri(userID int64, nama string) (*models.User, error) {
	nama = strings.TrimSpace(nama)
	if nama == "" {
		return nil, ErrValidasi{Msg: "Nama tidak boleh kosong."}
	}
	if len([]rune(nama)) > 120 {
		return nil, ErrValidasi{Msg: "Nama terlalu panjang (maks 120 karakter)."}
	}
	u, err := s.Users.FindByID(userID)
	if err != nil {
		return nil, err
	}
	if u == nil {
		return nil, ErrTidakKetemu{"pengguna tidak ditemukan"}
	}
	u.Name = nama
	if err := s.Users.UpdateUser(u); err != nil {
		return nil, err
	}
	if s.Logs != nil {
		_ = s.Logs.Insert(models.ActivityLog{
			CompanyID: u.CompanyIDValue(),
			UserID:    &u.ID, UserName: u.Name, Action: "PROFILE_UPDATE", Entity: "users",
			EntityID: u.Email, Description: "Mengubah nama tampilnya sendiri menjadi " + nama,
		})
	}
	return s.Me(userID)
}

// Me mengembalikan profil mutakhir pengguna dari database
// (diperkaya konteks SaaS bila Saas terpasang).
func (s *AuthService) Me(userID int64) (*models.User, error) {
	u, err := s.Users.FindByID(userID)
	if err != nil {
		return nil, err
	}
	if u != nil {
		u.PasswordHash = ""
		if s.Saas != nil {
			s.Saas.PerkayaUser(u)
		}
	}
	return u, nil
}
