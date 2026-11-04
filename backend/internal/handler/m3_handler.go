package handler

// Handler M3: persetujuan berjenjang (antrean & keputusan), migrasi/
// mutasi massal (+ cetak BA Mutasi), penghapusan aset (+ cetak BA
// Penghapusan), dan perawatan/servis (tiket, pengingat garansi, biaya).
// Sama seperti handler lain: hanya menerjemahkan HTTP ⇄ service —
// seluruh aturan jenjang, pemisahan tugas, dan gerbang bukti di service.

import (
	"fmt"
	"html"
	"net/http"
	"strconv"
	"strings"

	"github.com/gin-gonic/gin"

	"inventrack/backend/internal/middleware"
	"inventrack/backend/internal/repository"
	"inventrack/backend/internal/service"
	"inventrack/backend/internal/util"
)

// formatRp memformat angka menjadi Rupiah untuk dokumen cetak.
// Gayanya DISAMAKAN dengan helper rp() di frontend ("Rp 18.500.000",
// dengan spasi) agar angka yang sama tampil identik di layar dan di
// cetakan — temuan uji browser: UI menulis "Rp 258.950.000" sementara
// cetakan menulis "Rp18.500.000". Fungsi ini satu-satunya titik format
// Rupiah semua templat cetak (handler m3 & m4 satu paket).
func formatRp(n int64) string {
	s := fmt.Sprintf("%d", n)
	neg := strings.HasPrefix(s, "-")
	if neg {
		s = s[1:]
	}
	var parts []string
	for len(s) > 3 {
		parts = append([]string{s[len(s)-3:]}, parts...)
		s = s[:len(s)-3]
	}
	parts = append([]string{s}, parts...)
	out := "Rp " + strings.Join(parts, ".")
	if neg {
		out = "-" + out
	}
	return out
}

// ---- Persetujuan ----

// ListApprovals: GET /api/v1/approvals?status=&jenis= — antrean pengajuan.
func (h *Handler) ListApprovals(c *gin.Context) {
	cl := middleware.User(c)
	f := repository.ApprovalFilter{
		CompanyID: cl.CompanyID,
		Status:    c.Query("status"), Kind: c.Query("jenis"),
	}
	if halaman, perHalaman, aktif := modeHalaman(c); aktif {
		list, total, err := h.Approvals.ListHalaman(f, perHalaman, offsetHalaman(halaman, perHalaman))
		if err != nil {
			util.Fail(c.Writer, http.StatusInternalServerError, "gagal membaca pengajuan")
			return
		}
		util.OK(c.Writer, http.StatusOK, bungkusHalaman(list, total, halaman, perHalaman))
		return
	}
	list, err := h.Approvals.List(f)
	if err != nil {
		util.Fail(c.Writer, http.StatusInternalServerError, "gagal membaca pengajuan")
		return
	}
	util.OK(c.Writer, http.StatusOK, list)
}

// GetApproval: GET /api/v1/approvals/{id} — detail + riwayat keputusan.
func (h *Handler) GetApproval(c *gin.Context) {
	id, err := strconv.ParseInt(c.Param("id"), 10, 64)
	if err != nil {
		util.Fail(c.Writer, http.StatusBadRequest, "id tidak valid")
		return
	}
	a, err := h.M3.Engine.Ambil(middleware.User(c).CompanyID, id)
	if err != nil {
		util.Fail(c.Writer, http.StatusInternalServerError, "gagal membaca pengajuan")
		return
	}
	if a == nil {
		util.Fail(c.Writer, http.StatusNotFound, "pengajuan tidak ditemukan")
		return
	}
	util.OK(c.Writer, http.StatusOK, a)
}

// DecideApproval: POST /api/v1/approvals/{id}/decide {setuju, catatan}
// Keputusan pada jenjang berjalan — pemisahan tugas ditegakkan service:
// pengusul menerima 403 walau perannya Pimpinan/Super Admin.
func (h *Handler) DecideApproval(c *gin.Context) {
	cl := middleware.User(c)
	id, err := strconv.ParseInt(c.Param("id"), 10, 64)
	if err != nil {
		util.Fail(c.Writer, http.StatusBadRequest, "id tidak valid")
		return
	}
	var in struct {
		Approve *bool  `json:"setuju"`
		Note    string `json:"catatan"`
	}
	if err := c.ShouldBindJSON(&in); err != nil {
		util.Fail(c.Writer, http.StatusBadRequest, "body JSON tidak valid")
		return
	}
	// setuju WAJIB eksplisit: bool biasa yang tak terkirim terbaca
	// sebagai false dan diam-diam tercatat sebagai PENOLAKAN
	// (temuan probe API menyeluruh).
	if in.Approve == nil {
		util.Fail(c.Writer, http.StatusBadRequest, "keputusan wajib dikirim: setuju=true untuk menyetujui, setuju=false untuk menolak")
		return
	}
	a, err := h.M3.PutuskanPengajuan(cl, id, *in.Approve, in.Note)
	if err != nil {
		writeServiceError(c, err)
		return
	}
	util.OK(c.Writer, http.StatusOK, a)
}

// ---- Mutasi / Migrasi massal ----

// CreateMutation: POST /api/v1/mutations
func (h *Handler) CreateMutation(c *gin.Context) {
	cl := middleware.User(c)
	var in service.CreateMutationInput
	if err := c.ShouldBindJSON(&in); err != nil {
		util.Fail(c.Writer, http.StatusBadRequest, "body JSON tidak valid")
		return
	}
	m, err := h.M3.BuatMutasi(cl, in)
	if err != nil {
		writeServiceError(c, err)
		return
	}
	util.OK(c.Writer, http.StatusCreated, m)
}

// ListMutations: GET /api/v1/mutations
func (h *Handler) ListMutations(c *gin.Context) {
	companyID := middleware.User(c).CompanyID
	if halaman, perHalaman, aktif := modeHalaman(c); aktif {
		list, total, err := h.M3.DaftarMutasiHalaman(companyID, perHalaman, offsetHalaman(halaman, perHalaman))
		if err != nil {
			util.Fail(c.Writer, http.StatusInternalServerError, "gagal membaca mutasi")
			return
		}
		util.OK(c.Writer, http.StatusOK, bungkusHalaman(list, total, halaman, perHalaman))
		return
	}
	list, err := h.M3.DaftarMutasi(companyID)
	if err != nil {
		util.Fail(c.Writer, http.StatusInternalServerError, "gagal membaca mutasi")
		return
	}
	util.OK(c.Writer, http.StatusOK, list)
}

// GetMutation: GET /api/v1/mutations/{id}
func (h *Handler) GetMutation(c *gin.Context) {
	id, err := strconv.ParseInt(c.Param("id"), 10, 64)
	if err != nil {
		util.Fail(c.Writer, http.StatusBadRequest, "id tidak valid")
		return
	}
	m, err := h.M3.DetailMutasi(middleware.User(c).CompanyID, id)
	if err != nil || m == nil {
		util.Fail(c.Writer, http.StatusNotFound, "batch mutasi tidak ditemukan")
		return
	}
	util.OK(c.Writer, http.StatusOK, m)
}

// ExecuteMutation: POST /api/v1/mutations/{id}/execute — wajib sudah
// disetujui & semua barang berfoto verifikasi penempatan (service).
func (h *Handler) ExecuteMutation(c *gin.Context) {
	cl := middleware.User(c)
	id, err := strconv.ParseInt(c.Param("id"), 10, 64)
	if err != nil {
		util.Fail(c.Writer, http.StatusBadRequest, "id tidak valid")
		return
	}
	m, err := h.M3.EksekusiMutasi(cl, id)
	if err != nil {
		writeServiceError(c, err)
		return
	}
	util.OK(c.Writer, http.StatusOK, m)
}

// PrintMutationBA: GET /api/v1/mutations/{id}/print — Berita Acara Mutasi.
func (h *Handler) PrintMutationBA(c *gin.Context) {
	id, err := strconv.ParseInt(c.Param("id"), 10, 64)
	if err != nil {
		util.Fail(c.Writer, http.StatusBadRequest, "id tidak valid")
		return
	}
	m, err := h.M3.DetailMutasi(middleware.User(c).CompanyID, id)
	if err != nil || m == nil {
		util.Fail(c.Writer, http.StatusNotFound, "batch mutasi tidak ditemukan")
		return
	}
	if m.BastNo == "" {
		util.Fail(c.Writer, http.StatusUnprocessableEntity, "Berita Acara Mutasi belum terbit — batch belum dieksekusi")
		return
	}
	var rows strings.Builder
	for i, r := range m.Items {
		fmt.Fprintf(&rows, "<tr><td>%d</td><td>%s</td><td>%s</td><td>%s</td><td>%s</td></tr>",
			i+1, html.EscapeString(r.ItemCode), html.EscapeString(r.ItemName),
			html.EscapeString(r.FromLocation), html.EscapeString(m.ToLocName))
	}
	c.Writer.Header().Set("Content-Type", "text/html; charset=utf-8")
	fmt.Fprintf(c.Writer, `<!doctype html><html lang="id"><head><meta charset="utf-8">
<title>%s</title><style>body{font-family:Georgia,serif;max-width:760px;margin:40px auto;color:#222}
h1{font-size:20px;text-align:center}table{width:100%%;border-collapse:collapse;margin:16px 0}
td,th{border:1px solid #999;padding:8px;text-align:left}.ttd{display:flex;justify-content:space-between;margin-top:56px}</style></head>
<body>%s<h1>BERITA ACARA MUTASI BARANG</h1><p style="text-align:center">Nomor: %s (Batch %s)</p>
<p>Batch mutasi <b>%s</b> telah dieksekusi pada %s. Seluruh barang di bawah berpindah
ke <b>%s</b>, masing-masing dibuktikan foto verifikasi penempatan pada sistem InvenTrack.</p>
<table><tr><th>No</th><th>Kode</th><th>Nama Barang</th><th>Lokasi Asal (kode)</th><th>Lokasi Tujuan</th></tr>%s</table>
<div class="ttd"><div>Petugas Pelaksana,<br><br><br>( %s )</div>
<div>Mengetahui, Admin Inventaris<br><br><br>( ______________________ )</div></div></body></html>`,
		html.EscapeString(m.BastNo), h.kopHTML(middleware.User(c).CompanyID), html.EscapeString(m.BastNo), html.EscapeString(m.MutationNo),
		html.EscapeString(m.Title), html.EscapeString(m.ExecutedAt), html.EscapeString(m.ToLocName),
		rows.String(), html.EscapeString(m.CreatedBy))
}

// ---- Penghapusan aset ----

// CreateDisposal: POST /api/v1/disposals
func (h *Handler) CreateDisposal(c *gin.Context) {
	cl := middleware.User(c)
	var in service.CreateDisposalInput
	if err := c.ShouldBindJSON(&in); err != nil {
		util.Fail(c.Writer, http.StatusBadRequest, "body JSON tidak valid")
		return
	}
	d, err := h.M3.UsulkanPenghapusan(cl, in)
	if err != nil {
		writeServiceError(c, err)
		return
	}
	util.OK(c.Writer, http.StatusCreated, d)
}

// ListDisposals: GET /api/v1/disposals
func (h *Handler) ListDisposals(c *gin.Context) {
	companyID := middleware.User(c).CompanyID
	if halaman, perHalaman, aktif := modeHalaman(c); aktif {
		list, total, err := h.M3.DaftarPenghapusanHalaman(companyID, perHalaman, offsetHalaman(halaman, perHalaman))
		if err != nil {
			util.Fail(c.Writer, http.StatusInternalServerError, "gagal membaca penghapusan")
			return
		}
		util.OK(c.Writer, http.StatusOK, bungkusHalaman(list, total, halaman, perHalaman))
		return
	}
	list, err := h.M3.DaftarPenghapusan(companyID)
	if err != nil {
		util.Fail(c.Writer, http.StatusInternalServerError, "gagal membaca penghapusan")
		return
	}
	util.OK(c.Writer, http.StatusOK, list)
}

// PrintDisposalBA: GET /api/v1/disposals/{id}/print — Berita Acara Penghapusan.
func (h *Handler) PrintDisposalBA(c *gin.Context) {
	id, err := strconv.ParseInt(c.Param("id"), 10, 64)
	if err != nil {
		util.Fail(c.Writer, http.StatusBadRequest, "id tidak valid")
		return
	}
	disp, err := h.M3.DetailPenghapusan(middleware.User(c).CompanyID, id)
	if err != nil {
		util.Fail(c.Writer, http.StatusInternalServerError, "gagal membaca penghapusan")
		return
	}
	if disp == nil {
		util.Fail(c.Writer, http.StatusNotFound, "usulan penghapusan tidak ditemukan")
		return
	}
	if disp.BANo == "" {
		util.Fail(c.Writer, http.StatusUnprocessableEntity, "Berita Acara Penghapusan belum terbit — persetujuan berjenjang belum selesai")
		return
	}
	c.Writer.Header().Set("Content-Type", "text/html; charset=utf-8")
	fmt.Fprintf(c.Writer, `<!doctype html><html lang="id"><head><meta charset="utf-8">
<title>%s</title><style>body{font-family:Georgia,serif;max-width:720px;margin:40px auto;color:#222}
h1{font-size:20px;text-align:center}table{width:100%%;border-collapse:collapse;margin:16px 0}
td{border:1px solid #999;padding:8px}.ttd{display:flex;justify-content:space-between;margin-top:56px}</style></head>
<body>%s<h1>BERITA ACARA PENGHAPUSAN ASET</h1><p style="text-align:center">Nomor: %s (Usulan %s)</p>
<table><tr><td>Barang</td><td>%s — %s</td></tr><tr><td>Alasan Penghapusan</td><td>%s</td></tr>
<tr><td>Keterangan</td><td>%s</td></tr><tr><td>Nilai Buku saat Penghapusan</td><td>%s</td></tr>
<tr><td>Diusulkan oleh</td><td>%s</td></tr></table>
<p>Aset di atas dinyatakan <b>dihapuskan dari daftar aset aktif</b> setelah melalui
persetujuan berjenjang (Pimpinan → Super Admin) pada sistem InvenTrack. Bukti foto
kondisi terakhir dan — bila diwajibkan oleh alasannya — foto pemusnahan/lelang
terlampir sebagai bukti digital berkode aset %s.</p>
<div class="ttd"><div>Pimpinan / Kepala Unit,<br><br><br>( ______________________ )</div>
<div>Super Admin (Persetujuan Akhir),<br><br><br>( ______________________ )</div></div></body></html>`,
		html.EscapeString(disp.BANo), h.kopHTML(middleware.User(c).CompanyID), html.EscapeString(disp.BANo), html.EscapeString(disp.DisposalNo),
		html.EscapeString(disp.ItemCode), html.EscapeString(disp.ItemName),
		html.EscapeString(disp.Reason), html.EscapeString(disp.Note),
		formatRp(disp.BookValue), html.EscapeString(disp.CreatedBy),
		html.EscapeString(disp.ItemCode))
}

// ---- Perawatan / Servis ----

// ListVendors: GET /api/v1/vendors — vendor perawatan dari Data Master.
func (h *Handler) ListVendors(c *gin.Context) {
	list, err := h.Vendors.List(middleware.User(c).CompanyID)
	if err != nil {
		util.Fail(c.Writer, http.StatusInternalServerError, "gagal membaca vendor")
		return
	}
	util.OK(c.Writer, http.StatusOK, list)
}

// CreateTicket: POST /api/v1/maintenance
func (h *Handler) CreateTicket(c *gin.Context) {
	cl := middleware.User(c)
	var in service.CreateTicketInput
	if err := c.ShouldBindJSON(&in); err != nil {
		util.Fail(c.Writer, http.StatusBadRequest, "body JSON tidak valid")
		return
	}
	t, err := h.M3.BukaTiket(cl, in)
	if err != nil {
		writeServiceError(c, err)
		return
	}
	util.OK(c.Writer, http.StatusCreated, t)
}

// ListTickets: GET /api/v1/maintenance?status=
func (h *Handler) ListTickets(c *gin.Context) {
	companyID := middleware.User(c).CompanyID
	if halaman, perHalaman, aktif := modeHalaman(c); aktif {
		list, total, err := h.M3.DaftarTiketHalaman(companyID, c.Query("status"), perHalaman, offsetHalaman(halaman, perHalaman))
		if err != nil {
			util.Fail(c.Writer, http.StatusInternalServerError, "gagal membaca tiket perawatan")
			return
		}
		util.OK(c.Writer, http.StatusOK, bungkusHalaman(list, total, halaman, perHalaman))
		return
	}
	list, err := h.M3.DaftarTiket(companyID, c.Query("status"))
	if err != nil {
		util.Fail(c.Writer, http.StatusInternalServerError, "gagal membaca tiket perawatan")
		return
	}
	util.OK(c.Writer, http.StatusOK, list)
}

// CloseTicket: POST /api/v1/maintenance/{id}/close {biaya}
func (h *Handler) CloseTicket(c *gin.Context) {
	cl := middleware.User(c)
	id, err := strconv.ParseInt(c.Param("id"), 10, 64)
	if err != nil {
		util.Fail(c.Writer, http.StatusBadRequest, "id tidak valid")
		return
	}
	var in service.CloseTicketInput
	if err := c.ShouldBindJSON(&in); err != nil {
		util.Fail(c.Writer, http.StatusBadRequest, "body JSON tidak valid")
		return
	}
	t, err := h.M3.TutupTiket(cl, id, in)
	if err != nil {
		writeServiceError(c, err)
		return
	}
	util.OK(c.Writer, http.StatusOK, t)
}

// WarrantyAlerts: GET /api/v1/maintenance/warranty — garansi habis /
// mendekati habis 90/30/7 hari.
func (h *Handler) WarrantyAlerts(c *gin.Context) {
	list, err := h.M3.PengingatGaransi(middleware.User(c).CompanyID)
	if err != nil {
		util.Fail(c.Writer, http.StatusInternalServerError, "gagal membaca pengingat garansi")
		return
	}
	util.OK(c.Writer, http.StatusOK, list)
}

// MaintenanceCosts: GET /api/v1/maintenance/costs — total biaya per barang.
func (h *Handler) MaintenanceCosts(c *gin.Context) {
	list, err := h.M3.Maintenance.CostSummary(middleware.User(c).CompanyID)
	if err != nil {
		util.Fail(c.Writer, http.StatusInternalServerError, "gagal membaca ringkasan biaya")
		return
	}
	// Lengkapi nama barang per baris ringkasan.
	for i := range list {
		if it, err := h.ItemsRepo.FindByID(middleware.User(c).CompanyID, list[i].ItemID); err == nil && it != nil {
			list[i].ItemName = it.Name
		}
	}
	util.OK(c.Writer, http.StatusOK, list)
}
