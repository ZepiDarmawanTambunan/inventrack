// Package handler menerjemahkan HTTP (Gin) menjadi panggilan service dan
// sebaliknya. Handler TIDAK berisi aturan bisnis dan TIDAK menulis query —
// GORM hanya hidup di repository, aturan bisnis hanya di service.
package handler

import (
	"errors"
	"net/http"
	"strconv"

	"github.com/gin-gonic/gin"

	"inventrack/backend/internal/middleware"
	"inventrack/backend/internal/repository"
	"inventrack/backend/internal/service"
	"inventrack/backend/internal/util"
)

// Handler menampung semua service yang dibutuhkan route.
type Handler struct {
	Auth         *service.AuthService
	Items        *service.ItemService
	DashboardSvc *service.DashboardService
	Logs         *repository.LogRepo
	ItemsRepo    *repository.ItemRepo
	UsersRepo    *repository.UserRepo
	// M2 — siklus aset.
	Evidence     *service.EvidenceService
	Cycle        *service.CycleService
	EvidenceRepo *repository.EvidenceRepo
	UploadDir    string
	// M3 — persetujuan, mutasi, penghapusan, perawatan.
	M3        *service.M3Service
	Approvals *repository.ApprovalRepo
	Vendors   *repository.VendorRepo
	// M4 — opname, laporan, notifikasi, scan, denah, dokumen, master, pengguna.
	M4     *service.M4Service
	Master *service.MasterService
	Notif  *service.NotifService
	// Paket Dinamis — pengaturan yang dapat diubah Super Admin.
	Settings *service.SettingsService
	// RBAC Dinamis — pengelolaan peran & hak akses oleh Super Admin.
	RolesSvc *service.RoleService
}

// Health: pemeriksaan sederhana bahwa server hidup.
func (h *Handler) Health(c *gin.Context) {
	util.OK(c.Writer, http.StatusOK, map[string]string{"status": "ok", "aplikasi": "InvenTrack API"})
}

// Login: POST /api/v1/auth/login {email, kata_sandi} → {token, user}.
func (h *Handler) Login(c *gin.Context) {
	var in struct {
		Email    string `json:"email"`
		Password string `json:"kata_sandi"`
	}
	if err := c.ShouldBindJSON(&in); err != nil {
		util.Fail(c.Writer, http.StatusBadRequest, "body JSON tidak valid")
		return
	}
	res, err := h.Auth.Login(in.Email, in.Password)
	if errors.Is(err, service.ErrKredensial) {
		util.Fail(c.Writer, http.StatusUnauthorized, err.Error())
		return
	}
	if err != nil {
		util.Fail(c.Writer, http.StatusInternalServerError, "kesalahan server")
		return
	}
	util.OK(c.Writer, http.StatusOK, res)
}

// Me: GET /api/v1/auth/me → profil pengguna yang sedang login.
func (h *Handler) Me(c *gin.Context) {
	u, err := h.Auth.Me(middleware.User(c).UserID)
	if err != nil || u == nil {
		util.Fail(c.Writer, http.StatusNotFound, "pengguna tidak ditemukan")
		return
	}
	util.OK(c.Writer, http.StatusOK, u)
}

// ListItems: GET /api/v1/items?kategori=&status=&lokasi=&unit_id=&q=
func (h *Handler) ListItems(c *gin.Context) {
	cl := middleware.User(c)
	q := c.Request.URL.Query()
	f := repository.ItemFilter{
		Category:    q.Get("kategori"),
		Status:      q.Get("status"),
		Location:    q.Get("lokasi"),
		Search:      q.Get("q"),
		ScopeUnitID: middleware.ScopeUnitID(cl),
	}
	if v := q.Get("unit_id"); v != "" {
		if id, err := strconv.ParseInt(v, 10, 64); err == nil {
			f.UnitID = &id
		}
	}
	items, err := h.Items.List(f)
	if err != nil {
		util.Fail(c.Writer, http.StatusInternalServerError, "gagal membaca inventaris")
		return
	}
	util.OK(c.Writer, http.StatusOK, items)
}

// GetItem: GET /api/v1/items/{id}
func (h *Handler) GetItem(c *gin.Context) {
	cl := middleware.User(c)
	id, err := strconv.ParseInt(c.Param("id"), 10, 64)
	if err != nil {
		util.Fail(c.Writer, http.StatusBadRequest, "id tidak valid")
		return
	}
	it, err := h.Items.Get(id, middleware.ScopeUnitID(cl))
	if errors.Is(err, service.ErrDiLuarCakupan) {
		util.Fail(c.Writer, http.StatusForbidden, err.Error())
		return
	}
	if err != nil {
		util.Fail(c.Writer, http.StatusInternalServerError, "gagal membaca barang")
		return
	}
	if it == nil {
		util.Fail(c.Writer, http.StatusNotFound, "barang tidak ditemukan")
		return
	}
	util.OK(c.Writer, http.StatusOK, it)
}

// CreateItem: POST /api/v1/items — tambah barang lama.
func (h *Handler) CreateItem(c *gin.Context) {
	cl := middleware.User(c)
	var in service.CreateItemInput
	if err := c.ShouldBindJSON(&in); err != nil {
		util.Fail(c.Writer, http.StatusBadRequest, "body JSON tidak valid")
		return
	}
	it, err := h.Items.Create(cl, in)
	if err != nil {
		writeServiceError(c, err)
		return
	}
	util.OK(c.Writer, http.StatusCreated, it)
}

// UpdateItem: PUT /api/v1/items/{id} — edit dengan alasan koreksi wajib.
func (h *Handler) UpdateItem(c *gin.Context) {
	cl := middleware.User(c)
	id, err := strconv.ParseInt(c.Param("id"), 10, 64)
	if err != nil {
		util.Fail(c.Writer, http.StatusBadRequest, "id tidak valid")
		return
	}
	var in service.UpdateItemInput
	if err := c.ShouldBindJSON(&in); err != nil {
		util.Fail(c.Writer, http.StatusBadRequest, "body JSON tidak valid")
		return
	}
	it, err := h.Items.Update(cl, id, in)
	if err != nil {
		writeServiceError(c, err)
		return
	}
	if it == nil {
		util.Fail(c.Writer, http.StatusNotFound, "barang tidak ditemukan")
		return
	}
	util.OK(c.Writer, http.StatusOK, it)
}

// writeServiceError memetakan error service ke kode status kontrak API:
// 422 aturan bisnis (gerbang bukti/alasan), 403 di luar cakupan, 500 sisanya.
func writeServiceError(c *gin.Context, err error) {
	var ve service.ErrValidasi
	var te service.ErrTerlarang
	switch {
	case errors.As(err, &ve):
		util.Fail(c.Writer, http.StatusUnprocessableEntity, ve.Msg)
	case errors.As(err, &te):
		// M3: pemisahan tugas & salah jenjang persetujuan → 403 tegas.
		util.Fail(c.Writer, http.StatusForbidden, te.Msg)
	case errors.Is(err, service.ErrDiLuarCakupan):
		util.Fail(c.Writer, http.StatusForbidden, err.Error())
	default:
		util.Fail(c.Writer, http.StatusInternalServerError, "kesalahan server: "+err.Error())
	}
}

// Dashboard: GET /api/v1/dashboard — agregat dihitung dari data.
func (h *Handler) Dashboard(c *gin.Context) {
	cl := middleware.User(c)
	d, err := h.DashboardSvc.Get(middleware.ScopeUnitID(cl))
	if err != nil {
		util.Fail(c.Writer, http.StatusInternalServerError, "gagal menghitung dashboard")
		return
	}
	util.OK(c.Writer, http.StatusOK, d)
}

// ListLogs: GET /api/v1/logs?limit=100 — fondasi audit trail (hanya baca).
func (h *Handler) ListLogs(c *gin.Context) {
	limit := 100
	if v := c.Query("limit"); v != "" {
		if n, err := strconv.Atoi(v); err == nil {
			limit = n
		}
	}
	logs, err := h.Logs.List(limit)
	if err != nil {
		util.Fail(c.Writer, http.StatusInternalServerError, "gagal membaca log")
		return
	}
	util.OK(c.Writer, http.StatusOK, logs)
}

// ListLocations: GET /api/v1/locations — dropdown lokasi (ruangan + gudang).
func (h *Handler) ListLocations(c *gin.Context) {
	locs, err := h.ItemsRepo.ListLocations()
	if err != nil {
		util.Fail(c.Writer, http.StatusInternalServerError, "gagal membaca lokasi")
		return
	}
	util.OK(c.Writer, http.StatusOK, locs)
}

// ListCategories: GET /api/v1/categories
func (h *Handler) ListCategories(c *gin.Context) {
	cats, err := h.ItemsRepo.ListCategories()
	if err != nil {
		util.Fail(c.Writer, http.StatusInternalServerError, "gagal membaca kategori")
		return
	}
	util.OK(c.Writer, http.StatusOK, cats)
}

// ListUnits: GET /api/v1/units
func (h *Handler) ListUnits(c *gin.Context) {
	units, err := h.UsersRepo.ListUnits()
	if err != nil {
		util.Fail(c.Writer, http.StatusInternalServerError, "gagal membaca unit kerja")
		return
	}
	util.OK(c.Writer, http.StatusOK, units)
}
