package handler

// Handler SaaS (Fase 1): pendaftaran perusahaan baru, daftar paket
// langganan untuk tenant, dan ringkasan monitoring Master.

import (
	"net/http"

	"github.com/gin-gonic/gin"

	"inventrack/backend/internal/service"
	"inventrack/backend/internal/util"
)

// RegisterCompany: POST /api/v1/auth/register — publik.
// Membuat perusahaan + Owner + trial 30 hari; membalas token
// (auto-login) seperti login.
func (h *Handler) RegisterCompany(c *gin.Context) {
	var in service.RegisterInput
	if err := c.ShouldBindJSON(&in); err != nil {
		util.Fail(c.Writer, http.StatusBadRequest, "body JSON tidak valid")
		return
	}
	res, err := h.Saas.Register(in)
	if err != nil {
		writeServiceError(c, err)
		return
	}
	util.OK(c.Writer, http.StatusCreated, res)
}

// ListPlans: GET /api/v1/billing/paket — paket aktif yang dijual,
// untuk halaman Langganan (boleh diakses juga saat langganan
// terkunci karena prefix /billing/ ada di allowlist guard).
func (h *Handler) ListPlans(c *gin.Context) {
	plans, err := h.Saas.PaketAktif()
	if err != nil {
		util.Fail(c.Writer, http.StatusInternalServerError, "gagal membaca paket langganan")
		return
	}
	util.OK(c.Writer, http.StatusOK, plans)
}

// MasterSummary: GET /api/v1/master/ringkasan — hitungan monitoring
// platform (khusus akun Master; dijaga RequireMaster di router).
func (h *Handler) MasterSummary(c *gin.Context) {
	r, err := h.Saas.Ringkasan()
	if err != nil {
		util.Fail(c.Writer, http.StatusInternalServerError, "gagal menyusun ringkasan platform")
		return
	}
	util.OK(c.Writer, http.StatusOK, r)
}
