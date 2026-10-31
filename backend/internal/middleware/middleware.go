// Package middleware berisi penjaga gerbang HTTP versi Gin: autentikasi
// JWT (akun + izin efektif dimuat ulang per request dari database),
// otorisasi berbasis IZIN katalog rbac (RBAC dinamis — bukan lagi
// nama peran), dan CORS.
//
// Cakupan unit ditegakkan DUA lapis:
//  1. di sini — klaim unit_id dari token disimpan di gin.Context;
//  2. di repository — service meneruskan cakupan itu sebagai filter wajib
//     yang tidak bisa dilewati parameter query dari pengguna.
package middleware

import (
	"net/http"
	"strings"

	"github.com/gin-gonic/gin"

	"inventrack/backend/internal/models"
	"inventrack/backend/internal/rbac"
	"inventrack/backend/internal/util"
)

const userKey = "pengguna"

// UserLookup memuat ulang pengguna dari database berdasarkan ID —
// dipakai Auth untuk memeriksa status akun pada setiap permintaan.
type UserLookup func(userID int64) (*models.User, error)

// Auth memverifikasi header "Authorization: Bearer <JWT>" dan menyimpan
// klaim pengguna di konteks Gin. Tanpa token valid → 401.
func Auth(jwtSecret string) gin.HandlerFunc {
	return AuthChecked(jwtSecret, nil)
}

// AuthChecked adalah Auth + pemeriksaan akun ke database (bila lookup
// diberikan): JWT bersifat stateless, jadi tanpa pemeriksaan ini token
// milik pengguna yang DINONAKTIFKAN tetap berlaku sampai kedaluwarsa
// dan perubahan peran tidak terasa sampai login ulang (temuan uji
// manual Fase B). Dengan lookup: akun nonaktif/tidak ditemukan → 401,
// dan peran/peran tambahan/unit pada klaim disegarkan dari database.
func AuthChecked(jwtSecret string, lookup UserLookup) gin.HandlerFunc {
	return func(c *gin.Context) {
		h := c.GetHeader("Authorization")
		if !strings.HasPrefix(h, "Bearer ") {
			util.Fail(c.Writer, http.StatusUnauthorized, "token tidak ada — silakan login")
			c.Abort()
			return
		}
		claims, err := util.ParseJWT(jwtSecret, strings.TrimPrefix(h, "Bearer "))
		if err != nil {
			util.Fail(c.Writer, http.StatusUnauthorized, "token tidak valid atau sudah kedaluwarsa")
			c.Abort()
			return
		}
		if lookup != nil {
			u, lerr := lookup(claims.UserID)
			if lerr != nil || u == nil || !u.Active {
				util.Fail(c.Writer, http.StatusUnauthorized, "akun tidak aktif atau tidak ditemukan — silakan login ulang")
				c.Abort()
				return
			}
			claims.Name = u.Name
			claims.Role = u.Role
			claims.ExtraRole = u.ExtraRole
			claims.UnitID = u.UnitID
			// SaaS Fase 1: konteks tenant disegarkan dari database —
			// company_id & is_master pada klaim SELALU mengikuti
			// baris pengguna, bukan sekadar isi token saat login.
			claims.CompanyID = u.CompanyIDValue()
			claims.IsMaster = u.IsMaster
			// RBAC dinamis: izin efektif & cakupan disegarkan dari
			// database pada SETIAP request — perubahan matriks oleh
			// Owner berlaku seketika, tanpa login ulang.
			claims.Permissions = u.Permissions
			claims.Scope = u.RoleScope
		}
		c.Set(userKey, claims)
		c.Next()
	}
}

// User mengambil klaim pengguna dari konteks Gin (nil bila belum login).
func User(c *gin.Context) *util.Claims {
	v, ok := c.Get(userKey)
	if !ok {
		return nil
	}
	claims, _ := v.(*util.Claims)
	return claims
}

// ScopeUnitID mengembalikan cakupan unit yang wajib diterapkan ke
// query. Sejak RBAC dinamis, cakupan adalah sifat PERAN di database
// (roles.scope milik peran UTAMA pengguna): "unit_sendiri" → data
// terfilter ke unit pengguna; "semua_unit" → tanpa filter. Peran
// tambahan memberi izin aksi, BUKAN wilayah — cakupan tidak pernah
// melebar/melebar oleh izin (invarian keselamatan).
// Jalan pintas aman: klaim tanpa Scope (token lama / konstruksi tes)
// memakai cakupan bawaan menurut nama peran.
func ScopeUnitID(c *util.Claims) *int64 {
	if c == nil {
		return nil
	}
	scope := c.Scope
	if scope == "" {
		scope = rbac.BuiltinScope[c.Role]
	}
	if scope == "unit_sendiri" {
		return c.UnitID
	}
	return nil
}

// HasPermission memeriksa izin efektif klaim (dari database via
// AuthChecked; jatuh ke matriks bawaan bila belum dimuat).
func HasPermission(c *util.Claims, key string) bool {
	if c == nil {
		return false
	}
	return rbac.Has(c.Permissions, c.Role, c.ExtraRole, key)
}

// RequirePermission membatasi route hanya untuk pemegang izin
// tertentu → selain itu 403. Inilah pengganti RequireRoles sejak
// RBAC dinamis: yang diperiksa izin, bukan nama peran, sehingga
// Super Admin dapat mengatur ulang pembagian tanpa mengubah kode.
func RequirePermission(key string) gin.HandlerFunc {
	return func(c *gin.Context) {
		if !HasPermission(User(c), key) {
			util.Fail(c.Writer, http.StatusForbidden, "peran Anda tidak memiliki izin untuk aksi ini ("+key+")")
			c.Abort()
			return
		}
		c.Next()
	}
}

// RequireAnyPermission mengizinkan route bila pemanggil memegang
// SALAH SATU izin (mis. unggah bukti umum / bukti khusus opname).
func RequireAnyPermission(keys ...string) gin.HandlerFunc {
	return func(c *gin.Context) {
		u := User(c)
		for _, k := range keys {
			if HasPermission(u, k) {
				c.Next()
				return
			}
		}
		util.Fail(c.Writer, http.StatusForbidden, "peran Anda tidak memiliki izin untuk aksi ini")
		c.Abort()
	}
}

// ---------- Penjaga SaaS (Fase 1) ----------

// TenantOnly menolak akun Master dari endpoint data perusahaan:
// Master mengelola PLATFORM (paket, token, monitoring), bukan isi
// inventaris tenant mana pun. Pesannya eksplisit sesuai rancangan.
func TenantOnly() gin.HandlerFunc {
	return func(c *gin.Context) {
		u := User(c)
		if u != nil && u.IsMaster {
			util.Fail(c.Writer, http.StatusForbidden,
				"Akun Master tidak mengakses data perusahaan — gunakan panel Master untuk mengelola platform")
			c.Abort()
			return
		}
		c.Next()
	}
}

// RequireMaster membatasi grup /api/v1/master/* hanya untuk akun
// Master platform.
func RequireMaster() gin.HandlerFunc {
	return func(c *gin.Context) {
		u := User(c)
		if u == nil || !u.IsMaster {
			util.Fail(c.Writer, http.StatusForbidden,
				"area ini khusus akun Master platform")
			c.Abort()
			return
		}
		c.Next()
	}
}

// PemeriksaLangganan mengembalikan status langganan efektif
// (trial|aktif|kedaluwarsa|suspend) satu perusahaan.
type PemeriksaLangganan func(companyID int64) (string, error)

// jalurBebasKedaluwarsa adalah awalan jalur (relatif /api/v1) yang
// tetap boleh diakses perusahaan yang langganannya KEDALUWARSA:
// profil (untuk layar kunci), langganan & pembayaran (untuk
// memperpanjang), tiket pengaduan, dan konfigurasi platform publik.
//
// PERBAIKAN Fase 4: entri tiket adalah "/tiket" TANPA garis miring
// ekor. Sebelumnya "/tiket/" membuat jalur persis "/tiket" (GET
// daftar & POST buat tiket tenant) TIDAK cocok dengan pencocokan
// awalan di jalurBebas, sehingga perusahaan kedaluwarsa justru
// terhalang 402 saat hendak membuat tiket — jalan keluar yang
// justru harus selalu terbuka.
var jalurBebasKedaluwarsa = []string{"/auth/me", "/billing/", "/tiket", "/platform/"}

// jalurBebasSuspend jauh lebih sempit: perusahaan yang DISUSPEND
// Master hanya boleh membaca profilnya dan memakai TIKET pengaduan
// — jalur billing IKUT TERTUTUP, karena penangguhan adalah tindakan
// penegakan oleh Master (sengketa, penyalahgunaan, dst.), bukan
// sekadar keterlambatan bayar; jalan keluarnya adalah menghubungi
// Master lewat tiket, bukan membayar sendiri. Perbedaan ini
// disengaja sejak Fase 3 dan didokumentasikan di PENJELASAN_KODE.
var jalurBebasSuspend = []string{"/auth/me", "/tiket"}

func jalurBebas(j string, daftar []string) bool {
	for _, p := range daftar {
		if j == "/api/v1"+p || strings.HasPrefix(j, "/api/v1"+p) {
			return true
		}
	}
	return false
}

// SubscriptionGuard mengunci API tenant bila langganan perusahaan
// kedaluwarsa atau perusahaan disuspend Master: respons 402 dengan
// kode mesin (LANGGANAN_BERAKHIR / PERUSAHAAN_DISUSP) agar frontend
// dapat menampilkan layar kunci yang tepat. Allowlist-nya BERBEDA
// per status (lihat jalurBebasSuspend): suspend hanya menyisakan
// /auth/me + /tiket/*, sedangkan kedaluwarsa tetap boleh memakai
// /billing/* untuk memperpanjang. Akun Master tidak pernah dikunci
// guard ini (ia tidak punya langganan). Checker nil → guard
// nonaktif (pemakaian tes lama).
func SubscriptionGuard(check PemeriksaLangganan) gin.HandlerFunc {
	return func(c *gin.Context) {
		u := User(c)
		if check == nil || u == nil || u.IsMaster || u.CompanyID == 0 {
			c.Next()
			return
		}
		j := c.Request.URL.Path
		// Jalur yang bebas untuk SEMUA status terkunci dinilai dulu
		// (profil & tiket) agar layar kunci selalu bisa menyala.
		if jalurBebas(j, jalurBebasSuspend) {
			c.Next()
			return
		}
		status, err := check(u.CompanyID)
		if err != nil {
			// Gagal memeriksa langganan tidak boleh mengunci
			// pengguna secara diam-diam — loloskan; kesalahan
			// tercatat lewat jalur normal lain.
			c.Next()
			return
		}
		switch status {
		case "kedaluwarsa":
			if jalurBebas(j, jalurBebasKedaluwarsa) {
				c.Next()
				return
			}
			c.JSON(http.StatusPaymentRequired, gin.H{
				"error": "Langganan perusahaan Anda telah berakhir — perpanjang langganan untuk melanjutkan menggunakan InvenTrack",
				"code":  "LANGGANAN_BERAKHIR",
			})
			c.Abort()
		case "suspend":
			c.JSON(http.StatusPaymentRequired, gin.H{
				"error": "Perusahaan Anda sedang ditangguhkan oleh pengelola platform — billing ikut tertutup selama penangguhan; hubungi pengelola lewat menu Tiket Pengaduan untuk meminta pengaktifan kembali",
				"code":  "PERUSAHAAN_DISUSP",
			})
			c.Abort()
		default:
			c.Next()
		}
	}
}

// Keamanan memasang header keamanan dasar pada SEMUA respons
// (Ronde Review): nosniff menutup penyelundupan tipe konten pada
// unduhan bukti & halaman cetak; DENY mencegah pembingkaian halaman
// cetak/API oleh situs lain; Referrer-Policy menahan kebocoran URL.
func Keamanan() gin.HandlerFunc {
	return func(c *gin.Context) {
		c.Header("X-Content-Type-Options", "nosniff")
		c.Header("X-Frame-Options", "DENY")
		c.Header("Referrer-Policy", "no-referrer")
		c.Next()
	}
}

// BatasUkuranBody membatasi ukuran total body permintaan (Ronde
// Review): sebelumnya body JSON 30 MB dibaca & diproses utuh dan
// unggahan multipart raksasa tertulis ke cakram sementara sebelum
// ditolak service. Di atas batas → 413 berpesan jelas. Batas 25 MB
// memberi ruang di atas unggahan sah terbesar (dokumen 20 MB +
// balutan multipart).
func BatasUkuranBody(maks int64) gin.HandlerFunc {
	return func(c *gin.Context) {
		if c.Request.ContentLength > maks {
			util.Fail(c.Writer, http.StatusRequestEntityTooLarge,
				"ukuran permintaan melebihi batas maksimum 25 MB")
			c.Abort()
			return
		}
		if c.Request.Body != nil {
			c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, maks)
		}
		c.Next()
	}
}

// WajibJSON menegakkan tipe konten untuk endpoint JSON (temuan
// probe API menyeluruh): ShouldBindJSON Gin mengabaikan Content-Type
// sehingga body JSON berlabel text/plain pun dulu diproses normal —
// klien yang salah konfigurasi tidak pernah tahu. POST/PUT/PATCH
// ber-body kini wajib berlabel application/json; selain itu 415
// berpesan jelas. Pengecualian: unggahan multipart/form-data
// (jalur /evidence dan unggahan branding) — tipe kontennya memang
// bukan JSON dan handlernya memvalidasi berkas sendiri.
func WajibJSON() gin.HandlerFunc {
	return func(c *gin.Context) {
		m := c.Request.Method
		if (m == http.MethodPost || m == http.MethodPut || m == http.MethodPatch) &&
			c.Request.ContentLength != 0 {
			ct := c.GetHeader("Content-Type")
			if !strings.Contains(ct, "application/json") &&
				!strings.HasPrefix(ct, "multipart/form-data") {
				util.Fail(c.Writer, http.StatusUnsupportedMediaType,
					"tipe konten harus application/json")
				c.Abort()
				return
			}
		}
		c.Next()
	}
}

// CORS mengizinkan frontend (origin terkonfigurasi) memanggil API dari browser.
func CORS(origin string) gin.HandlerFunc {
	return func(c *gin.Context) {
		c.Header("Access-Control-Allow-Origin", origin)
		c.Header("Access-Control-Allow-Headers", "Authorization, Content-Type")
		c.Header("Access-Control-Allow-Methods", "GET, POST, PUT, DELETE, OPTIONS")
		if c.Request.Method == http.MethodOptions {
			c.AbortWithStatus(http.StatusNoContent)
			return
		}
		c.Next()
	}
}
