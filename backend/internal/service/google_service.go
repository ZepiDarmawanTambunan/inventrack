package service

// GoogleService (SaaS Fase 4): Login dengan Google (OAuth 2.0 /
// OpenID Connect) untuk MASUK dan MENDAFTAR sekaligus.
//
// Alur: browser → GET /auth/google/start (API mengalihkan ke
// Google dengan state bertanda tangan HMAC, kedaluwarsa 10 menit)
// → pengguna memilih akun di Google → GET /auth/google/callback
// → kode ditukar menjadi profil (email WAJIB terverifikasi) →
// pengguna dicocokkan dari EMAIL (unik global):
//   - dikenal & aktif  → sesi JWT diterbitkan; google_sub ditautkan
//     bila belum terisi.
//   - dikenal & nonaktif → ditolak (akun_nonaktif).
//   - belum dikenal → PROVISIONING OTOMATIS: perusahaan baru +
//     peran bawaan + akun Owner (google_sub terisi) + langganan
//     trial 30 hari, lalu sesi diterbitkan. Keputusan desain: satu
//     tombol "Lanjutkan dengan Google" melayani daftar & masuk —
//     pengguna tidak perlu memilih alur terlebih dahulu.
// Sukses selalu berakhir 302 ke <APP_PUBLIC_URL>/auth/google/
// selesai#token=<jwt> (fragment — token tidak masuk log server);
// kegagalan 302 ke /login?error=<kode> tanpa membocorkan rincian.
//
// Kredensial (Client ID/Secret) dibaca dari pengaturan platform
// terenkripsi yang diatur Master (Fase 2) — BUKAN dari env.
// JAHITAN UJI: pengambilan profil di balik field AmbilProfil
// (fungsi yang dapat diganti pada go test), sehingga pencocokan &
// provisioning dapat diuji penuh tanpa jaringan ke Google.

import (
	"context"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"

	"inventrack/backend/internal/config"
	"inventrack/backend/internal/models"
	"inventrack/backend/internal/repository"
	"inventrack/backend/internal/util"
)

// Kode galat callback — dipetakan handler menjadi
// /login?error=<kode> dan diterjemahkan halaman login.
const (
	GoogleErrGagal    = "google_gagal"
	GoogleErrEmail    = "google_email_belum_terverifikasi"
	GoogleErrNonaktif = "akun_nonaktif"
	// GoogleErrDimatikan: Login Google sengaja DINONAKTIFKAN
	// Master lewat saklar google_aktif (kredensial tetap ada).
	GoogleErrDimatikan = "google_nonaktif"
)

// ProfilGoogle adalah profil ternormalisasi dari userinfo Google.
type ProfilGoogle struct {
	Sub           string // pengenal subjek stabil akun Google
	Email         string
	EmailVerified bool
	Name          string
}

// PengambilProfilGoogle adalah jahitan uji alur OAuth: menukar
// authorization code menjadi ProfilGoogle. Implementasi produksi
// AmbilProfilGoogleHTTP; pengujian menggantinya dengan profil
// tersimulasi.
type PengambilProfilGoogle func(ctx context.Context, code, clientID, clientSecret, redirectURI string) (*ProfilGoogle, error)

// GoogleService menampung dependensi alur Google.
type GoogleService struct {
	Cfg   config.Config
	Atur  *PlatformSettingsService
	Users *repository.UserRepo
	Saas  *SaasService
	Logs  *repository.LogRepo
	// AmbilProfil dapat diganti pada pengujian; kosong → HTTP asli.
	AmbilProfil PengambilProfilGoogle
}

// Terkonfigurasi melaporkan apakah Login Google dapat dipakai:
// Client ID & Secret terisi DAN saklar Master (google_aktif)
// menyala. Saklar mati membuat alur tertolak sama rapi-nya
// dengan belum terkonfigurasi (handler membedakan pesannya
// lewat Dinonaktifkan).
func (g *GoogleService) Terkonfigurasi() (clientID, clientSecret string, ok bool) {
	n, err := g.Atur.Ambil()
	if err != nil {
		return "", "", false
	}
	if !n.GoogleBolehDipakai() {
		return "", "", false
	}
	return n.GoogleClientID, n.GoogleClientSecret, true
}

// Dinonaktifkan melaporkan keadaan khusus "kredensial ADA tetapi
// saklar Master mati" — handler memakainya untuk membalas
// google_nonaktif (bukan google_belum_diatur), dan halaman login
// menerjemahkannya sebagai dinonaktifkan pengelola platform.
func (g *GoogleService) Dinonaktifkan() bool {
	n, err := g.Atur.Ambil()
	if err != nil {
		return false
	}
	return n.GoogleTerkonfigurasi() && !n.GoogleAktif
}

// ---------- State bertanda tangan (anti-CSRF OAuth) ----------

type stateGoogle struct {
	Mode  string `json:"m"` // selalu "login" — satu alur daftar+masuk
	Nonce string `json:"n"`
	Exp   int64  `json:"e"` // unix kedaluwarsa
}

// BuatState membuat state OAuth: muatan JSON (mode, nonce acak,
// kedaluwarsa 10 menit) + tanda tangan HMAC-SHA256 memakai rahasia
// JWT server, dikodekan base64url "muatan.tanda-tangan". Nilai
// kedua adalah NONCE mentahnya: handler menanamnya sebagai cookie
// HttpOnly di browser yang memulai alur, dan callback wajib
// menunjukkan cookie yang sama — tanpa ikatan ini, state dari satu
// browser dapat dipakai menyelesaikan login di browser lain
// (login CSRF; temuan ronde review lanjutan).
func (g *GoogleService) BuatState() (string, string, error) {
	nonce := make([]byte, 16)
	if _, err := rand.Read(nonce); err != nil {
		return "", "", err
	}
	nonceHex := hex.EncodeToString(nonce)
	muatan, err := json.Marshal(stateGoogle{
		Mode: "login", Nonce: nonceHex,
		Exp: time.Now().Add(10 * time.Minute).Unix(),
	})
	if err != nil {
		return "", "", err
	}
	mac := hmac.New(sha256.New, []byte(g.Cfg.JWTSecret))
	mac.Write(muatan)
	return base64.RawURLEncoding.EncodeToString(muatan) + "." +
		base64.RawURLEncoding.EncodeToString(mac.Sum(nil)), nonceHex, nil
}

// VerifikasiState memeriksa tanda tangan, mode, kedaluwarsa, DAN
// ikatan browser: nonce di dalam state harus sama dengan nonce
// cookie yang ditanam GoogleStart di browser yang memulai alur.
// Semua kegagalan dilaporkan sebagai galat generik (perincian
// tidak dibocorkan ke browser).
func (g *GoogleService) VerifikasiState(s, nonceCookie string) error {
	bagian := strings.Split(s, ".")
	if len(bagian) != 2 {
		return errors.New("state tidak berbentuk sah")
	}
	muatan, err := base64.RawURLEncoding.DecodeString(bagian[0])
	if err != nil {
		return errors.New("state tidak terbaca")
	}
	tanda, err := base64.RawURLEncoding.DecodeString(bagian[1])
	if err != nil {
		return errors.New("tanda tangan state tidak terbaca")
	}
	mac := hmac.New(sha256.New, []byte(g.Cfg.JWTSecret))
	mac.Write(muatan)
	if !hmac.Equal(tanda, mac.Sum(nil)) {
		return errors.New("tanda tangan state tidak sah")
	}
	var st stateGoogle
	if err := json.Unmarshal(muatan, &st); err != nil {
		return errors.New("muatan state tidak sah")
	}
	if st.Mode != "login" {
		return errors.New("mode state tidak dikenal")
	}
	if time.Now().Unix() > st.Exp {
		return errors.New("state kedaluwarsa")
	}
	if nonceCookie == "" || !hmac.Equal([]byte(st.Nonce), []byte(nonceCookie)) {
		return errors.New("state tidak terikat ke browser yang memulai")
	}
	return nil
}

// URLMulai menyusun URL otorisasi Google untuk /auth/google/start.
// Nilai kedua adalah nonce state — handler menanamnya sebagai
// cookie pengikat browser (lihat BuatState).
func (g *GoogleService) URLMulai() (string, string, error) {
	clientID, _, ok := g.Terkonfigurasi()
	if !ok {
		return "", "", errors.New("login Google belum dikonfigurasi")
	}
	state, nonce, err := g.BuatState()
	if err != nil {
		return "", "", err
	}
	q := url.Values{
		"client_id":     {clientID},
		"redirect_uri":  {g.Cfg.GoogleRedirectURI()},
		"response_type": {"code"},
		"scope":         {"openid email profile"},
		"state":         {state},
		"prompt":        {"select_account"},
	}
	return "https://accounts.google.com/o/oauth2/v2/auth?" + q.Encode(), nonce, nil
}

// Selesaikan menukar code callback menjadi profil (lewat jahitan
// AmbilProfil) lalu menyelesaikannya menjadi sesi. Nilai ketiga
// adalah kode galat untuk /login?error= ("" = sukses).
func (g *GoogleService) Selesaikan(ctx context.Context, code string) (*models.User, string, string) {
	clientID, clientSecret, ok := g.Terkonfigurasi()
	if !ok || code == "" {
		return nil, "", GoogleErrGagal
	}
	ambil := g.AmbilProfil
	if ambil == nil {
		ambil = AmbilProfilGoogleHTTP
	}
	profil, err := ambil(ctx, code, clientID, clientSecret, g.Cfg.GoogleRedirectURI())
	if err != nil || profil == nil {
		return nil, "", GoogleErrGagal
	}
	return g.SelesaikanProfil(profil)
}

// SelesaikanProfil adalah inti pencocokan yang dapat diuji tanpa
// jaringan: email terverifikasi → cocokkan pengguna → tautkan
// google_sub / provisioning otomatis → terbitkan JWT dengan
// pembangun klaim yang sama seperti login kata sandi.
func (g *GoogleService) SelesaikanProfil(profil *ProfilGoogle) (*models.User, string, string) {
	if profil == nil || !profil.EmailVerified {
		return nil, "", GoogleErrEmail
	}
	email := strings.ToLower(strings.TrimSpace(profil.Email))
	if email == "" || strings.TrimSpace(profil.Sub) == "" {
		return nil, "", GoogleErrGagal
	}
	user, err := g.Users.FindByEmail(email)
	if err != nil {
		return nil, "", GoogleErrGagal
	}
	if user == nil {
		// PROVISIONING OTOMATIS: pengguna Google baru langsung
		// menjadi Owner perusahaan barunya dengan trial 30 hari.
		user, err = g.Saas.DaftarkanDariGoogle(email,
			NamaPerusahaanGoogle(profil), NamaPemilikGoogle(profil), profil.Sub)
		if err != nil {
			return nil, "", GoogleErrGagal
		}
	} else {
		if !user.Active {
			return nil, "", GoogleErrNonaktif
		}
		// Akun yang SUDAH tertaut ke satu identitas Google tidak
		// boleh diambil alih identitas Google lain yang kebetulan
		// memakai email sama (sub berbeda = akun Google berbeda):
		// tolak, jangan diam-diam mengabaikan sub yang tersimpan.
		if user.GoogleSub != "" && user.GoogleSub != profil.Sub {
			return nil, "", GoogleErrGagal
		}
		if user.GoogleSub == "" {
			if err := g.Users.SetGoogleSub(user.ID, profil.Sub); err == nil {
				user.GoogleSub = profil.Sub
			}
		}
	}
	token, err := util.SignJWT(g.Cfg.JWTSecret, KlaimUntuk(user), g.Cfg.JWTTTLHours)
	if err != nil {
		return nil, "", GoogleErrGagal
	}
	if g.Logs != nil {
		_ = g.Logs.Insert(models.ActivityLog{
			CompanyID: user.CompanyIDValue(),
			UserID:    &user.ID, UserName: user.Name,
			Action: "GOOGLE_LOGIN", Entity: "users",
			EntityID:    fmt.Sprint(user.ID),
			Description: "Masuk dengan Google: " + user.Email,
		})
	}
	return user, token, ""
}

// NamaPerusahaanGoogle menurunkan nama perusahaan bawaan untuk
// provisioning: "<Nama Google> Company" bila nama tersedia,
// selain itu bagian lokal email.
func NamaPerusahaanGoogle(p *ProfilGoogle) string {
	if n := strings.TrimSpace(p.Name); n != "" {
		return n + " Company"
	}
	return BagianLokalEmail(p.Email)
}

// NamaPemilikGoogle menurunkan nama tampilan Owner hasil
// provisioning: nama Google, selain itu bagian lokal email.
func NamaPemilikGoogle(p *ProfilGoogle) string {
	if n := strings.TrimSpace(p.Name); n != "" {
		return n
	}
	return BagianLokalEmail(p.Email)
}

// BagianLokalEmail mengembalikan teks sebelum "@".
func BagianLokalEmail(email string) string {
	email = strings.ToLower(strings.TrimSpace(email))
	if i := strings.Index(email, "@"); i > 0 {
		return email[:i]
	}
	if email == "" {
		return "Pengguna"
	}
	return email
}

// AmbilProfilGoogleHTTP adalah implementasi produksi jahitan
// profil: menukar authorization code di endpoint token Google,
// lalu membaca userinfo OpenID Connect dengan access token-nya.
// Timeout keseluruhan wajar (10 detik per panggilan).
func AmbilProfilGoogleHTTP(ctx context.Context, code, clientID, clientSecret, redirectURI string) (*ProfilGoogle, error) {
	klien := &http.Client{Timeout: 10 * time.Second}
	form := url.Values{
		"code":          {code},
		"client_id":     {clientID},
		"client_secret": {clientSecret},
		"redirect_uri":  {redirectURI},
		"grant_type":    {"authorization_code"},
	}
	reqToken, err := http.NewRequestWithContext(ctx, http.MethodPost,
		"https://oauth2.googleapis.com/token", strings.NewReader(form.Encode()))
	if err != nil {
		return nil, err
	}
	reqToken.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	respToken, err := klien.Do(reqToken)
	if err != nil {
		return nil, err
	}
	defer respToken.Body.Close()
	badan, err := io.ReadAll(io.LimitReader(respToken.Body, 1<<20))
	if err != nil {
		return nil, err
	}
	var tokenResp struct {
		AccessToken string `json:"access_token"`
		Error       string `json:"error"`
	}
	if err := json.Unmarshal(badan, &tokenResp); err != nil ||
		tokenResp.AccessToken == "" || tokenResp.Error != "" {
		return nil, errors.New("penukaran kode Google gagal")
	}
	reqInfo, err := http.NewRequestWithContext(ctx, http.MethodGet,
		"https://openidconnect.googleapis.com/v1/userinfo", nil)
	if err != nil {
		return nil, err
	}
	reqInfo.Header.Set("Authorization", "Bearer "+tokenResp.AccessToken)
	respInfo, err := klien.Do(reqInfo)
	if err != nil {
		return nil, err
	}
	defer respInfo.Body.Close()
	badanInfo, err := io.ReadAll(io.LimitReader(respInfo.Body, 1<<20))
	if err != nil {
		return nil, err
	}
	var info struct {
		Sub           string `json:"sub"`
		Email         string `json:"email"`
		EmailVerified bool   `json:"email_verified"`
		Name          string `json:"name"`
	}
	if err := json.Unmarshal(badanInfo, &info); err != nil || info.Sub == "" {
		return nil, errors.New("profil Google tidak terbaca")
	}
	return &ProfilGoogle{
		Sub: info.Sub, Email: info.Email,
		EmailVerified: info.EmailVerified, Name: info.Name,
	}, nil
}
