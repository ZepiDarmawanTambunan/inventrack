package handler

// Handler SaaS Fase 2: pengaturan platform oleh Master (token
// Midtrans & Google terenkripsi, ter-masking), konfigurasi publik
// untuk browser, billing tenant (status & checkout Snap), dan
// webhook notifikasi Midtrans.

import (
	"errors"
	"io"
	"net/http"

	"github.com/gin-gonic/gin"

	"inventrack/backend/internal/middleware"
	"inventrack/backend/internal/service"
	"inventrack/backend/internal/util"
)

// MasterGetPengaturan: GET /api/v1/master/pengaturan — pengaturan
// platform dalam bentuk AMAN (token ter-masking; teks penuh token
// tidak pernah meninggalkan server).
func (h *Handler) MasterGetPengaturan(c *gin.Context) {
	v, err := h.Platform.UntukMaster()
	if err != nil {
		util.Fail(c.Writer, http.StatusInternalServerError, "gagal membaca pengaturan platform")
		return
	}
	// Fase 4: redirect_uri Google efektif adalah nilai terhitung
	// dari konfigurasi server — tempelkan agar panel menampilkan
	// persis URL yang harus didaftarkan di Google Cloud Console.
	if h.Google != nil {
		v.GoogleRedirectURI = h.Google.Cfg.GoogleRedirectURI()
	}
	util.OK(c.Writer, http.StatusOK, v)
}

// MasterPutPengaturan: PUT /api/v1/master/pengaturan — pembaruan
// parsial (lihat kaidah di PlatformSettingsService.Simpan).
func (h *Handler) MasterPutPengaturan(c *gin.Context) {
	var in service.PengaturanInput
	if err := c.ShouldBindJSON(&in); err != nil {
		util.Fail(c.Writer, http.StatusBadRequest, "body JSON tidak valid")
		return
	}
	v, err := h.Platform.Simpan(in)
	if err != nil {
		writeServiceError(c, err)
		return
	}
	if h.Google != nil {
		v.GoogleRedirectURI = h.Google.Cfg.GoogleRedirectURI()
	}
	util.OK(c.Writer, http.StatusOK, v)
}

// PublicConfig: GET /api/v1/platform/public-config — konfigurasi
// publik untuk pengguna terautentikasi mana pun: client key Snap &
// mode (untuk memuat snap.js) + client id Google. TIDAK memuat
// server key / client secret dalam bentuk apa pun.
func (h *Handler) PublicConfig(c *gin.Context) {
	v, err := h.Platform.UntukPublik()
	if err != nil {
		util.Fail(c.Writer, http.StatusInternalServerError, "gagal membaca konfigurasi platform")
		return
	}
	util.OK(c.Writer, http.StatusOK, v)
}

// BillingStatus: GET /api/v1/billing/status — langganan berjalan +
// riwayat langganan & pembayaran perusahaan aktor sendiri.
func (h *Handler) BillingStatus(c *gin.Context) {
	v, err := h.Billing.Status(middleware.User(c))
	if err != nil {
		writeServiceError(c, err)
		return
	}
	util.OK(c.Writer, http.StatusOK, v)
}

// BillingCheckout: POST /api/v1/billing/checkout {plan_id} —
// membuat payment & token Snap. Keberhasilan pembayaran TIDAK
// ditentukan di sini (itu urusan webhook).
func (h *Handler) BillingCheckout(c *gin.Context) {
	var in struct {
		PlanID int64 `json:"plan_id"`
	}
	if err := c.ShouldBindJSON(&in); err != nil || in.PlanID <= 0 {
		util.Fail(c.Writer, http.StatusBadRequest, "plan_id wajib diisi dengan angka yang sah")
		return
	}
	res, err := h.Billing.Checkout(middleware.User(c), in.PlanID)
	if err != nil {
		writeServiceError(c, err)
		return
	}
	util.OK(c.Writer, http.StatusCreated, res)
}

// MidtransWebhook: POST /api/v1/webhooks/midtrans — notifikasi
// Midtrans (publik, tanpa JWT; keamanannya tanda tangan SHA-512
// dengan server key platform). 200 untuk semua notifikasi sah
// (termasuk yang tidak mengubah apa pun), 403 untuk tanda tangan
// salah / platform belum terkonfigurasi.
func (h *Handler) MidtransWebhook(c *gin.Context) {
	mentah, err := io.ReadAll(io.LimitReader(c.Request.Body, 1<<20))
	if err != nil {
		util.Fail(c.Writer, http.StatusBadRequest, "body tidak terbaca")
		return
	}
	if err := h.Billing.ProsesNotifikasi(mentah); err != nil {
		if errors.Is(err, service.ErrTandaTangan) {
			util.Fail(c.Writer, http.StatusForbidden, "tanda tangan notifikasi tidak sah")
			return
		}
		writeServiceError(c, err)
		return
	}
	util.OK(c.Writer, http.StatusOK, map[string]string{"status": "diterima"})
}
