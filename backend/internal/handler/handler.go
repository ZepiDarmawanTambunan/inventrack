// Package handler menerjemahkan HTTP (Gin) menjadi panggilan service dan
// sebaliknya. Handler TIDAK berisi aturan bisnis dan TIDAK menulis query —
// GORM hanya hidup di repository, aturan bisnis hanya di service.
package handler

import (
	"errors"
	"log/slog"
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
	// Paket Dinamis — pengaturan yang dapat diubah Owner.
	Settings *service.SettingsService
	// RBAC Dinamis — pengelolaan peran & hak akses oleh Owner.
	RolesSvc *service.RoleService
	// SaaS Fase 1 — pendaftaran, langganan, paket, ringkasan Master.
	Saas *service.SaasService
	// SaaS Fase 2 — pengaturan platform terenkripsi & billing Midtrans.
	Platform *service.PlatformSettingsService
	Billing  *service.BillingService
	// SaaS Fase 3 — panel Master penuh (perusahaan, akun, paket,
	// pembayaran lintas perusahaan).
	Admin *service.PlatformAdminService
	// SaaS Fase 4 — Login dengan Google & tiket pengaduan.
	Google *service.GoogleService
	Tiket  *service.TicketService
	// Branding per perusahaan + global (2026-10-31).
	Branding *service.BrandingService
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

// GantiSandiSendiri: PUT /api/v1/auth/sandi {sandi_saat_ini,
// sandi_baru} — ganti kata sandi MANDIRI pengguna yang sedang masuk
// (semua peran tenant; meniru kontrak ganti sandi Master): sandi
// saat ini salah → 401 (sesi tetap sah — frontend memakai fetch
// khusus agar 401 ini tidak memicu sesi-berakhir); aturan sandi
// baru dilanggar → 422; sukses → 200 {pesan}, sesi tetap hidup.
func (h *Handler) GantiSandiSendiri(c *gin.Context) {
	var in struct {
		SandiSaatIni string `json:"sandi_saat_ini"`
		SandiBaru    string `json:"sandi_baru"`
	}
	if err := c.ShouldBindJSON(&in); err != nil {
		util.Fail(c.Writer, http.StatusBadRequest, "body JSON tidak valid")
		return
	}
	if err := h.Auth.GantiSandiSendiri(middleware.User(c).UserID, in.SandiSaatIni, in.SandiBaru); err != nil {
		writeServiceError(c, err)
		return
	}
	util.OK(c.Writer, http.StatusOK, map[string]string{"pesan": "Kata sandi berhasil diubah."})
}

// UbahProfilSendiri: PUT /api/v1/auth/profil {nama} — pengguna
// mengubah nama tampilnya sendiri. Email/peran/unit BUKAN di sini
// (wewenang admin lewat PUT /users/:id). Membalas profil mutakhir
// (bentuk yang sama dengan GET /auth/me).
func (h *Handler) UbahProfilSendiri(c *gin.Context) {
	var in struct {
		Nama string `json:"nama"`
	}
	if err := c.ShouldBindJSON(&in); err != nil {
		util.Fail(c.Writer, http.StatusBadRequest, "body JSON tidak valid")
		return
	}
	u, err := h.Auth.UbahNamaSendiri(middleware.User(c).UserID, in.Nama)
	if err != nil {
		writeServiceError(c, err)
		return
	}
	util.OK(c.Writer, http.StatusOK, u)
}

// ListItems: GET /api/v1/items?kategori=&status=&lokasi=&unit_id=&q=
func (h *Handler) ListItems(c *gin.Context) {
	cl := middleware.User(c)
	q := c.Request.URL.Query()
	f := repository.ItemFilter{
		CompanyID:   cl.CompanyID,
		Category:    q.Get("kategori"),
		Status:      q.Get("status"),
		Location:    q.Get("lokasi"),
		Search:      q.Get("q"),
		ScopeUnitID: middleware.ScopeUnitID(cl),
	}
	if v := q.Get("unit_id"); v != "" {
		id, err := strconv.ParseInt(v, 10, 64)
		if err != nil {
			// Dulu nilai tak-numerik diabaikan diam-diam dan daftar
			// tampil TANPA filter — pengguna mengira filter bekerja
			// (temuan ronde review).
			util.Fail(c.Writer, http.StatusBadRequest, "parameter unit_id harus berupa angka")
			return
		}
		f.UnitID = &id
	}
	// Pagination preventif (S36): hanya bila pemanggil meminta
	// halaman secara eksplisit; tanpa parameter, array penuh
	// seperti semula (dropdown formulir membaca daftar utuh).
	if halaman, perHalaman, aktif := modeHalaman(c); aktif {
		items, total, err := h.Items.ListHalaman(f, perHalaman, offsetHalaman(halaman, perHalaman))
		if err != nil {
			util.Fail(c.Writer, http.StatusInternalServerError, "gagal membaca inventaris")
			return
		}
		util.OK(c.Writer, http.StatusOK, bungkusHalaman(items, total, halaman, perHalaman))
		return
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
	it, err := h.Items.Get(cl.CompanyID, id, middleware.ScopeUnitID(cl))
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
//
// Cabang 500 TIDAK PERNAH menyisipkan teks error mentah ke respons:
// teks itu dapat berisi rincian SQL persis (mis. "Error 1062 …
// Duplicate entry … for key …") yang membocorkan struktur database
// dan tidak dapat dipahami pengguna (temuan ronde review — kategori
// duplikat, stok duplikat, dan checkout paralel semuanya bocor lewat
// sini). Error aslinya dicatat di log server untuk penelusuran.
func writeServiceError(c *gin.Context, err error) {
	var ve service.ErrValidasi
	var te service.ErrTerlarang
	var tk service.ErrTidakKetemu
	var kf *service.ErrKonflik
	var gw *service.ErrGateway
	var tb *service.ErrTidakBerhak
	var ss service.ErrSandiSalah
	switch {
	case errors.As(err, &ss):
		// Ganti sandi Master: sandi saat ini keliru → 401 dengan
		// pesan service (sesi pemanggil tetap sah — bukan token mati).
		util.Fail(c.Writer, http.StatusUnauthorized, ss.Msg)
	case errors.As(err, &gw):
		// Gerbang pembayaran eksternal bermasalah (Fase 2): pesan
		// ramah yang sudah disusun service, tanpa rincian mentah.
		util.Fail(c.Writer, http.StatusBadGateway, gw.Msg)
	case errors.As(err, &tb):
		util.Fail(c.Writer, http.StatusForbidden, tb.Msg)
	case errors.As(err, &kf):
		util.Fail(c.Writer, http.StatusConflict, kf.Msg)
	case errors.As(err, &tk):
		util.Fail(c.Writer, http.StatusNotFound, tk.Msg)
	case errors.As(err, &ve):
		util.Fail(c.Writer, http.StatusUnprocessableEntity, ve.Msg)
	case errors.As(err, &te):
		// M3: pemisahan tugas & salah jenjang persetujuan → 403 tegas.
		util.Fail(c.Writer, http.StatusForbidden, te.Msg)
	case errors.Is(err, service.ErrDiLuarCakupan):
		util.Fail(c.Writer, http.StatusForbidden, err.Error())
	default:
		slog.Error("kesalahan internal saat melayani permintaan",
			"path", c.Request.URL.Path, "error", err)
		util.Fail(c.Writer, http.StatusInternalServerError,
			"kesalahan server — silakan coba lagi; bila terus berlanjut, hubungi admin")
	}
}

// Dashboard: GET /api/v1/dashboard — agregat dihitung dari data.
func (h *Handler) Dashboard(c *gin.Context) {
	cl := middleware.User(c)
	d, err := h.DashboardSvc.Get(cl.CompanyID, middleware.ScopeUnitID(cl))
	if err != nil {
		util.Fail(c.Writer, http.StatusInternalServerError, "gagal menghitung dashboard")
		return
	}
	util.OK(c.Writer, http.StatusOK, d)
}

// ListLogs: GET /api/v1/logs?limit=100 — fondasi audit trail (hanya baca).
// Dengan parameter halaman/per_halaman (S36) → amplop pagination;
// tanpa parameter, perilaku limit lama tidak berubah.
func (h *Handler) ListLogs(c *gin.Context) {
	cl := middleware.User(c)
	if halaman, perHalaman, aktif := modeHalaman(c); aktif {
		logs, total, err := h.Logs.ListHalaman(cl.CompanyID, perHalaman, offsetHalaman(halaman, perHalaman))
		if err != nil {
			util.Fail(c.Writer, http.StatusInternalServerError, "gagal membaca log")
			return
		}
		util.OK(c.Writer, http.StatusOK, bungkusHalaman(logs, total, halaman, perHalaman))
		return
	}
	limit := 100
	if v := c.Query("limit"); v != "" {
		if n, err := strconv.Atoi(v); err == nil {
			limit = n
		}
	}
	logs, err := h.Logs.List(cl.CompanyID, limit)
	if err != nil {
		util.Fail(c.Writer, http.StatusInternalServerError, "gagal membaca log")
		return
	}
	util.OK(c.Writer, http.StatusOK, logs)
}

// ListLocations: GET /api/v1/locations — dropdown lokasi (ruangan + gudang).
func (h *Handler) ListLocations(c *gin.Context) {
	locs, err := h.ItemsRepo.ListLocations(middleware.User(c).CompanyID)
	if err != nil {
		util.Fail(c.Writer, http.StatusInternalServerError, "gagal membaca lokasi")
		return
	}
	util.OK(c.Writer, http.StatusOK, locs)
}

// ListCategories: GET /api/v1/categories
func (h *Handler) ListCategories(c *gin.Context) {
	cats, err := h.ItemsRepo.ListCategories(middleware.User(c).CompanyID)
	if err != nil {
		util.Fail(c.Writer, http.StatusInternalServerError, "gagal membaca kategori")
		return
	}
	util.OK(c.Writer, http.StatusOK, cats)
}

// ListUnits: GET /api/v1/units
func (h *Handler) ListUnits(c *gin.Context) {
	units, err := h.UsersRepo.ListUnits(middleware.User(c).CompanyID)
	if err != nil {
		util.Fail(c.Writer, http.StatusInternalServerError, "gagal membaca unit kerja")
		return
	}
	util.OK(c.Writer, http.StatusOK, units)
}
