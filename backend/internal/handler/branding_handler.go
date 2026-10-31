package handler

// Handler BRANDING (2026-10-31): branding per perusahaan (judul,
// warna primer/sekunder, logo, favicon) + branding global Master.
//
// Peta endpoint:
//   Tenant (grup aplikasi):
//     GET    /pengaturan/branding          (izin settings.view)
//     PUT    /pengaturan/branding          (izin settings.update)
//     POST   /pengaturan/branding/logo     (izin settings.update)
//     DELETE /pengaturan/branding/logo     (izin settings.update)
//     POST   /pengaturan/branding/favicon  (izin settings.update)
//     DELETE /pengaturan/branding/favicon  (izin settings.update)
//     GET    /branding/logo | /branding/favicon — berkas efektif
//            perusahaan pemanggil (perusahaan → global), cukup login.
//   Master (grup /master, RequireMaster):
//     POST/DELETE /master/pengaturan/branding/logo|favicon;
//     nilai teks global lewat GET/PUT /master/pengaturan yang ada.
//   Publik (tanpa token, untuk halaman masuk/daftar):
//     GET /platform/branding/logo | /favicon — berkas global saja.
//
// Berkas disajikan dengan CSP script-src 'none' + sandbox: logo SVG
// dari unggahan pengguna tidak boleh menjadi vektor skrip saat
// dibuka langsung di origin API.

import (
	"mime/multipart"
	"net/http"
	"os"
	"path/filepath"

	"github.com/gin-gonic/gin"

	"inventrack/backend/internal/middleware"
	"inventrack/backend/internal/service"
	"inventrack/backend/internal/util"
)

// GetBrandingPengaturan: GET /api/v1/pengaturan/branding — nilai
// efektif + mentah perusahaan + mentah global untuk formulir.
func (h *Handler) GetBrandingPengaturan(c *gin.Context) {
	v, err := h.Branding.Lihat(middleware.User(c).CompanyID)
	if err != nil {
		util.Fail(c.Writer, http.StatusInternalServerError, "gagal membaca branding")
		return
	}
	util.OK(c.Writer, http.StatusOK, v)
}

// PutBrandingPengaturan: PUT /api/v1/pengaturan/branding — simpan
// judul & warna perusahaan (string kosong = buang nilai perusahaan,
// kembali mewarisi global/bawaan).
func (h *Handler) PutBrandingPengaturan(c *gin.Context) {
	var in service.BrandingInput
	if err := c.ShouldBindJSON(&in); err != nil {
		util.Fail(c.Writer, http.StatusBadRequest, "body JSON tidak valid")
		return
	}
	cl := middleware.User(c)
	if err := h.Branding.SimpanPerusahaan(cl, in); err != nil {
		writeServiceError(c, err)
		return
	}
	v, err := h.Branding.Lihat(cl.CompanyID)
	if err != nil {
		util.Fail(c.Writer, http.StatusInternalServerError, "branding tersimpan tetapi gagal dimuat ulang")
		return
	}
	util.OK(c.Writer, http.StatusOK, v)
}

// terimaUnggahanBranding membaca satu berkas multipart "berkas"
// untuk jalur unggah logo/favicon (tenant maupun Master).
func terimaUnggahanBranding(c *gin.Context) (multipart.File, string, bool) {
	if err := c.Request.ParseMultipartForm(2 << 20); err != nil {
		util.Fail(c.Writer, http.StatusBadRequest, "formulir multipart tidak valid")
		return nil, "", false
	}
	f, header, err := c.Request.FormFile("berkas")
	if err != nil {
		util.Fail(c.Writer, http.StatusBadRequest, "field berkas wajib ada")
		return nil, "", false
	}
	return f, header.Filename, true
}

func (h *Handler) unggahTenant(c *gin.Context, jenis string) {
	f, nama, ok := terimaUnggahanBranding(c)
	if !ok {
		return
	}
	defer func() { _ = f.Close() }()
	cl := middleware.User(c)
	if err := h.Branding.UnggahPerusahaan(cl, jenis, f, nama); err != nil {
		writeServiceError(c, err)
		return
	}
	v, err := h.Branding.Lihat(cl.CompanyID)
	if err != nil {
		util.Fail(c.Writer, http.StatusInternalServerError, "berkas tersimpan tetapi gagal dimuat ulang")
		return
	}
	util.OK(c.Writer, http.StatusOK, v)
}

func (h *Handler) hapusTenant(c *gin.Context, jenis string) {
	cl := middleware.User(c)
	if err := h.Branding.HapusPerusahaan(cl, jenis); err != nil {
		writeServiceError(c, err)
		return
	}
	v, err := h.Branding.Lihat(cl.CompanyID)
	if err != nil {
		util.Fail(c.Writer, http.StatusInternalServerError, "berkas terhapus tetapi gagal dimuat ulang")
		return
	}
	util.OK(c.Writer, http.StatusOK, v)
}

// UploadBrandingLogo: POST /api/v1/pengaturan/branding/logo
func (h *Handler) UploadBrandingLogo(c *gin.Context) { h.unggahTenant(c, "logo") }

// DeleteBrandingLogo: DELETE /api/v1/pengaturan/branding/logo
func (h *Handler) DeleteBrandingLogo(c *gin.Context) { h.hapusTenant(c, "logo") }

// UploadBrandingFavicon: POST /api/v1/pengaturan/branding/favicon
func (h *Handler) UploadBrandingFavicon(c *gin.Context) { h.unggahTenant(c, "favicon") }

// DeleteBrandingFavicon: DELETE /api/v1/pengaturan/branding/favicon
func (h *Handler) DeleteBrandingFavicon(c *gin.Context) { h.hapusTenant(c, "favicon") }

func (h *Handler) unggahMaster(c *gin.Context, jenis string) {
	f, nama, ok := terimaUnggahanBranding(c)
	if !ok {
		return
	}
	defer func() { _ = f.Close() }()
	if err := h.Branding.UnggahGlobal(jenis, f, nama); err != nil {
		writeServiceError(c, err)
		return
	}
	v, err := h.Platform.UntukMaster()
	if err != nil {
		util.Fail(c.Writer, http.StatusInternalServerError, "berkas tersimpan tetapi gagal dimuat ulang")
		return
	}
	util.OK(c.Writer, http.StatusOK, v)
}

func (h *Handler) hapusMaster(c *gin.Context, jenis string) {
	if err := h.Branding.HapusGlobal(jenis); err != nil {
		writeServiceError(c, err)
		return
	}
	v, err := h.Platform.UntukMaster()
	if err != nil {
		util.Fail(c.Writer, http.StatusInternalServerError, "berkas terhapus tetapi gagal dimuat ulang")
		return
	}
	util.OK(c.Writer, http.StatusOK, v)
}

// MasterUploadBrandingLogo: POST /api/v1/master/pengaturan/branding/logo
func (h *Handler) MasterUploadBrandingLogo(c *gin.Context) { h.unggahMaster(c, "logo") }

// MasterDeleteBrandingLogo: DELETE /api/v1/master/pengaturan/branding/logo
func (h *Handler) MasterDeleteBrandingLogo(c *gin.Context) { h.hapusMaster(c, "logo") }

// MasterUploadBrandingFavicon: POST /api/v1/master/pengaturan/branding/favicon
func (h *Handler) MasterUploadBrandingFavicon(c *gin.Context) { h.unggahMaster(c, "favicon") }

// MasterDeleteBrandingFavicon: DELETE /api/v1/master/pengaturan/branding/favicon
func (h *Handler) MasterDeleteBrandingFavicon(c *gin.Context) { h.hapusMaster(c, "favicon") }

// sajikanBerkasBranding menulis berkas branding dari UploadDir
// dengan header aman; path kosong / berkas hilang → 404 anggun.
func (h *Handler) sajikanBerkasBranding(c *gin.Context, rel string) {
	if rel == "" {
		util.Fail(c.Writer, http.StatusNotFound, "berkas branding tidak ada")
		return
	}
	data, err := os.ReadFile(filepath.Join(h.UploadDir, rel))
	if err != nil {
		util.Fail(c.Writer, http.StatusNotFound, "berkas branding tidak ada di penyimpanan")
		return
	}
	c.Writer.Header().Set("Content-Type", service.TipeKontenBerkas(rel))
	c.Writer.Header().Set("Content-Security-Policy", "script-src 'none'; sandbox")
	c.Writer.Header().Set("Cache-Control", "no-cache")
	_, _ = c.Writer.Write(data)
}

// GetBrandingLogo: GET /api/v1/branding/logo — logo efektif
// perusahaan pemanggil (perusahaan → global).
func (h *Handler) GetBrandingLogo(c *gin.Context) {
	rel, err := h.Branding.PathEfektif(middleware.User(c).CompanyID, "logo")
	if err != nil {
		util.Fail(c.Writer, http.StatusInternalServerError, "gagal membaca branding")
		return
	}
	h.sajikanBerkasBranding(c, rel)
}

// GetBrandingFavicon: GET /api/v1/branding/favicon — favicon efektif.
func (h *Handler) GetBrandingFavicon(c *gin.Context) {
	rel, err := h.Branding.PathEfektif(middleware.User(c).CompanyID, "favicon")
	if err != nil {
		util.Fail(c.Writer, http.StatusInternalServerError, "gagal membaca branding")
		return
	}
	h.sajikanBerkasBranding(c, rel)
}

// PublicBrandingLogo: GET /api/v1/platform/branding/logo — logo
// global untuk halaman pra-login (tanpa token).
func (h *Handler) PublicBrandingLogo(c *gin.Context) {
	rel, err := h.Branding.PathGlobal("logo")
	if err != nil {
		util.Fail(c.Writer, http.StatusInternalServerError, "gagal membaca branding")
		return
	}
	h.sajikanBerkasBranding(c, rel)
}

// PublicBrandingFavicon: GET /api/v1/platform/branding/favicon.
func (h *Handler) PublicBrandingFavicon(c *gin.Context) {
	rel, err := h.Branding.PathGlobal("favicon")
	if err != nil {
		util.Fail(c.Writer, http.StatusInternalServerError, "gagal membaca branding")
		return
	}
	h.sajikanBerkasBranding(c, rel)
}
