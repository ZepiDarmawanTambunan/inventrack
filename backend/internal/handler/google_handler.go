package handler

// Handler Login dengan Google (SaaS Fase 4). Kedua endpoint ini
// PUBLIK (tanpa token): browser dinavigasikan ke mari dari tombol
// "Lanjutkan dengan Google", dan SEMUA hasil berupa pengalihan
// 302 ke aplikasi web — tidak pernah JSON:
//   - belum terkonfigurasi → /login?error=google_belum_diatur
//   - dinonaktifkan Master → /login?error=google_nonaktif
//   - state tidak sah      → /login?error=google_state
//   - gagal lain           → /login?error=<kode service>
//   - sukses               → /auth/google/selesai#token=<jwt>

import (
	"net/http"

	"github.com/gin-gonic/gin"

	"inventrack/backend/internal/service"
)

// alihGoogle mengalihkan browser ke aplikasi web (basis
// APP_PUBLIC_URL dari konfigurasi server).
func (h *Handler) alihGoogle(c *gin.Context, tujuan string) {
	c.Redirect(http.StatusFound, h.Google.Cfg.WebOrigin()+tujuan)
}

// NamaCookieStateGoogle adalah cookie pengikat alur OAuth: nonce
// state ditanam di browser yang MEMULAI alur (GoogleStart) dan
// wajib ditunjukkan kembali oleh callback di browser yang sama.
const NamaCookieStateGoogle = "it_gstate"

// GoogleStart: GET /api/v1/auth/google/start — awal alur OAuth.
func (h *Handler) GoogleStart(c *gin.Context) {
	if _, _, ok := h.Google.Terkonfigurasi(); !ok {
		// Saklar Master mati (kredensial tetap tersimpan) dibalas
		// kode tersendiri agar halaman login dapat menjelaskan
		// bahwa ini kebijakan pengelola, bukan belum diatur.
		if h.Google.Dinonaktifkan() {
			h.alihGoogle(c, "/login?error="+service.GoogleErrDimatikan)
			return
		}
		h.alihGoogle(c, "/login?error=google_belum_diatur")
		return
	}
	urlTujuan, nonce, err := h.Google.URLMulai()
	if err != nil {
		h.alihGoogle(c, "/login?error=google_belum_diatur")
		return
	}
	// Tanam nonce sebagai cookie HttpOnly (10 menit, sejajar umur
	// state). SameSite=Lax: cookie ikut terkirim pada navigasi
	// GET tingkat-atas kembali dari Google, tetapi tidak pada
	// permintaan lintas-situs yang disisipkan halaman lain.
	c.SetSameSite(http.SameSiteLaxMode)
	c.SetCookie(NamaCookieStateGoogle, nonce, 600, "/api/v1/auth/google",
		"", false, true)
	c.Redirect(http.StatusFound, urlTujuan)
}

// GoogleCallback: GET /api/v1/auth/google/callback?code&state —
// tujuan pengalihan Google seusai pengguna memilih akun.
func (h *Handler) GoogleCallback(c *gin.Context) {
	// Saklar Master dimatikan di tengah alur: tolak rapi dengan
	// kode yang sama seperti start (bukan 500, bukan sesi).
	if h.Google.Dinonaktifkan() {
		h.alihGoogle(c, "/login?error="+service.GoogleErrDimatikan)
		return
	}
	// Pengguna membatalkan di sisi Google / Google menolak.
	if c.Query("error") != "" || c.Query("code") == "" {
		h.alihGoogle(c, "/login?error="+service.GoogleErrGagal)
		return
	}
	nonceCookie, _ := c.Cookie(NamaCookieStateGoogle)
	// Cookie pengikat sekali pakai: hapus apa pun hasilnya.
	c.SetSameSite(http.SameSiteLaxMode)
	c.SetCookie(NamaCookieStateGoogle, "", -1, "/api/v1/auth/google",
		"", false, true)
	if err := h.Google.VerifikasiState(c.Query("state"), nonceCookie); err != nil {
		h.alihGoogle(c, "/login?error=google_state")
		return
	}
	_, token, kode := h.Google.Selesaikan(c.Request.Context(), c.Query("code"))
	if kode != "" {
		h.alihGoogle(c, "/login?error="+kode)
		return
	}
	// Token di FRAGMENT (#) — tidak dikirim ke server mana pun
	// dan tidak masuk log akses; halaman /auth/google/selesai
	// membacanya dari location.hash lalu membersihkannya.
	h.alihGoogle(c, "/auth/google/selesai#token="+token)
}
