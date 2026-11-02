package handler

// Handler PENGATURAN DINAMIS (Paket Dinamis).
//
// GET  /api/v1/settings — dibaca peran pengelola (Owner, Admin
// Inventaris, Pimpinan; penjagaan di router). Mengembalikan nilai
// efektif semua kunci registri + nilai bawaannya MILIK TENANT
// pemanggil (pengaturan kini per perusahaan — SaaS Fase 1).
// PUT  /api/v1/settings — HANYA Owner (penjagaan di router).
// Body: objek datar {"kunci": "nilai", ...}. Nilai tak sah → 422
// dari validasi SettingsService; perubahan tercatat di log aktivitas.

import (
	"fmt"
	"html"
	"net/http"
	"strings"

	"github.com/gin-gonic/gin"

	"inventrack/backend/internal/middleware"
	"inventrack/backend/internal/service"
	"inventrack/backend/internal/util"
)

// GetSettings: GET /api/v1/settings
func (h *Handler) GetSettings(c *gin.Context) {
	list, err := h.Settings.Untuk(middleware.User(c).CompanyID).Semua()
	if err != nil {
		util.Fail(c.Writer, http.StatusInternalServerError, "gagal membaca pengaturan")
		return
	}
	util.OK(c.Writer, http.StatusOK, list)
}

// UpdateSettings: PUT /api/v1/settings {kunci: nilai, ...}
func (h *Handler) UpdateSettings(c *gin.Context) {
	var in map[string]string
	if err := c.ShouldBindJSON(&in); err != nil {
		util.Fail(c.Writer, http.StatusBadRequest, "body JSON tidak valid — kirim objek {kunci: nilai}")
		return
	}
	if len(in) == 0 {
		util.Fail(c.Writer, http.StatusUnprocessableEntity, "tidak ada pengaturan yang dikirim")
		return
	}
	cl := middleware.User(c)
	berubah, err := h.Settings.Untuk(cl.CompanyID).Ubah(cl, in)
	if err != nil {
		writeServiceError(c, err)
		return
	}
	list, err := h.Settings.Untuk(cl.CompanyID).Semua()
	if err != nil {
		util.Fail(c.Writer, http.StatusInternalServerError, "pengaturan tersimpan tetapi gagal dimuat ulang")
		return
	}
	util.OK(c.Writer, http.StatusOK, map[string]any{
		"pengaturan": list, "berubah": berubah,
	})
}

// kopHTML menyusun blok kop dokumen cetak dari PROFIL ORGANISASI di
// pengaturan (org.*): nama besar, baris kop_teks, lalu alamat · telepon
// · email (hanya bagian yang terisi). Nama organisasi efektif berasal
// dari SettingsService (org.nama tenant → nama perusahaan sendiri →
// bawaan) — TIDAK ADA nama perusahaan yang tertanam di sini: dulu
// cadangan terakhirnya adalah nama perusahaan pertama, sehingga
// tenant lain yang mengosongkan org.nama akan mencetak kop milik
// perusahaan pertama (temuan audit statis 2026-11-02). Cadangan
// terakhir kini nama produk, hanya tercapai bila baris perusahaan
// itu sendiri hilang dari database.
func (h *Handler) kopHTML(companyID int64) string {
	p := service.ProfilOrganisasi{}
	if h.Settings != nil {
		p = h.Settings.Untuk(companyID).ProfilOrganisasi()
	}
	if p.Nama == "" {
		p.Nama = "InvenTrack"
	}
	var b strings.Builder
	b.WriteString(`<div style="text-align:center;border-bottom:3px double #222;padding-bottom:10px;margin-bottom:18px">`)
	fmt.Fprintf(&b, `<div style="font-size:21px;font-weight:bold;letter-spacing:.4px">%s</div>`, html.EscapeString(p.Nama))
	if strings.TrimSpace(p.KopTeks) != "" {
		fmt.Fprintf(&b, `<div style="font-size:13.5px">%s</div>`, html.EscapeString(p.KopTeks))
	}
	var kontak []string
	for _, s := range []string{p.Alamat, p.Telepon, p.Email} {
		if strings.TrimSpace(s) != "" {
			kontak = append(kontak, html.EscapeString(s))
		}
	}
	if len(kontak) > 0 {
		fmt.Fprintf(&b, `<div style="font-size:12px;color:#444">%s</div>`, strings.Join(kontak, " · "))
	}
	b.WriteString(`</div>`)
	return b.String()
}
