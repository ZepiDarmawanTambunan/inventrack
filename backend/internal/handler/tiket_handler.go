package handler

// Handler tiket pengaduan (SaaS Fase 4): sisi tenant memakai izin
// katalog menu.tiket / tiket.buat / tiket.balas dan selalu
// tersaring perusahaan aktor; sisi Master dijaga RequireMaster.
// Aturan bisnis & isolasi ditegakkan di TicketService.

import (
	"net/http"
	"strconv"

	"github.com/gin-gonic/gin"

	"inventrack/backend/internal/middleware"
	"inventrack/backend/internal/repository"
	"inventrack/backend/internal/service"
	"inventrack/backend/internal/util"
)

// ---------- Sisi tenant ----------

// ListTiket: GET /api/v1/tiket?status&halaman&per_halaman — tiket
// perusahaan aktor + hitungan per status miliknya.
func (h *Handler) ListTiket(c *gin.Context) {
	halaman, perHalaman := paginasi(c)
	v, err := h.Tiket.DaftarTenant(middleware.User(c), c.Query("status"), halaman, perHalaman)
	if err != nil {
		writeServiceError(c, err)
		return
	}
	util.OK(c.Writer, http.StatusOK, v)
}

// CreateTiket: POST /api/v1/tiket {kategori, prioritas, judul,
// isi} → 201, tiket baru + pesan pertama (isi).
func (h *Handler) CreateTiket(c *gin.Context) {
	var in service.BuatTiketInput
	if err := c.ShouldBindJSON(&in); err != nil {
		util.Fail(c.Writer, http.StatusBadRequest, "body JSON tidak valid")
		return
	}
	t, err := h.Tiket.Buat(middleware.User(c), in)
	if err != nil {
		writeServiceError(c, err)
		return
	}
	util.OK(c.Writer, http.StatusCreated, t)
}

// DetailTiket: GET /api/v1/tiket/:id — detail + utas; tiket
// perusahaan lain → 404.
func (h *Handler) DetailTiket(c *gin.Context) {
	id, err := strconv.ParseInt(c.Param("id"), 10, 64)
	if err != nil {
		util.Fail(c.Writer, http.StatusBadRequest, "id tiket tidak valid")
		return
	}
	v, err := h.Tiket.DetailTenant(middleware.User(c), id)
	if err != nil {
		writeServiceError(c, err)
		return
	}
	util.OK(c.Writer, http.StatusOK, v)
}

// BalasTiket: POST /api/v1/tiket/:id/pesan {isi} — balasan
// perusahaan pada tiketnya sendiri.
func (h *Handler) BalasTiket(c *gin.Context) {
	id, err := strconv.ParseInt(c.Param("id"), 10, 64)
	if err != nil {
		util.Fail(c.Writer, http.StatusBadRequest, "id tiket tidak valid")
		return
	}
	var in struct {
		Isi string `json:"isi"`
	}
	if err := c.ShouldBindJSON(&in); err != nil {
		util.Fail(c.Writer, http.StatusBadRequest, "body JSON tidak valid")
		return
	}
	m, err := h.Tiket.BalasTenant(middleware.User(c), id, in.Isi)
	if err != nil {
		writeServiceError(c, err)
		return
	}
	util.OK(c.Writer, http.StatusCreated, m)
}

// TutupTiket: POST /api/v1/tiket/:id/tutup — perusahaan menutup
// tiketnya yang sudah berstatus selesai.
func (h *Handler) TutupTiket(c *gin.Context) {
	id, err := strconv.ParseInt(c.Param("id"), 10, 64)
	if err != nil {
		util.Fail(c.Writer, http.StatusBadRequest, "id tiket tidak valid")
		return
	}
	t, err := h.Tiket.TutupTenant(middleware.User(c), id)
	if err != nil {
		writeServiceError(c, err)
		return
	}
	util.OK(c.Writer, http.StatusOK, t)
}

// ---------- Sisi Master ----------

// MasterListTiket: GET /api/v1/master/tiket — antrean lintas
// perusahaan (saring status/prioritas, cari judul/perusahaan).
func (h *Handler) MasterListTiket(c *gin.Context) {
	halaman, perHalaman := paginasi(c)
	v, err := h.Tiket.DaftarMaster(repository.TiketFilter{
		Q: c.Query("q"), Status: c.Query("status"), Prioritas: c.Query("prioritas"),
	}, halaman, perHalaman)
	if err != nil {
		writeServiceError(c, err)
		return
	}
	util.OK(c.Writer, http.StatusOK, v)
}

// MasterDetailTiket: GET /api/v1/master/tiket/:id — detail +
// utas + info perusahaan & pembuat.
func (h *Handler) MasterDetailTiket(c *gin.Context) {
	id, err := strconv.ParseInt(c.Param("id"), 10, 64)
	if err != nil {
		util.Fail(c.Writer, http.StatusBadRequest, "id tiket tidak valid")
		return
	}
	v, err := h.Tiket.DetailMaster(id)
	if err != nil {
		writeServiceError(c, err)
		return
	}
	util.OK(c.Writer, http.StatusOK, v)
}

// MasterBalasTiket: POST /api/v1/master/tiket/:id/pesan {isi} —
// balasan Master pada utas tiket perusahaan mana pun.
func (h *Handler) MasterBalasTiket(c *gin.Context) {
	id, err := strconv.ParseInt(c.Param("id"), 10, 64)
	if err != nil {
		util.Fail(c.Writer, http.StatusBadRequest, "id tiket tidak valid")
		return
	}
	var in struct {
		Isi string `json:"isi"`
	}
	if err := c.ShouldBindJSON(&in); err != nil {
		util.Fail(c.Writer, http.StatusBadRequest, "body JSON tidak valid")
		return
	}
	m, err := h.Tiket.BalasMaster(middleware.User(c).UserID, id, in.Isi)
	if err != nil {
		writeServiceError(c, err)
		return
	}
	util.OK(c.Writer, http.StatusCreated, m)
}

// MasterKemajuanTiket: PUT /api/v1/master/tiket/:id/kemajuan
// {status?, progres?} — mengubah kemajuan pengerjaan; service
// menulis pesan sistem + notifikasi perusahaan.
func (h *Handler) MasterKemajuanTiket(c *gin.Context) {
	id, err := strconv.ParseInt(c.Param("id"), 10, 64)
	if err != nil {
		util.Fail(c.Writer, http.StatusBadRequest, "id tiket tidak valid")
		return
	}
	var in service.KemajuanInput
	if err := c.ShouldBindJSON(&in); err != nil {
		util.Fail(c.Writer, http.StatusBadRequest, "body JSON tidak valid")
		return
	}
	t, err := h.Tiket.Kemajuan(id, in)
	if err != nil {
		writeServiceError(c, err)
		return
	}
	util.OK(c.Writer, http.StatusOK, t)
}
