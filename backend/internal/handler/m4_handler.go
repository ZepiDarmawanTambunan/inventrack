package handler

// Handler M4: stock opname (+ cetak BA Opname), laporan resmi
// (KIB/DBR/semesteran/penyusutan + cetaknya), notifikasi & pengaturan
// pemicu, scan QR, denah, dokumen terbit, data master (CRUD
// berpengaman), dan manajemen pengguna Super Admin. Sama seperti
// handler lain: hanya menerjemahkan HTTP ⇄ service.

import (
	"fmt"
	"html"
	"net/http"
	"strconv"
	"strings"

	"github.com/gin-gonic/gin"

	"inventrack/backend/internal/middleware"
	"inventrack/backend/internal/models"
	"inventrack/backend/internal/service"
	"inventrack/backend/internal/util"
)

func parseID(c *gin.Context) (int64, bool) {
	id, err := strconv.ParseInt(c.Param("id"), 10, 64)
	if err != nil {
		util.Fail(c.Writer, http.StatusBadRequest, "id tidak valid")
		return 0, false
	}
	return id, true
}

// ---- Stock Opname ----

// CreateOpname: POST /api/v1/opname — buat sesi Draf + daftar periksa.
func (h *Handler) CreateOpname(c *gin.Context) {
	cl := middleware.User(c)
	var in service.CreateOpnameInput
	if err := c.ShouldBindJSON(&in); err != nil {
		util.Fail(c.Writer, http.StatusBadRequest, "body JSON tidak valid")
		return
	}
	sess, err := h.M4.BuatSesi(cl, in)
	if err != nil {
		writeServiceError(c, err)
		return
	}
	util.OK(c.Writer, http.StatusCreated, sess)
}

// ListOpname: GET /api/v1/opname?status=
func (h *Handler) ListOpname(c *gin.Context) {
	companyID := middleware.User(c).CompanyID
	if halaman, perHalaman, aktif := modeHalaman(c); aktif {
		list, total, err := h.M4.DaftarSesiHalaman(companyID, c.Query("status"), perHalaman, offsetHalaman(halaman, perHalaman))
		if err != nil {
			util.Fail(c.Writer, http.StatusInternalServerError, "gagal membaca sesi opname")
			return
		}
		util.OK(c.Writer, http.StatusOK, bungkusHalaman(list, total, halaman, perHalaman))
		return
	}
	list, err := h.M4.DaftarSesi(companyID, c.Query("status"))
	if err != nil {
		util.Fail(c.Writer, http.StatusInternalServerError, "gagal membaca sesi opname")
		return
	}
	util.OK(c.Writer, http.StatusOK, list)
}

// GetOpname: GET /api/v1/opname/{id} — detail + daftar periksa.
func (h *Handler) GetOpname(c *gin.Context) {
	id, ok := parseID(c)
	if !ok {
		return
	}
	sess, err := h.M4.DetailSesi(middleware.User(c).CompanyID, id)
	if err != nil || sess == nil {
		util.Fail(c.Writer, http.StatusNotFound, "sesi opname tidak ditemukan")
		return
	}
	util.OK(c.Writer, http.StatusOK, sess)
}

// MarkOpname: POST /api/v1/opname/{id}/mark {item_id, hasil, ...}
func (h *Handler) MarkOpname(c *gin.Context) {
	cl := middleware.User(c)
	id, ok := parseID(c)
	if !ok {
		return
	}
	var in service.MarkOpnameInput
	if err := c.ShouldBindJSON(&in); err != nil {
		util.Fail(c.Writer, http.StatusBadRequest, "body JSON tidak valid")
		return
	}
	sess, err := h.M4.TandaiPeriksa(cl, id, in)
	if err != nil {
		writeServiceError(c, err)
		return
	}
	util.OK(c.Writer, http.StatusOK, sess)
}

// FinalizeOpname: POST /api/v1/opname/{id}/finalize — terbitkan BA
// Opname + tindak lanjut selisih lewat mesin persetujuan.
func (h *Handler) FinalizeOpname(c *gin.Context) {
	cl := middleware.User(c)
	id, ok := parseID(c)
	if !ok {
		return
	}
	sess, err := h.M4.FinalisasiSesi(cl, id)
	if err != nil {
		writeServiceError(c, err)
		return
	}
	util.OK(c.Writer, http.StatusOK, sess)
}

// PrintOpnameBA: GET /api/v1/opname/{id}/print — Berita Acara Opname.
func (h *Handler) PrintOpnameBA(c *gin.Context) {
	id, ok := parseID(c)
	if !ok {
		return
	}
	sess, err := h.M4.DetailSesi(middleware.User(c).CompanyID, id)
	if err != nil || sess == nil {
		util.Fail(c.Writer, http.StatusNotFound, "sesi opname tidak ditemukan")
		return
	}
	if sess.BANo == "" {
		util.Fail(c.Writer, http.StatusUnprocessableEntity, "Berita Acara Opname belum terbit — sesi belum difinalisasi")
		return
	}
	var rows strings.Builder
	for i, r := range sess.Items {
		fmt.Fprintf(&rows, "<tr><td>%d</td><td>%s</td><td>%s</td><td>%s</td><td>%s</td><td>%s</td></tr>",
			i+1, html.EscapeString(r.ItemCode), html.EscapeString(r.ItemName),
			html.EscapeString(r.LocationCode), html.EscapeString(r.CheckStatus),
			html.EscapeString(r.CheckedBy))
	}
	c.Writer.Header().Set("Content-Type", "text/html; charset=utf-8")
	fmt.Fprintf(c.Writer, `<!doctype html><html lang="id"><head><meta charset="utf-8">
<title>%s</title><style>body{font-family:Georgia,serif;max-width:820px;margin:40px auto;color:#222}
h1{font-size:20px;text-align:center}table{width:100%%;border-collapse:collapse;margin:16px 0}
td,th{border:1px solid #999;padding:7px;text-align:left;font-size:13px}.ttd{display:flex;justify-content:space-between;margin-top:56px}</style></head>
<body>%s<h1>BERITA ACARA STOCK OPNAME</h1><p style="text-align:center">Nomor: %s (Sesi %s)</p>
<p>Pada tanggal %s telah dilaksanakan stock opname <b>%s</b> dipimpin oleh %s dan
difinalisasi oleh %s pada %s. Hasil: %d barang diperiksa, %d ditemukan, %d tidak ditemukan,
%d selisih kondisi. Selisih ditindaklanjuti sebagai usulan penghapusan melalui
persetujuan berjenjang pada sistem InvenTrack.</p>
<table><tr><th>No</th><th>Kode</th><th>Nama Barang</th><th>Lokasi Tercatat</th><th>Hasil Periksa</th><th>Diperiksa Oleh</th></tr>%s</table>
<div class="ttd"><div>Pemimpin Opname (Auditor),<br><br><br>( %s )</div>
<div>Mengetahui, Admin Inventaris<br><br><br>( ______________________ )</div></div></body></html>`,
		html.EscapeString(sess.BANo), h.kopHTML(middleware.User(c).CompanyID), html.EscapeString(sess.BANo), html.EscapeString(sess.OpnameNo),
		html.EscapeString(sess.AuditDate), html.EscapeString(sess.Title),
		html.EscapeString(sess.LeaderName), html.EscapeString(sess.FinalizedBy), html.EscapeString(sess.FinalizedAt),
		sess.Stats.Total, sess.Stats.Found, sess.Stats.NotFound, sess.Stats.ConditionDiff,
		rows.String(), html.EscapeString(sess.LeaderName))
}

// ---- Laporan resmi ----

// ReportKIB: GET /api/v1/reports/kib?kategori=
func (h *Handler) ReportKIB(c *gin.Context) {
	rep, err := h.M4.LaporanKIB(middleware.User(c), c.Query("kategori"))
	if err != nil {
		util.Fail(c.Writer, http.StatusInternalServerError, "gagal menyusun KIB")
		return
	}
	util.OK(c.Writer, http.StatusOK, rep)
}

// ReportDBR: GET /api/v1/reports/dbr
func (h *Handler) ReportDBR(c *gin.Context) {
	rep, err := h.M4.LaporanDBR(middleware.User(c))
	if err != nil {
		util.Fail(c.Writer, http.StatusInternalServerError, "gagal menyusun DBR")
		return
	}
	util.OK(c.Writer, http.StatusOK, rep)
}

// paramsSemester membaca & memvalidasi parameter tahun/semester
// laporan. Parameter yang HADIR tetapi tak sah ditolak 400 (temuan
// ronde review: dulu tahun=abc/semester=3 diam-diam diganti periode
// berjalan dan tahun=99999 diterima — label periode omong kosong
// dapat tercetak di laporan resmi). Parameter absen → 0 (bawaan
// periode berjalan di service).
func paramsSemester(c *gin.Context) (int, int, bool) {
	tahun, semester := 0, 0
	if v, hadir := c.GetQuery("tahun"); hadir && v != "" {
		n, err := strconv.Atoi(v)
		if err != nil || n < 2000 || n > 2100 {
			util.Fail(c.Writer, http.StatusBadRequest, "parameter tahun harus berupa angka 2000–2100")
			return 0, 0, false
		}
		tahun = n
	}
	if v, hadir := c.GetQuery("semester"); hadir && v != "" {
		n, err := strconv.Atoi(v)
		if err != nil || (n != 1 && n != 2) {
			util.Fail(c.Writer, http.StatusBadRequest, "parameter semester harus 1 atau 2")
			return 0, 0, false
		}
		semester = n
	}
	return tahun, semester, true
}

// ReportSemester: GET /api/v1/reports/semester?tahun=&semester=
func (h *Handler) ReportSemester(c *gin.Context) {
	tahun, semester, ok := paramsSemester(c)
	if !ok {
		return
	}
	rep, err := h.M4.LaporanSemesteran(middleware.User(c), tahun, semester)
	if err != nil {
		util.Fail(c.Writer, http.StatusInternalServerError, "gagal menyusun laporan semesteran")
		return
	}
	util.OK(c.Writer, http.StatusOK, rep)
}

// ReportPenyusutan: GET /api/v1/reports/penyusutan
func (h *Handler) ReportPenyusutan(c *gin.Context) {
	rows, err := h.M4.LaporanPenyusutan(middleware.User(c))
	if err != nil {
		util.Fail(c.Writer, http.StatusInternalServerError, "gagal menyusun rincian penyusutan")
		return
	}
	util.OK(c.Writer, http.StatusOK, rows)
}

// gayaCetak adalah CSS bersama halaman-halaman cetak laporan M4.
const gayaCetak = `body{font-family:Georgia,serif;max-width:900px;margin:40px auto;color:#222}
h1{font-size:20px;text-align:center}h2{font-size:15px;margin:24px 0 6px}
table{width:100%;border-collapse:collapse;margin:10px 0}
td,th{border:1px solid #999;padding:6px 8px;text-align:left;font-size:12.5px}
.r{text-align:right}.meta{text-align:center;color:#444}
@media print{.noprint{display:none}}`

// cetakHeader menulis kepala halaman cetak laporan: kop organisasi
// dari PENGATURAN (org.* — Paket Dinamis), judul laporan, dan baris
// meta nomor dokumen. Dulu nama organisasi menempel sebagai teks tetap
// di sini — kini satu-satunya sumber kop adalah profil organisasi.
func (h *Handler) cetakHeader(c *gin.Context, judul, nomor string) {
	c.Writer.Header().Set("Content-Type", "text/html; charset=utf-8")
	fmt.Fprintf(c.Writer, `<!doctype html><html lang="id"><head><meta charset="utf-8">
<title>%s</title><style>%s</style></head><body>%s<h1>%s</h1><p class="meta">InvenTrack · %s</p>`,
		html.EscapeString(judul), gayaCetak, h.kopHTML(middleware.User(c).CompanyID), html.EscapeString(judul), html.EscapeString(nomor))
}

// PrintKIB: GET /api/v1/reports/kib/print?kategori=
func (h *Handler) PrintKIB(c *gin.Context) {
	rep, err := h.M4.LaporanKIB(middleware.User(c), c.Query("kategori"))
	if err != nil {
		util.Fail(c.Writer, http.StatusInternalServerError, "gagal menyusun KIB")
		return
	}
	h.cetakHeader(c, "KARTU INVENTARIS BARANG (KIB)", "Dicetak dari data inventaris aktif")
	var rows strings.Builder
	for i, it := range rep.Rows {
		fmt.Fprintf(&rows, "<tr><td>%d</td><td>%s</td><td>%s</td><td>%s</td><td>%s</td><td>%d</td><td>%s</td><td class=\"r\">%s</td><td class=\"r\">%s</td><td>%s</td><td>%s</td></tr>",
			i+1, html.EscapeString(it.Code), html.EscapeString(it.Name), html.EscapeString(it.Category),
			html.EscapeString(it.Brand), it.AcquisitionYear, html.EscapeString(it.Source),
			formatRp(it.AcquisitionValue), formatRp(it.BookValue),
			html.EscapeString(it.Condition), html.EscapeString(it.LocationName))
	}
	fmt.Fprintf(c.Writer, `<table><tr><th>No</th><th>Kode</th><th>Nama Barang</th><th>Kategori</th><th>Merk</th><th>Tahun</th><th>Sumber</th><th>Nilai Perolehan</th><th>Nilai Buku</th><th>Kondisi</th><th>Lokasi</th></tr>%s
<tr><td colspan="7"><b>Total (%d barang)</b></td><td class="r"><b>%s</b></td><td class="r"><b>%s</b></td><td colspan="2"></td></tr></table></body></html>`,
		rows.String(), rep.Count, formatRp(rep.TotalAcquisition), formatRp(rep.TotalBook))
}

// PrintDBR: GET /api/v1/reports/dbr/print
func (h *Handler) PrintDBR(c *gin.Context) {
	rep, err := h.M4.LaporanDBR(middleware.User(c))
	if err != nil {
		util.Fail(c.Writer, http.StatusInternalServerError, "gagal menyusun DBR")
		return
	}
	h.cetakHeader(c, "DAFTAR BARANG RUANGAN (DBR)", "Per ruangan beserta penanggung jawabnya")
	for _, room := range rep {
		var rows strings.Builder
		for i, it := range room.Items {
			fmt.Fprintf(&rows, "<tr><td>%d</td><td>%s</td><td>%s</td><td>%s</td><td>%s</td></tr>",
				i+1, html.EscapeString(it.Code), html.EscapeString(it.Name),
				html.EscapeString(it.Category), html.EscapeString(it.Condition))
		}
		fmt.Fprintf(c.Writer, `<h2>%s — %s (%s)</h2><p>Penanggung Jawab: <b>%s</b> · Jumlah: %d barang</p>
<table><tr><th>No</th><th>Kode</th><th>Nama Barang</th><th>Kategori</th><th>Kondisi</th></tr>%s</table>`,
			html.EscapeString(room.Location.Name), html.EscapeString(room.Location.Detail),
			html.EscapeString(room.Location.Unit), html.EscapeString(room.Custodian), room.Count, rows.String())
	}
	fmt.Fprint(c.Writer, "</body></html>")
}

// PrintSemester: GET /api/v1/reports/semester/print?tahun=&semester=
func (h *Handler) PrintSemester(c *gin.Context) {
	tahun, semester, ok := paramsSemester(c)
	if !ok {
		return
	}
	rep, err := h.M4.LaporanSemesteran(middleware.User(c), tahun, semester)
	if err != nil {
		util.Fail(c.Writer, http.StatusInternalServerError, "gagal menyusun laporan semesteran")
		return
	}
	h.cetakHeader(c, "LAPORAN REKAP SEMESTERAN", rep.PeriodLabel)
	var cats strings.Builder
	for _, cat := range rep.ByCategory {
		fmt.Fprintf(&cats, "<tr><td>%s</td><td class=\"r\">%d</td><td class=\"r\">%s</td><td class=\"r\">%s</td></tr>",
			html.EscapeString(cat.Category), cat.Count, formatRp(cat.AcquisitionValue), formatRp(cat.BookValue))
	}
	fmt.Fprintf(c.Writer, `<table><tr><th>Kategori</th><th>Jumlah</th><th>Nilai Perolehan</th><th>Nilai Buku</th></tr>%s
<tr><td><b>Total Aset Aktif</b></td><td class="r"><b>%d</b></td><td colspan="2" class="r"><b>Total nilai buku: %s</b></td></tr></table>
<table><tr><th>Gerak Periode</th><th class="r">Jumlah</th></tr>
<tr><td>Penerimaan barang masuk (GR)</td><td class="r">%d berkas · %d unit diterima baik</td></tr>
<tr><td>Mutasi dieksekusi</td><td class="r">%d batch · %d barang berpindah</td></tr>
<tr><td>Penghapusan (BA terbit)</td><td class="r">%d aset · nilai buku %s</td></tr>
<tr><td>Peminjaman baru</td><td class="r">%d pengajuan</td></tr></table></body></html>`,
		cats.String(), rep.TotalItems, formatRp(rep.TotalBook),
		rep.ReceiptsCount, rep.ReceiptsQty, rep.MutationsCount, rep.MutationsItems,
		rep.DisposalsCount, formatRp(rep.DisposalsValue), rep.LoansCount)
}

// PrintPenyusutan: GET /api/v1/reports/penyusutan/print
func (h *Handler) PrintPenyusutan(c *gin.Context) {
	rows, err := h.M4.LaporanPenyusutan(middleware.User(c))
	if err != nil {
		util.Fail(c.Writer, http.StatusInternalServerError, "gagal menyusun rincian penyusutan")
		return
	}
	h.cetakHeader(c, "RINCIAN PENYUSUTAN PER BARANG", "Metode garis lurus")
	var body strings.Builder
	var totAcq, totAcc, totBook int64
	for i, r := range rows {
		totAcq += r.Acquisition
		totAcc += r.Accumulated
		totBook += r.BookValue
		fmt.Fprintf(&body, "<tr><td>%d</td><td>%s</td><td>%s</td><td>%d</td><td class=\"r\">%s</td><td class=\"r\">%d th</td><td class=\"r\">%s</td><td class=\"r\">%d th</td><td class=\"r\">%s</td><td class=\"r\">%s</td></tr>",
			i+1, html.EscapeString(r.ItemCode), html.EscapeString(r.ItemName), r.Year,
			formatRp(r.Acquisition), r.EconomicLife, formatRp(r.PerYear), r.YearsUsed,
			formatRp(r.Accumulated), formatRp(r.BookValue))
	}
	fmt.Fprintf(c.Writer, `<table><tr><th>No</th><th>Kode</th><th>Nama</th><th>Tahun</th><th>Perolehan</th><th>Umur</th><th>Per Tahun</th><th>Pakai</th><th>Akumulasi</th><th>Nilai Buku</th></tr>%s
<tr><td colspan="4"><b>Total</b></td><td class="r"><b>%s</b></td><td colspan="3"></td><td class="r"><b>%s</b></td><td class="r"><b>%s</b></td></tr></table></body></html>`,
		body.String(), formatRp(totAcq), formatRp(totAcc), formatRp(totBook))
}

// ---- Notifikasi ----

// ListNotifications: GET /api/v1/notifications — outbox milik pemanggil
// (pemicu berkala diperiksa lebih dulu di service).
func (h *Handler) ListNotifications(c *gin.Context) {
	limit, _ := strconv.Atoi(c.Query("limit"))
	list, err := h.Notif.DaftarUntuk(middleware.User(c), limit)
	if err != nil {
		util.Fail(c.Writer, http.StatusInternalServerError, "gagal membaca notifikasi")
		return
	}
	util.OK(c.Writer, http.StatusOK, list)
}

// ReadNotification: POST /api/v1/notifications/{id}/read
func (h *Handler) ReadNotification(c *gin.Context) {
	id, ok := parseID(c)
	if !ok {
		return
	}
	if err := h.Notif.TandaiDibaca(middleware.User(c), id); err != nil {
		writeServiceError(c, err)
		return
	}
	util.OK(c.Writer, http.StatusOK, map[string]string{"status": "Dibaca"})
}

// CheckNotifications: POST /api/v1/notifications/check — paksa periksa pemicu.
func (h *Handler) CheckNotifications(c *gin.Context) {
	if err := h.Notif.PeriksaPemicu(middleware.User(c).CompanyID); err != nil {
		util.Fail(c.Writer, http.StatusInternalServerError, "gagal memeriksa pemicu")
		return
	}
	util.OK(c.Writer, http.StatusOK, map[string]string{"status": "pemicu diperiksa"})
}

// ListNotifSettings: GET /api/v1/notifications/settings
func (h *Handler) ListNotifSettings(c *gin.Context) {
	list, err := h.Notif.DaftarPengaturan(middleware.User(c).CompanyID)
	if err != nil {
		util.Fail(c.Writer, http.StatusInternalServerError, "gagal membaca pengaturan notifikasi")
		return
	}
	util.OK(c.Writer, http.StatusOK, list)
}

// UpdateNotifSetting: PUT /api/v1/notifications/settings {jenis_peristiwa, kanal, aktif}
func (h *Handler) UpdateNotifSetting(c *gin.Context) {
	var in struct {
		EventType string `json:"jenis_peristiwa"`
		Channel   string `json:"kanal"`
		Enabled   bool   `json:"aktif"`
	}
	if err := c.ShouldBindJSON(&in); err != nil {
		util.Fail(c.Writer, http.StatusBadRequest, "body JSON tidak valid")
		return
	}
	set, err := h.Notif.UbahPengaturan(middleware.User(c).CompanyID, in.EventType, in.Channel, in.Enabled)
	if err != nil {
		writeServiceError(c, err)
		return
	}
	util.OK(c.Writer, http.StatusOK, set)
}

// ---- Scan QR & Denah & Dokumen ----

// ScanLookup: GET /api/v1/scan?kode=INV-... — cari barang dari payload
// QR (kode aset) + aksi yang boleh untuk peran pemanggil.
func (h *Handler) ScanLookup(c *gin.Context) {
	res, err := h.M4.ScanLookup(middleware.User(c), c.Query("kode"))
	if err != nil {
		writeServiceError(c, err)
		return
	}
	util.OK(c.Writer, http.StatusOK, res)
}

// ScanReport: POST /api/v1/scan/lapor-rusak {kode, catatan}
func (h *Handler) ScanReport(c *gin.Context) {
	var in struct {
		Code string `json:"kode"`
		Note string `json:"catatan"`
	}
	if err := c.ShouldBindJSON(&in); err != nil {
		util.Fail(c.Writer, http.StatusBadRequest, "body JSON tidak valid")
		return
	}
	it, err := h.M4.LaporRusak(middleware.User(c), in.Code, in.Note)
	if err != nil {
		writeServiceError(c, err)
		return
	}
	util.OK(c.Writer, http.StatusCreated, it)
}

// Floorplan: GET /api/v1/floorplan — hierarki denah + gudang & zona.
func (h *Handler) Floorplan(c *gin.Context) {
	data, err := h.M4.Denah(middleware.User(c))
	if err != nil {
		util.Fail(c.Writer, http.StatusInternalServerError, "gagal menyusun denah")
		return
	}
	util.OK(c.Writer, http.StatusOK, data)
}

// ListDocuments: GET /api/v1/documents — dokumen resmi yang sudah terbit.
func (h *Handler) ListDocuments(c *gin.Context) {
	docs, err := h.M4.DaftarDokumen(middleware.User(c))
	if err != nil {
		util.Fail(c.Writer, http.StatusInternalServerError, "gagal membaca dokumen")
		return
	}
	util.OK(c.Writer, http.StatusOK, docs)
}

// ---- Data Master ----

// MasterOverview: GET /api/v1/master — seluruh data master sekali baca.
func (h *Handler) MasterOverview(c *gin.Context) {
	cats, err := h.ItemsRepo.ListCategories(middleware.User(c).CompanyID)
	if err != nil {
		util.Fail(c.Writer, http.StatusInternalServerError, "gagal membaca data master")
		return
	}
	units, _ := h.UsersRepo.ListUnits(middleware.User(c).CompanyID)
	vendors, _ := h.Vendors.List(middleware.User(c).CompanyID)
	stocks, _ := h.ItemsRepo.ListStocks(middleware.User(c).CompanyID)
	buildings, _ := h.Master.Master.ListBuildings(middleware.User(c).CompanyID)
	floors, _ := h.Master.Master.ListFloors(middleware.User(c).CompanyID)
	rooms, _ := h.Master.Master.ListRooms(middleware.User(c).CompanyID)
	warehouses, _ := h.Master.Master.ListWarehouses(middleware.User(c).CompanyID)
	for i := range warehouses {
		zones, _ := h.Master.Master.ListZones(middleware.User(c).CompanyID, warehouses[i].ID)
		warehouses[i].Zones = zones
	}
	util.OK(c.Writer, http.StatusOK, map[string]any{
		"kategori": cats, "unit_kerja": units, "vendor": vendors, "jenis_stok": stocks,
		"gedung": buildings, "lantai": floors, "ruangan": rooms, "gudang": warehouses,
	})
}

// saveStatus: 201 untuk pembuatan baru (tanpa parameter id),
// 200 untuk perubahan data yang sudah ada.
func saveStatus(c *gin.Context) int {
	if c.Param("id") == "" {
		return http.StatusCreated
	}
	return http.StatusOK
}

// SaveCategory: POST /api/v1/master/categories · PUT /{id}
func (h *Handler) SaveCategory(c *gin.Context) {
	cl := middleware.User(c)
	var in models.Category
	if err := c.ShouldBindJSON(&in); err != nil {
		util.Fail(c.Writer, http.StatusBadRequest, "body JSON tidak valid")
		return
	}
	if idStr := c.Param("id"); idStr != "" {
		id, _ := strconv.ParseInt(idStr, 10, 64)
		in.ID = id
	}
	out, err := h.Master.SimpanKategori(cl, &in)
	if err != nil {
		writeServiceError(c, err)
		return
	}
	util.OK(c.Writer, saveStatus(c), out)
}

// DeleteCategory: DELETE /api/v1/master/categories/{id} (berpengaman).
func (h *Handler) DeleteCategory(c *gin.Context) {
	id, ok := parseID(c)
	if !ok {
		return
	}
	if err := h.Master.HapusKategori(middleware.User(c), id); err != nil {
		writeServiceError(c, err)
		return
	}
	util.OK(c.Writer, http.StatusOK, map[string]string{"status": "terhapus"})
}

// SaveUnit: POST /api/v1/master/units · PUT /{id}
func (h *Handler) SaveUnit(c *gin.Context) {
	cl := middleware.User(c)
	var in models.Unit
	if err := c.ShouldBindJSON(&in); err != nil {
		util.Fail(c.Writer, http.StatusBadRequest, "body JSON tidak valid")
		return
	}
	if idStr := c.Param("id"); idStr != "" {
		id, _ := strconv.ParseInt(idStr, 10, 64)
		in.ID = id
	}
	out, err := h.Master.SimpanUnit(cl, &in)
	if err != nil {
		writeServiceError(c, err)
		return
	}
	util.OK(c.Writer, saveStatus(c), out)
}

// DeleteUnit: DELETE /api/v1/master/units/{id} (berpengaman).
func (h *Handler) DeleteUnit(c *gin.Context) {
	id, ok := parseID(c)
	if !ok {
		return
	}
	if err := h.Master.HapusUnit(middleware.User(c), id); err != nil {
		writeServiceError(c, err)
		return
	}
	util.OK(c.Writer, http.StatusOK, map[string]string{"status": "terhapus"})
}

// SaveVendor: POST /api/v1/master/vendors · PUT /{id}
func (h *Handler) SaveVendor(c *gin.Context) {
	cl := middleware.User(c)
	var in models.Vendor
	if err := c.ShouldBindJSON(&in); err != nil {
		util.Fail(c.Writer, http.StatusBadRequest, "body JSON tidak valid")
		return
	}
	if idStr := c.Param("id"); idStr != "" {
		id, _ := strconv.ParseInt(idStr, 10, 64)
		in.ID = id
	}
	out, err := h.Master.SimpanVendor(cl, &in)
	if err != nil {
		writeServiceError(c, err)
		return
	}
	util.OK(c.Writer, saveStatus(c), out)
}

// DeleteVendor: DELETE /api/v1/master/vendors/{id} (berpengaman).
func (h *Handler) DeleteVendor(c *gin.Context) {
	id, ok := parseID(c)
	if !ok {
		return
	}
	if err := h.Master.HapusVendor(middleware.User(c), id); err != nil {
		writeServiceError(c, err)
		return
	}
	util.OK(c.Writer, http.StatusOK, map[string]string{"status": "terhapus"})
}

// SaveStock: POST /api/v1/master/stocks · PUT /{id}
func (h *Handler) SaveStock(c *gin.Context) {
	cl := middleware.User(c)
	var in struct {
		Code          string `json:"kode"`
		Name          string `json:"nama"`
		Unit          string `json:"satuan"`
		MinQty        int    `json:"minimum"`
		WarehouseCode string `json:"gudang_kode"`
	}
	if err := c.ShouldBindJSON(&in); err != nil {
		util.Fail(c.Writer, http.StatusBadRequest, "body JSON tidak valid")
		return
	}
	st := &models.ConsumableStock{
		Code: in.Code, Name: in.Name, Unit: in.Unit, MinQty: in.MinQty,
		WarehouseCode: in.WarehouseCode,
	}
	if idStr := c.Param("id"); idStr != "" {
		id, _ := strconv.ParseInt(idStr, 10, 64)
		st.ID = id
	}
	out, err := h.Master.SimpanStok(cl, st)
	if err != nil {
		writeServiceError(c, err)
		return
	}
	util.OK(c.Writer, saveStatus(c), out)
}

// DeleteStock: DELETE /api/v1/master/stocks/{id} (berpengaman: qty 0).
func (h *Handler) DeleteStock(c *gin.Context) {
	id, ok := parseID(c)
	if !ok {
		return
	}
	if err := h.Master.HapusStok(middleware.User(c), id); err != nil {
		writeServiceError(c, err)
		return
	}
	util.OK(c.Writer, http.StatusOK, map[string]string{"status": "terhapus"})
}

// SaveBuilding: POST /api/v1/master/buildings · PUT /{id}
func (h *Handler) SaveBuilding(c *gin.Context) {
	cl := middleware.User(c)
	var in models.Building
	if err := c.ShouldBindJSON(&in); err != nil {
		util.Fail(c.Writer, http.StatusBadRequest, "body JSON tidak valid")
		return
	}
	if idStr := c.Param("id"); idStr != "" {
		id, _ := strconv.ParseInt(idStr, 10, 64)
		in.ID = id
	}
	out, err := h.Master.SimpanGedung(cl, &in)
	if err != nil {
		writeServiceError(c, err)
		return
	}
	util.OK(c.Writer, saveStatus(c), out)
}

// DeleteBuilding: DELETE /api/v1/master/buildings/{id} (berpengaman).
func (h *Handler) DeleteBuilding(c *gin.Context) {
	id, ok := parseID(c)
	if !ok {
		return
	}
	if err := h.Master.HapusGedung(middleware.User(c), id); err != nil {
		writeServiceError(c, err)
		return
	}
	util.OK(c.Writer, http.StatusOK, map[string]string{"status": "terhapus"})
}

// SaveFloor: POST /api/v1/master/floors · PUT /{id}
func (h *Handler) SaveFloor(c *gin.Context) {
	cl := middleware.User(c)
	var in models.Floor
	if err := c.ShouldBindJSON(&in); err != nil {
		util.Fail(c.Writer, http.StatusBadRequest, "body JSON tidak valid")
		return
	}
	if idStr := c.Param("id"); idStr != "" {
		id, _ := strconv.ParseInt(idStr, 10, 64)
		in.ID = id
	}
	out, err := h.Master.SimpanLantai(cl, &in)
	if err != nil {
		writeServiceError(c, err)
		return
	}
	util.OK(c.Writer, saveStatus(c), out)
}

// DeleteFloor: DELETE /api/v1/master/floors/{id} (berpengaman).
func (h *Handler) DeleteFloor(c *gin.Context) {
	id, ok := parseID(c)
	if !ok {
		return
	}
	if err := h.Master.HapusLantai(middleware.User(c), id); err != nil {
		writeServiceError(c, err)
		return
	}
	util.OK(c.Writer, http.StatusOK, map[string]string{"status": "terhapus"})
}

// SaveRoom: POST /api/v1/master/rooms · PUT /{id}
func (h *Handler) SaveRoom(c *gin.Context) {
	cl := middleware.User(c)
	var in models.Room
	if err := c.ShouldBindJSON(&in); err != nil {
		util.Fail(c.Writer, http.StatusBadRequest, "body JSON tidak valid")
		return
	}
	if idStr := c.Param("id"); idStr != "" {
		id, _ := strconv.ParseInt(idStr, 10, 64)
		in.ID = id
	}
	out, err := h.Master.SimpanRuangan(cl, &in)
	if err != nil {
		writeServiceError(c, err)
		return
	}
	util.OK(c.Writer, saveStatus(c), out)
}

// DeleteRoom: DELETE /api/v1/master/rooms/{id} (berpengaman: masih berisi).
func (h *Handler) DeleteRoom(c *gin.Context) {
	id, ok := parseID(c)
	if !ok {
		return
	}
	if err := h.Master.HapusRuangan(middleware.User(c), id); err != nil {
		writeServiceError(c, err)
		return
	}
	util.OK(c.Writer, http.StatusOK, map[string]string{"status": "terhapus"})
}

// SaveWarehouse: POST /api/v1/master/warehouses · PUT /{id}
func (h *Handler) SaveWarehouse(c *gin.Context) {
	cl := middleware.User(c)
	var in models.Warehouse
	if err := c.ShouldBindJSON(&in); err != nil {
		util.Fail(c.Writer, http.StatusBadRequest, "body JSON tidak valid")
		return
	}
	if idStr := c.Param("id"); idStr != "" {
		id, _ := strconv.ParseInt(idStr, 10, 64)
		in.ID = id
	}
	out, err := h.Master.SimpanGudang(cl, &in)
	if err != nil {
		writeServiceError(c, err)
		return
	}
	util.OK(c.Writer, saveStatus(c), out)
}

// DeleteWarehouse: DELETE /api/v1/master/warehouses/{id} (berpengaman).
func (h *Handler) DeleteWarehouse(c *gin.Context) {
	id, ok := parseID(c)
	if !ok {
		return
	}
	if err := h.Master.HapusGudang(middleware.User(c), id); err != nil {
		writeServiceError(c, err)
		return
	}
	util.OK(c.Writer, http.StatusOK, map[string]string{"status": "terhapus"})
}

// SaveZone: POST /api/v1/master/zones · PUT /{id}
func (h *Handler) SaveZone(c *gin.Context) {
	cl := middleware.User(c)
	var in models.WarehouseZone
	if err := c.ShouldBindJSON(&in); err != nil {
		util.Fail(c.Writer, http.StatusBadRequest, "body JSON tidak valid")
		return
	}
	if idStr := c.Param("id"); idStr != "" {
		id, _ := strconv.ParseInt(idStr, 10, 64)
		in.ID = id
	}
	out, err := h.Master.SimpanZona(cl, &in)
	if err != nil {
		writeServiceError(c, err)
		return
	}
	util.OK(c.Writer, saveStatus(c), out)
}

// DeleteZone: DELETE /api/v1/master/zones/{id}
func (h *Handler) DeleteZone(c *gin.Context) {
	id, ok := parseID(c)
	if !ok {
		return
	}
	if err := h.Master.HapusZona(middleware.User(c), id); err != nil {
		writeServiceError(c, err)
		return
	}
	util.OK(c.Writer, http.StatusOK, map[string]string{"status": "terhapus"})
}

// ---- Manajemen pengguna (Super Admin) ----

// ListUsers: GET /api/v1/users — seluruh pengguna (Super Admin).
// Dengan parameter halaman/per_halaman (S36) → amplop pagination
// ter-scope perusahaan pemanggil; tanpa parameter, array penuh.
func (h *Handler) ListUsers(c *gin.Context) {
	if halaman, perHalaman, aktif := modeHalaman(c); aktif {
		list, total, err := h.Master.DaftarPenggunaHalaman(middleware.User(c), perHalaman, offsetHalaman(halaman, perHalaman))
		if err != nil {
			util.Fail(c.Writer, http.StatusInternalServerError, "gagal membaca pengguna")
			return
		}
		util.OK(c.Writer, http.StatusOK, bungkusHalaman(list, total, halaman, perHalaman))
		return
	}
	list, err := h.Master.DaftarPengguna(middleware.User(c))
	if err != nil {
		util.Fail(c.Writer, http.StatusInternalServerError, "gagal membaca pengguna")
		return
	}
	util.OK(c.Writer, http.StatusOK, list)
}

// CreateUser: POST /api/v1/users {nama, email, kata_sandi, peran, ...}
func (h *Handler) CreateUser(c *gin.Context) {
	cl := middleware.User(c)
	var in service.CreateUserInput
	if err := c.ShouldBindJSON(&in); err != nil {
		util.Fail(c.Writer, http.StatusBadRequest, "body JSON tidak valid")
		return
	}
	u, err := h.Master.BuatPengguna(cl, in)
	if err != nil {
		writeServiceError(c, err)
		return
	}
	util.OK(c.Writer, http.StatusCreated, u)
}

// UpdateUser: PUT /api/v1/users/{id} — profil, peran, peran tambahan,
// unit, status aktif, kata sandi baru (opsional).
func (h *Handler) UpdateUser(c *gin.Context) {
	cl := middleware.User(c)
	id, ok := parseID(c)
	if !ok {
		return
	}
	var in service.UpdateUserInput
	if err := c.ShouldBindJSON(&in); err != nil {
		util.Fail(c.Writer, http.StatusBadRequest, "body JSON tidak valid")
		return
	}
	u, err := h.Master.UbahPengguna(cl, id, in)
	if err != nil {
		writeServiceError(c, err)
		return
	}
	util.OK(c.Writer, http.StatusOK, u)
}
