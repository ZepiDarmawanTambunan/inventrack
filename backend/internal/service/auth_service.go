// Package service berisi aturan bisnis InvenTrack. Handler hanya menerjemahkan
// HTTP ↔ service; semua keputusan (validasi, gerbang bukti, kode otomatis,
// pemisahan cakupan) hidup di lapisan ini agar bisa diuji tanpa HTTP.
package service

import (
	"errors"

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
	token, err := util.SignJWT(s.JWTSecret, util.Claims{
		UserID: u.ID, Name: u.Name, Email: u.Email, Role: u.Role, ExtraRole: u.ExtraRole, UnitID: u.UnitID,
	}, s.JWTTTL)
	if err != nil {
		return nil, err
	}
	_ = s.Logs.Insert(models.ActivityLog{
		UserID: &u.ID, UserName: u.Name, Action: "LOGIN", Entity: "auth",
		Description: "Login ke InvenTrack sebagai " + u.Role,
	})
	u.PasswordHash = ""
	return &LoginResult{Token: token, User: u}, nil
}

// Me mengembalikan profil mutakhir pengguna dari database.
func (s *AuthService) Me(userID int64) (*models.User, error) {
	u, err := s.Users.FindByID(userID)
	if err != nil {
		return nil, err
	}
	if u != nil {
		u.PasswordHash = ""
	}
	return u, nil
}
