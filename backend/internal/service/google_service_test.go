package service

// Uji unit Login dengan Google (SaaS Fase 4):
//   - state OAuth: sah / tanda tangan rusak / kedaluwarsa / bentuk
//     rusak — fungsi murni di atas rahasia JWT uji.
//   - pencocokan & provisioning lewat SelesaikanProfil (inti yang
//     sama dipakai callback HTTP, dengan profil tersimulasi
//     menggantikan panggilan ke Google): pengguna lama → sesi +
//     google_sub tertaut; email baru → perusahaan + trial + Owner
//     ber-google_sub; pengguna nonaktif → tertolak; email belum
//     terverifikasi → tertolak.
// Basis datanya SQLite in-memory dengan DDL minimal tabel yang
// disentuh jalur ini (produksi memakai migrasi MySQL — cakupan
// HTTP penuhnya dibuktikan seksi S26/S27 di scripts/e2e.sh).

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"strconv"
	"strings"
	"testing"
	"time"

	"gorm.io/driver/sqlite"
	"gorm.io/gorm"

	"inventrack/backend/internal/config"
	"inventrack/backend/internal/models"
	"inventrack/backend/internal/repository"
	"inventrack/backend/internal/util"
)

const ddlGoogleUji = `
CREATE TABLE companies (id INTEGER PRIMARY KEY AUTOINCREMENT, nama TEXT, status TEXT DEFAULT 'aktif', dibuat_pada TEXT DEFAULT (CURRENT_TIMESTAMP));
CREATE TABLE users (id INTEGER PRIMARY KEY AUTOINCREMENT, company_id INTEGER NULL, is_master INTEGER NOT NULL DEFAULT 0, name TEXT, email TEXT, password_hash TEXT, google_sub TEXT NULL, role TEXT, extra_role TEXT, unit_id INTEGER NULL, active INTEGER NOT NULL DEFAULT 1, created_at TEXT NOT NULL DEFAULT (CURRENT_TIMESTAMP));
CREATE TABLE units (id INTEGER PRIMARY KEY AUTOINCREMENT, company_id INTEGER, name TEXT, parent_id INTEGER NULL);
CREATE TABLE roles (id INTEGER PRIMARY KEY AUTOINCREMENT, company_id INTEGER, name TEXT, label TEXT, scope TEXT, is_system INTEGER, sort_order INTEGER);
CREATE TABLE role_permissions (role_id INTEGER, permission_key TEXT);
CREATE TABLE organizations (id INTEGER PRIMARY KEY AUTOINCREMENT, name TEXT, company_id INTEGER);
CREATE TABLE settings (id INTEGER PRIMARY KEY AUTOINCREMENT, company_id INTEGER, setting_key TEXT, setting_value TEXT, value_type TEXT, description TEXT, updated_by TEXT, updated_at TEXT);
CREATE TABLE subscriptions (id INTEGER PRIMARY KEY AUTOINCREMENT, company_id INTEGER, plan_id INTEGER NULL, payment_id INTEGER NULL, jenis TEXT, status TEXT, mulai TEXT, berakhir TEXT, dibuat_pada TEXT DEFAULT (CURRENT_TIMESTAMP));
CREATE TABLE activity_logs (id INTEGER PRIMARY KEY AUTOINCREMENT, company_id INTEGER, user_id INTEGER NULL, user_name TEXT, action TEXT, entity TEXT, entity_id TEXT, description TEXT, reason TEXT, changes TEXT, created_at TEXT DEFAULT (CURRENT_TIMESTAMP));
`

func googleUjiSetup(t *testing.T) (*GoogleService, *gorm.DB) {
	t.Helper()
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	if err != nil {
		t.Fatalf("buka sqlite: %v", err)
	}
	sqlDB, err := db.DB()
	if err != nil {
		t.Fatalf("db handle: %v", err)
	}
	sqlDB.SetMaxOpenConns(1) // :memory: harus satu koneksi
	for _, stmt := range strings.Split(ddlGoogleUji, ";") {
		if strings.TrimSpace(stmt) == "" {
			continue
		}
		if err := db.Exec(stmt).Error; err != nil {
			t.Fatalf("DDL %q: %v", stmt, err)
		}
	}
	cfg := config.Config{JWTSecret: "rahasia-uji-google", JWTTTLHours: 12}
	users := &repository.UserRepo{DB: db}
	saas := &SaasService{
		Repo:  &repository.SaasRepo{DB: db},
		Users: users,
		Logs:  &repository.LogRepo{DB: db},
	}
	g := &GoogleService{
		Cfg:   cfg,
		Users: users,
		Saas:  saas,
		Logs:  &repository.LogRepo{DB: db},
	}
	return g, db
}

func TestGoogleStateSahDanRusak(t *testing.T) {
	g, _ := googleUjiSetup(t)
	state, nonce, err := g.BuatState()
	if err != nil {
		t.Fatalf("BuatState: %v", err)
	}
	if err := g.VerifikasiState(state, nonce); err != nil {
		t.Errorf("state segar + cookie nonce yang sama harus sah, dapat: %v", err)
	}
	// Ikatan browser: cookie kosong / nonce browser lain → tertolak
	// (state tidak dapat dipindah ke browser lain — anti login CSRF).
	if err := g.VerifikasiState(state, ""); err == nil {
		t.Error("state tanpa cookie pengikat harus tertolak")
	}
	if err := g.VerifikasiState(state, "00000000000000000000000000000000"); err == nil {
		t.Error("state dengan nonce cookie berbeda harus tertolak")
	}
	// Muatan diubah (tanda tangan tidak lagi cocok).
	bagian := strings.Split(state, ".")
	palsu := bagian[0][:len(bagian[0])-2] + "AA." + bagian[1]
	if err := g.VerifikasiState(palsu, nonce); err == nil {
		t.Error("state dengan muatan diubah harus tertolak")
	}
	// Tanda tangan diganti.
	if err := g.VerifikasiState(bagian[0]+".AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA", nonce); err == nil {
		t.Error("state dengan tanda tangan palsu harus tertolak")
	}
	// Bentuk rusak.
	for _, s := range []string{"", "abc", "a.b.c", "..", "####.####"} {
		if err := g.VerifikasiState(s, nonce); err == nil {
			t.Errorf("state %q harus tertolak", s)
		}
	}
	// Rahasia berbeda → tanda tangan tidak sah.
	lain := &GoogleService{Cfg: config.Config{JWTSecret: "rahasia-lain"}}
	if err := lain.VerifikasiState(state, nonce); err == nil {
		t.Error("state dari rahasia lain harus tertolak")
	}
}

func TestGoogleStateKedaluwarsa(t *testing.T) {
	g, _ := googleUjiSetup(t)
	// Susun state manual dengan kedaluwarsa lampau memakai
	// konstruksi yang sama (muatan + HMAC rahasia uji).
	muatan := []byte(`{"m":"login","n":"00","e":` +
		strconv.FormatInt(time.Now().Add(-time.Minute).Unix(), 10) + `}`)
	mac := hmac.New(sha256.New, []byte(g.Cfg.JWTSecret))
	mac.Write(muatan)
	state := base64.RawURLEncoding.EncodeToString(muatan) + "." +
		base64.RawURLEncoding.EncodeToString(mac.Sum(nil))
	if err := g.VerifikasiState(state, "00"); err == nil {
		t.Error("state kedaluwarsa harus tertolak")
	}
}

// Pengguna yang sudah punya akun (kata sandi) masuk lewat Google:
// sesi terbit dan google_sub tertaut ke akunnya.
func TestGooglePenggunaLamaTertaut(t *testing.T) {
	g, db := googleUjiSetup(t)
	var compID int64 = 7
	if err := db.Exec("INSERT INTO companies (id, nama, status) VALUES (7, 'PT Uji', 'aktif')").Error; err != nil {
		t.Fatal(err)
	}
	lama := &models.User{
		CompanyID: &compID, Name: "Lama", Email: "lama@uji.id",
		PasswordHash: "x", Role: models.RoleOwner, Active: true,
	}
	uid, err := g.Users.InsertUser(lama)
	if err != nil {
		t.Fatalf("InsertUser: %v", err)
	}
	user, token, kode := g.SelesaikanProfil(&ProfilGoogle{
		Sub: "sub-123", Email: "LAMA@uji.id", EmailVerified: true, Name: "Lama",
	})
	if kode != "" {
		t.Fatalf("kode galat tak terduga: %s", kode)
	}
	if user == nil || user.ID != uid {
		t.Fatalf("pengguna salah: %+v", user)
	}
	if token == "" {
		t.Error("token sesi harus terbit")
	}
	klaim, err := util.ParseJWT(g.Cfg.JWTSecret, token)
	if err != nil || klaim.UserID != uid || klaim.CompanyID != compID {
		t.Errorf("klaim token tidak sesuai: %+v (%v)", klaim, err)
	}
	// Tautan tersimpan di database.
	segar, err := g.Users.FindByEmail("lama@uji.id")
	if err != nil || segar == nil {
		t.Fatalf("FindByEmail: %v", err)
	}
	if segar.GoogleSub != "sub-123" {
		t.Errorf("google_sub harus tertaut, dapat %q", segar.GoogleSub)
	}
}

// Akun yang sudah tertaut ke SATU identitas Google tidak boleh
// masuk lewat identitas Google LAIN dengan email yang sama
// (sub berbeda = akun Google berbeda) — ditolak google_gagal.
func TestGoogleSubBerbedaDitolak(t *testing.T) {
	g, db := googleUjiSetup(t)
	var compID int64 = 9
	if err := db.Exec("INSERT INTO companies (id, nama, status) VALUES (9, 'PT Uji Sub', 'aktif')").Error; err != nil {
		t.Fatal(err)
	}
	tertambat := &models.User{
		CompanyID: &compID, Name: "Tambat", Email: "tambat@uji.id",
		PasswordHash: "x", Role: models.RoleOwner, Active: true,
	}
	uidT, err := g.Users.InsertUser(tertambat)
	if err != nil {
		t.Fatalf("InsertUser: %v", err)
	}
	// google_sub disimpan lewat SetGoogleSub (InsertUser tidak
	// mengisi kolom itu) — tautkan identitas aslinya dulu.
	if err := g.Users.SetGoogleSub(uidT, "sub-asli"); err != nil {
		t.Fatalf("SetGoogleSub: %v", err)
	}
	user, token, kode := g.SelesaikanProfil(&ProfilGoogle{
		Sub: "sub-lain", Email: "tambat@uji.id", EmailVerified: true, Name: "Tambat",
	})
	if kode != GoogleErrGagal || user != nil || token != "" {
		t.Errorf("sub berbeda harus ditolak google_gagal, dapat kode=%q user=%v token=%q", kode, user, token)
	}
	// Sub yang SAMA tetap lolos.
	user, token, kode = g.SelesaikanProfil(&ProfilGoogle{
		Sub: "sub-asli", Email: "tambat@uji.id", EmailVerified: true, Name: "Tambat",
	})
	if kode != "" || user == nil || token == "" {
		t.Errorf("sub yang sama harus lolos, dapat kode=%q", kode)
	}
}

// Email Google yang belum dikenal → provisioning otomatis:
// perusahaan baru + Owner + google_sub + trial 30 hari.
func TestGoogleProvisioningOtomatis(t *testing.T) {
	g, db := googleUjiSetup(t)
	user, token, kode := g.SelesaikanProfil(&ProfilGoogle{
		Sub: "sub-baru", Email: "sinta@baru.id", EmailVerified: true, Name: "Sinta",
	})
	if kode != "" {
		t.Fatalf("kode galat tak terduga: %s", kode)
	}
	if user == nil {
		t.Fatal("pengguna hasil provisioning kosong")
	}
	if token == "" {
		t.Error("token sesi harus terbit")
	}
	if user.GoogleSub != "sub-baru" {
		t.Errorf("google_sub Owner baru harus terisi, dapat %q", user.GoogleSub)
	}
	if user.Role != models.RoleOwner {
		t.Errorf("pengguna baru harus Owner, dapat %q", user.Role)
	}
	cid := user.CompanyIDValue()
	if cid == 0 {
		t.Fatal("company_id Owner baru kosong")
	}
	comp, err := g.Saas.Repo.FindCompany(cid)
	if err != nil || comp == nil {
		t.Fatalf("perusahaan hasil provisioning tidak ditemukan: %v", err)
	}
	if comp.Nama != "Sinta Company" {
		t.Errorf("nama perusahaan bawaan = %q, ingin 'Sinta Company'", comp.Nama)
	}
	// Langganan trial ±30 hari.
	sub, err := g.Saas.Repo.SubscriptionTerakhir(cid)
	if err != nil || sub == nil {
		t.Fatalf("langganan trial tidak ada: %v", err)
	}
	if sub.Jenis != "trial" {
		t.Errorf("jenis langganan = %q, ingin trial", sub.Jenis)
	}
	mulai, err := time.Parse("2006-01-02 15:04:05", sub.Mulai)
	if err != nil {
		t.Fatalf("mulai tak terbaca: %v", err)
	}
	berakhir, err := time.Parse("2006-01-02 15:04:05", sub.Berakhir)
	if err != nil {
		t.Fatalf("berakhir tak terbaca: %v", err)
	}
	if selisih := berakhir.Sub(mulai); selisih < 29*24*time.Hour || selisih > 31*24*time.Hour {
		t.Errorf("masa trial = %v, ingin ±30 hari", selisih)
	}
	// Peran bawaan tenant ikut dibuat (fondasi SeedTenantDefaults).
	var nPeran int64
	if err := db.Table("roles").Where("company_id = ?", cid).Count(&nPeran).Error; err != nil {
		t.Fatal(err)
	}
	if nPeran != 6 {
		t.Errorf("peran bawaan tenant = %d, ingin 6", nPeran)
	}
	// Masuk kedua kalinya memakai perusahaan yang sama (tidak
	// membuat perusahaan baru).
	user2, _, kode2 := g.SelesaikanProfil(&ProfilGoogle{
		Sub: "sub-baru", Email: "sinta@baru.id", EmailVerified: true, Name: "Sinta",
	})
	if kode2 != "" || user2 == nil || user2.CompanyIDValue() != cid {
		t.Errorf("masuk kedua harus ke perusahaan sama: kode=%s user=%+v", kode2, user2)
	}
	var nComp int64
	if err := db.Table("companies").Count(&nComp).Error; err != nil {
		t.Fatal(err)
	}
	if nComp != 1 {
		t.Errorf("jumlah perusahaan = %d, ingin tetap 1", nComp)
	}
}

// Tanpa nama Google: nama perusahaan dari bagian lokal email.
func TestGoogleProvisioningTanpaNama(t *testing.T) {
	g, _ := googleUjiSetup(t)
	user, _, kode := g.SelesaikanProfil(&ProfilGoogle{
		Sub: "sub-x", Email: "budi.santoso@mail.id", EmailVerified: true,
	})
	if kode != "" || user == nil {
		t.Fatalf("provisioning gagal: kode=%s", kode)
	}
	comp, err := g.Saas.Repo.FindCompany(user.CompanyIDValue())
	if err != nil || comp == nil {
		t.Fatalf("perusahaan tidak ditemukan: %v", err)
	}
	if comp.Nama != "budi.santoso" {
		t.Errorf("nama perusahaan = %q, ingin 'budi.santoso'", comp.Nama)
	}
}

// Pengguna nonaktif ditolak; email belum terverifikasi ditolak
// TANPA membuat akun/perusahaan apa pun.
func TestGooglePenolakan(t *testing.T) {
	g, db := googleUjiSetup(t)
	var compID int64 = 3
	if err := db.Exec("INSERT INTO companies (id, nama, status) VALUES (3, 'PT Nonaktif', 'aktif')").Error; err != nil {
		t.Fatal(err)
	}
	if _, err := g.Users.InsertUser(&models.User{
		CompanyID: &compID, Name: "Mati", Email: "mati@uji.id",
		PasswordHash: "x", Role: models.RoleOwner, Active: false,
	}); err != nil {
		t.Fatal(err)
	}
	if _, _, kode := g.SelesaikanProfil(&ProfilGoogle{
		Sub: "sub-mati", Email: "mati@uji.id", EmailVerified: true,
	}); kode != GoogleErrNonaktif {
		t.Errorf("pengguna nonaktif: kode = %q, ingin %q", kode, GoogleErrNonaktif)
	}
	if _, _, kode := g.SelesaikanProfil(&ProfilGoogle{
		Sub: "sub-baru", Email: "belum@verif.id", EmailVerified: false, Name: "Belum",
	}); kode != GoogleErrEmail {
		t.Errorf("email belum terverifikasi: kode = %q, ingin %q", kode, GoogleErrEmail)
	}
	var nComp int64
	if err := db.Table("companies").Count(&nComp).Error; err != nil {
		t.Fatal(err)
	}
	if nComp != 1 {
		t.Errorf("penolakan tidak boleh membuat perusahaan (ada %d)", nComp)
	}
	if _, _, kode := g.SelesaikanProfil(nil); kode != GoogleErrEmail {
		t.Errorf("profil nil: kode = %q, ingin %q", kode, GoogleErrEmail)
	}
}
