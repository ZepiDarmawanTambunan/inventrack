package handler

// Handler SaaS Fase 3 — panel Master penuh: perusahaan (daftar,
// detail, suspend/aktifkan, perpanjang manual), akun lintas
// perusahaan, CRUD paket langganan, dan pembayaran platform.
// Semua route di grup ini dijaga RequireMaster di router; akun
// tenant menerima 403 dan tanpa token 401 sebelum tiba di sini.

import (
	"net/http"
	"strconv"

	"github.com/gin-gonic/gin"

	"inventrack/backend/internal/middleware"
	"inventrack/backend/internal/service"
	"inventrack/backend/internal/util"
)

// paginasi membaca parameter halaman & per_halaman dengan bawaan
// dan batas yang wajar (1..100 baris per halaman).
func paginasi(c *gin.Context) (halaman, perHalaman int) {
	halaman = 1
	perHalaman = 20
	if v, err := strconv.Atoi(c.Query("halaman")); err == nil && v > 0 {
		halaman = v
	}
	if v, err := strconv.Atoi(c.Query("per_halaman")); err == nil && v > 0 {
		perHalaman = v
	}
	if perHalaman > 100 {
		perHalaman = 100
	}
	return
}

func idParam(c *gin.Context) (int64, bool) {
	id, err := strconv.ParseInt(c.Param("id"), 10, 64)
	if err != nil || id <= 0 {
		util.Fail(c.Writer, http.StatusBadRequest, "id tidak valid")
		return 0, false
	}
	return id, true
}

// MasterGantiSandi: PUT /api/v1/master/sandi {sandi_saat_ini,
// sandi_baru} — ganti kata sandi akun Master yang sedang masuk.
// Sandi saat ini salah → 401; sandi baru melanggar aturan → 422;
// sukses → 200 {pesan} dan sesi pemanggil tetap hidup.
func (h *Handler) MasterGantiSandi(c *gin.Context) {
	var in struct {
		SandiSaatIni string `json:"sandi_saat_ini"`
		SandiBaru    string `json:"sandi_baru"`
	}
	if err := c.ShouldBindJSON(&in); err != nil {
		util.Fail(c.Writer, http.StatusBadRequest, "body JSON tidak valid")
		return
	}
	if err := h.Admin.GantiSandiMaster(middleware.User(c), in.SandiSaatIni, in.SandiBaru); err != nil {
		writeServiceError(c, err)
		return
	}
	util.OK(c.Writer, http.StatusOK, map[string]string{"pesan": "Kata sandi berhasil diubah."})
}

// MasterListPerusahaan: GET /api/v1/master/perusahaan?q=&status=&halaman=&per_halaman=
func (h *Handler) MasterListPerusahaan(c *gin.Context) {
	halaman, perHalaman := paginasi(c)
	v, err := h.Admin.DaftarPerusahaan(c.Query("q"), c.Query("status"), halaman, perHalaman)
	if err != nil {
		util.Fail(c.Writer, http.StatusInternalServerError, "gagal membaca daftar perusahaan")
		return
	}
	util.OK(c.Writer, http.StatusOK, v)
}

// MasterDetailPerusahaan: GET /api/v1/master/perusahaan/:id
func (h *Handler) MasterDetailPerusahaan(c *gin.Context) {
	id, ok := idParam(c)
	if !ok {
		return
	}
	v, err := h.Admin.DetailPerusahaan(id)
	if err != nil {
		writeServiceError(c, err)
		return
	}
	util.OK(c.Writer, http.StatusOK, v)
}

// MasterSuspendPerusahaan: POST /api/v1/master/perusahaan/:id/suspend {alasan?}
func (h *Handler) MasterSuspendPerusahaan(c *gin.Context) {
	id, ok := idParam(c)
	if !ok {
		return
	}
	var in struct {
		Alasan string `json:"alasan"`
	}
	_ = c.ShouldBindJSON(&in) // body boleh kosong
	comp, err := h.Admin.UbahStatusPerusahaan(middleware.User(c), id, "suspend", in.Alasan)
	if err != nil {
		writeServiceError(c, err)
		return
	}
	util.OK(c.Writer, http.StatusOK, comp)
}

// MasterAktifkanPerusahaan: POST /api/v1/master/perusahaan/:id/aktifkan
func (h *Handler) MasterAktifkanPerusahaan(c *gin.Context) {
	id, ok := idParam(c)
	if !ok {
		return
	}
	comp, err := h.Admin.UbahStatusPerusahaan(middleware.User(c), id, "aktif", "")
	if err != nil {
		writeServiceError(c, err)
		return
	}
	util.OK(c.Writer, http.StatusOK, comp)
}

// MasterPerpanjangPerusahaan: POST /api/v1/master/perusahaan/:id/perpanjang
// {bulan} ATAU {tanggal} + {catatan?} — perpanjangan manual Master.
func (h *Handler) MasterPerpanjangPerusahaan(c *gin.Context) {
	id, ok := idParam(c)
	if !ok {
		return
	}
	var in service.PerpanjangInput
	if err := c.ShouldBindJSON(&in); err != nil {
		util.Fail(c.Writer, http.StatusBadRequest, "body JSON tidak valid")
		return
	}
	v, err := h.Admin.PerpanjangManual(middleware.User(c), id, in)
	if err != nil {
		writeServiceError(c, err)
		return
	}
	util.OK(c.Writer, http.StatusOK, v)
}

// MasterAturLanggananPerusahaan: POST
// /api/v1/master/perusahaan/:id/langganan/atur — Master mengatur
// jangka waktu langganan Owner: tambah hari/bulan, kurangi
// hari/bulan (berpenjaga), atau tetapkan tanggal berakhir
// langsung (termasuk lampau → kunci seketika). Lihat
// PlatformAdminService.AturJangkaWaktu untuk kaidahnya.
func (h *Handler) MasterAturLanggananPerusahaan(c *gin.Context) {
	id, ok := idParam(c)
	if !ok {
		return
	}
	var in service.AturLanggananInput
	if err := c.ShouldBindJSON(&in); err != nil {
		util.Fail(c.Writer, http.StatusBadRequest, "body JSON tidak valid")
		return
	}
	v, err := h.Admin.AturJangkaWaktu(middleware.User(c), id, in)
	if err != nil {
		writeServiceError(c, err)
		return
	}
	util.OK(c.Writer, http.StatusOK, v)
}

// MasterListAkun: GET /api/v1/master/akun?q=&perusahaan_id=&aktif=&halaman=&per_halaman=
func (h *Handler) MasterListAkun(c *gin.Context) {
	halaman, perHalaman := paginasi(c)
	var companyID int64
	if v := c.Query("perusahaan_id"); v != "" {
		id, err := strconv.ParseInt(v, 10, 64)
		if err != nil {
			util.Fail(c.Writer, http.StatusBadRequest, "parameter perusahaan_id harus berupa angka")
			return
		}
		companyID = id
	}
	var aktif *bool
	switch c.Query("aktif") {
	case "true":
		b := true
		aktif = &b
	case "false":
		b := false
		aktif = &b
	case "":
	default:
		util.Fail(c.Writer, http.StatusBadRequest, "parameter aktif harus true atau false")
		return
	}
	v, err := h.Admin.DaftarAkun(c.Query("q"), companyID, aktif, halaman, perHalaman)
	if err != nil {
		util.Fail(c.Writer, http.StatusInternalServerError, "gagal membaca daftar akun")
		return
	}
	util.OK(c.Writer, http.StatusOK, v)
}

// MasterNonaktifkanAkun: POST /api/v1/master/akun/:id/nonaktifkan
func (h *Handler) MasterNonaktifkanAkun(c *gin.Context) {
	id, ok := idParam(c)
	if !ok {
		return
	}
	v, err := h.Admin.SetAktifAkun(middleware.User(c), id, false)
	if err != nil {
		writeServiceError(c, err)
		return
	}
	util.OK(c.Writer, http.StatusOK, v)
}

// MasterAktifkanAkun: POST /api/v1/master/akun/:id/aktifkan
func (h *Handler) MasterAktifkanAkun(c *gin.Context) {
	id, ok := idParam(c)
	if !ok {
		return
	}
	v, err := h.Admin.SetAktifAkun(middleware.User(c), id, true)
	if err != nil {
		writeServiceError(c, err)
		return
	}
	util.OK(c.Writer, http.StatusOK, v)
}

// MasterListPaket: GET /api/v1/master/paket — SEMUA paket termasuk
// yang nonaktif (panel Master mengelola katalog penuh; halaman
// Langganan tenant hanya membaca yang aktif lewat /billing/paket).
func (h *Handler) MasterListPaket(c *gin.Context) {
	plans, err := h.Saas.Repo.ListPlans()
	if err != nil {
		util.Fail(c.Writer, http.StatusInternalServerError, "gagal membaca paket langganan")
		return
	}
	util.OK(c.Writer, http.StatusOK, plans)
}

// MasterCreatePaket: POST /api/v1/master/paket
func (h *Handler) MasterCreatePaket(c *gin.Context) {
	var in service.PaketInput
	if err := c.ShouldBindJSON(&in); err != nil {
		util.Fail(c.Writer, http.StatusBadRequest, "body JSON tidak valid")
		return
	}
	p, err := h.Admin.BuatPaket(in)
	if err != nil {
		writeServiceError(c, err)
		return
	}
	util.OK(c.Writer, http.StatusCreated, p)
}

// MasterUpdatePaket: PUT /api/v1/master/paket/:id (parsial + sakelar aktif)
func (h *Handler) MasterUpdatePaket(c *gin.Context) {
	id, ok := idParam(c)
	if !ok {
		return
	}
	var in service.PaketUbahInput
	if err := c.ShouldBindJSON(&in); err != nil {
		util.Fail(c.Writer, http.StatusBadRequest, "body JSON tidak valid")
		return
	}
	p, err := h.Admin.UbahPaket(id, in)
	if err != nil {
		writeServiceError(c, err)
		return
	}
	util.OK(c.Writer, http.StatusOK, p)
}

// MasterDeletePaket: DELETE /api/v1/master/paket/:id — paket
// bersejarah ditolak 422 oleh service (nonaktifkan saja).
func (h *Handler) MasterDeletePaket(c *gin.Context) {
	id, ok := idParam(c)
	if !ok {
		return
	}
	if err := h.Admin.HapusPaket(id); err != nil {
		writeServiceError(c, err)
		return
	}
	util.OK(c.Writer, http.StatusOK, map[string]string{"status": "paket terhapus"})
}

// MasterListPembayaran: GET /api/v1/master/pembayaran?status=&halaman=&per_halaman=
func (h *Handler) MasterListPembayaran(c *gin.Context) {
	halaman, perHalaman := paginasi(c)
	v, err := h.Admin.DaftarPembayaran(c.Query("status"), halaman, perHalaman)
	if err != nil {
		writeServiceError(c, err)
		return
	}
	util.OK(c.Writer, http.StatusOK, v)
}
