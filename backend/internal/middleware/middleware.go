// Package middleware berisi penjaga gerbang HTTP versi Gin: autentikasi
// JWT, otorisasi peran, aturan read-only Auditor, dan CORS.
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
			util.Fail(c.Writer, http.StatusUnauthorized, "token tidak valid: "+err.Error())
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

// ScopeUnitID mengembalikan cakupan unit yang wajib diterapkan ke query:
// hanya Admin Unit & Pegawai yang dibatasi ke unitnya sendiri;
// peran lain (Super Admin, Admin Inventaris, Pimpinan, Auditor) melihat semua unit.
func ScopeUnitID(c *util.Claims) *int64 {
	if c == nil {
		return nil
	}
	if c.Role == models.RoleAdminUnit || c.Role == models.RolePegawai {
		return c.UnitID
	}
	return nil
}

// RequireRoles membatasi route hanya untuk peran tertentu → selain itu 403.
func RequireRoles(roles ...string) gin.HandlerFunc {
	allowed := map[string]bool{}
	for _, r := range roles {
		allowed[r] = true
	}
	return func(c *gin.Context) {
		u := User(c)
		// Peran gabungan (M4): peran tambahan pengguna di unit kecil
		// juga diakui untuk otorisasi route.
		if u == nil || (!allowed[u.Role] && !allowed[u.ExtraRole]) {
			util.Fail(c.Writer, http.StatusForbidden, "peran Anda tidak berhak melakukan aksi ini")
			c.Abort()
			return
		}
		c.Next()
	}
}

// WriteGuard menolak semua metode tulis (POST/PUT/PATCH/DELETE) untuk Auditor.
// Auditor bersifat read-only di seluruh sistem — ini penegakannya.
// SATU pengecualian yang disengaja (M4): modul Stock Opname memang
// DIPIMPIN Auditor — menulis sesi & hasil periksa opname adalah tugas
// pemeriksaannya, bukan mengubah data master/transaksi. Jalur /opname
// dikecualikan dari guard ini; route-nya sendiri tetap membatasi peran.
func WriteGuard() gin.HandlerFunc {
	return func(c *gin.Context) {
		if c.Request.Method != http.MethodGet && c.Request.Method != http.MethodHead && c.Request.Method != http.MethodOptions {
			if strings.HasPrefix(c.Request.URL.Path, "/api/v1/opname") {
				c.Next()
				return
			}
			// Unggah bukti UNTUK opname (ref_tipe=opname) juga bagian dari
			// memimpin audit — tanpa ini gerbang foto lokasi kosong tidak
			// akan pernah bisa dipenuhi Auditor. Bukti modul lain tetap
			// tertutup bagi Auditor.
			if u := User(c); u != nil && u.Role == models.RoleAuditor &&
				c.Request.Method == http.MethodPost && c.Request.URL.Path == "/api/v1/evidence" {
				if err := c.Request.ParseMultipartForm(32 << 20); err == nil &&
					c.Request.FormValue("ref_tipe") == "opname" {
					c.Next()
					return
				}
			}
			if u := User(c); u != nil && u.Role == models.RoleAuditor {
				util.Fail(c.Writer, http.StatusForbidden, "Auditor hanya dapat membaca data (read-only)")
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
