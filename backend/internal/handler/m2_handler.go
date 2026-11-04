package handler

// Handler M2: unggahan bukti, penerimaan (GR) & stok, pelabelan, BAST
// (termasuk halaman cetak HTML), dan peminjaman.
// Sama seperti handler M1: hanya menerjemahkan HTTP ⇄ service.

import (
	"errors"
	"fmt"
	"html"
	"net/http"
	"os"
	"path/filepath"
	"strconv"

	"github.com/gin-gonic/gin"

	"inventrack/backend/internal/middleware"
	"inventrack/backend/internal/service"
	"inventrack/backend/internal/util"
)

// UploadEvidence: POST /api/v1/evidence (multipart/form-data)
// Field berkas: "berkas". Field teks: ref_tipe, ref_id, jenis, kode_aset, catatan.
// Urutan pakai yang wajar: unggah bukti DULU, baru buat transaksinya
// (GR/BAST/pengembalian memeriksa bukti itu sebagai gerbang di service).
func (h *Handler) UploadEvidence(c *gin.Context) {
	cl := middleware.User(c)
	// Batas baca formulir 22 MB (dokumen maks 20 MB + ruang metadata).
	if err := c.Request.ParseMultipartForm(22 << 20); err != nil {
		var mbe *http.MaxBytesError
		if errors.As(err, &mbe) {
			util.Fail(c.Writer, http.StatusRequestEntityTooLarge,
				"ukuran unggahan melebihi batas maksimum 25 MB")
			return
		}
		util.Fail(c.Writer, http.StatusBadRequest, "formulir multipart tidak valid")
		return
	}
	file, header, err := c.Request.FormFile("berkas")
	if err != nil {
		util.Fail(c.Writer, http.StatusBadRequest, "field berkas wajib ada")
		return
	}
	defer file.Close()
	ev, err := h.Evidence.Upload(cl,
		c.Request.FormValue("ref_tipe"), c.Request.FormValue("ref_id"), c.Request.FormValue("jenis"),
		c.Request.FormValue("kode_aset"), c.Request.FormValue("catatan"),
		file, header.Filename, header.Header.Get("Content-Type"), header.Size)
	if err != nil {
		writeServiceError(c, err)
		return
	}
	util.OK(c.Writer, http.StatusCreated, ev)
}

// ListEvidence: GET /api/v1/evidence?kode_aset=… atau ?ref_tipe=…&ref_id=…
func (h *Handler) ListEvidence(c *gin.Context) {
	q := c.Request.URL.Query()
	var (
		out any
		err error
	)
	if kode := q.Get("kode_aset"); kode != "" {
		out, err = h.EvidenceRepo.ListByAsset(middleware.User(c).CompanyID, kode)
	} else {
		out, err = h.EvidenceRepo.ListByRef(middleware.User(c).CompanyID, q.Get("ref_tipe"), q.Get("ref_id"))
	}
	if err != nil {
		util.Fail(c.Writer, http.StatusInternalServerError, "gagal membaca bukti")
		return
	}
	util.OK(c.Writer, http.StatusOK, out)
}

// DownloadEvidence: GET /api/v1/evidence/{id}/file — unduh berkas bukti asli.
func (h *Handler) DownloadEvidence(c *gin.Context) {
	id, err := strconv.ParseInt(c.Param("id"), 10, 64)
	if err != nil {
		util.Fail(c.Writer, http.StatusBadRequest, "id tidak valid")
		return
	}
	ev, err := h.EvidenceRepo.FindByID(middleware.User(c).CompanyID, id)
	if err != nil || ev == nil {
		util.Fail(c.Writer, http.StatusNotFound, "bukti tidak ditemukan")
		return
	}
	full := filepath.Join(h.UploadDir, ev.FilePath)
	data, err := os.ReadFile(full)
	if err != nil {
		util.Fail(c.Writer, http.StatusNotFound, "berkas bukti tidak ada di penyimpanan")
		return
	}
	c.Writer.Header().Set("Content-Type", ev.ContentType)
	c.Writer.Header().Set("Content-Disposition", "inline; filename="+strconv.Quote(ev.FileName))
	_, _ = c.Writer.Write(data)
}

// ---- Penerimaan (GR) & stok ----

// CreateReceipt: POST /api/v1/goods-receipts
func (h *Handler) CreateReceipt(c *gin.Context) {
	cl := middleware.User(c)
	var in service.CreateReceiptInput
	if err := c.ShouldBindJSON(&in); err != nil {
		util.Fail(c.Writer, http.StatusBadRequest, "body JSON tidak valid")
		return
	}
	g, err := h.Cycle.CreateReceipt(cl, in)
	if err != nil {
		writeServiceError(c, err)
		return
	}
	util.OK(c.Writer, http.StatusCreated, g)
}

// ListReceipts: GET /api/v1/goods-receipts
func (h *Handler) ListReceipts(c *gin.Context) {
	companyID := middleware.User(c).CompanyID
	if halaman, perHalaman, aktif := modeHalaman(c); aktif {
		list, total, err := h.Cycle.GRs.ListHalaman(companyID, perHalaman, offsetHalaman(halaman, perHalaman))
		if err != nil {
			util.Fail(c.Writer, http.StatusInternalServerError, "gagal membaca penerimaan")
			return
		}
		util.OK(c.Writer, http.StatusOK, bungkusHalaman(list, total, halaman, perHalaman))
		return
	}
	list, err := h.Cycle.GRs.List(companyID)
	if err != nil {
		util.Fail(c.Writer, http.StatusInternalServerError, "gagal membaca penerimaan")
		return
	}
	util.OK(c.Writer, http.StatusOK, list)
}

// RegisterReceipt: POST /api/v1/goods-receipts/{id}/register — lanjutkan
// draf registrasi menjadi aset terdaftar (data terbawa dari GR).
func (h *Handler) RegisterReceipt(c *gin.Context) {
	cl := middleware.User(c)
	id, err := strconv.ParseInt(c.Param("id"), 10, 64)
	if err != nil {
		util.Fail(c.Writer, http.StatusBadRequest, "id tidak valid")
		return
	}
	var in service.CreateItemInput
	if err := c.ShouldBindJSON(&in); err != nil {
		util.Fail(c.Writer, http.StatusBadRequest, "body JSON tidak valid")
		return
	}
	it, err := h.Cycle.RegisterFromReceipt(cl, id, in)
	if err != nil {
		writeServiceError(c, err)
		return
	}
	util.OK(c.Writer, http.StatusCreated, it)
}

// ListStocks: GET /api/v1/stocks — stok habis pakai per gudang.
func (h *Handler) ListStocks(c *gin.Context) {
	stocks, err := h.ItemsRepo.ListStocks(middleware.User(c).CompanyID)
	if err != nil {
		util.Fail(c.Writer, http.StatusInternalServerError, "gagal membaca stok")
		return
	}
	util.OK(c.Writer, http.StatusOK, stocks)
}

// ---- Pelabelan ----

// PendingLabels: GET /api/v1/labels/pending
func (h *Handler) PendingLabels(c *gin.Context) {
	cl := middleware.User(c)
	items, err := h.Cycle.PendingLabels(cl.CompanyID, middleware.ScopeUnitID(cl))
	if err != nil {
		util.Fail(c.Writer, http.StatusInternalServerError, "gagal membaca antrean label")
		return
	}
	util.OK(c.Writer, http.StatusOK, items)
}

// LabelData: GET /api/v1/items/{id}/label — data label siap cetak:
// kode aset + payload QR (teks kode aset) + ringkasan barang.
func (h *Handler) LabelData(c *gin.Context) {
	id, err := strconv.ParseInt(c.Param("id"), 10, 64)
	if err != nil {
		util.Fail(c.Writer, http.StatusBadRequest, "id tidak valid")
		return
	}
	it, err := h.Items.Get(middleware.User(c).CompanyID, id, nil)
	if err != nil || it == nil {
		util.Fail(c.Writer, http.StatusNotFound, "barang tidak ditemukan")
		return
	}
	util.OK(c.Writer, http.StatusOK, map[string]any{
		"kode": it.Code, "nama": it.Name, "lokasi": it.LocationName,
		"unit_kerja": it.UnitName, "qr_payload": it.Code,
		"label_teks":      fmt.Sprintf("%s\n%s\n%s", it.Code, it.Name, it.LocationName),
		"label_sementara": it.LabelTemp, "status": it.Status,
	})
}

// VerifyLabel: POST /api/v1/items/{id}/label/verify
func (h *Handler) VerifyLabel(c *gin.Context) {
	cl := middleware.User(c)
	id, err := strconv.ParseInt(c.Param("id"), 10, 64)
	if err != nil {
		util.Fail(c.Writer, http.StatusBadRequest, "id tidak valid")
		return
	}
	it, err := h.Cycle.VerifyLabel(cl, id)
	if err != nil {
		writeServiceError(c, err)
		return
	}
	util.OK(c.Writer, http.StatusOK, it)
}

// TempLabel: POST /api/v1/items/{id}/label/temp {catatan}
func (h *Handler) TempLabel(c *gin.Context) {
	cl := middleware.User(c)
	id, err := strconv.ParseInt(c.Param("id"), 10, 64)
	if err != nil {
		util.Fail(c.Writer, http.StatusBadRequest, "id tidak valid")
		return
	}
	var in struct {
		Note string `json:"catatan"`
	}
	_ = c.ShouldBindJSON(&in)
	it, err := h.Cycle.TempLabel(cl, id, in.Note)
	if err != nil {
		writeServiceError(c, err)
		return
	}
	util.OK(c.Writer, http.StatusOK, it)
}

// ---- BAST ----

// CreateBast: POST /api/v1/basts
func (h *Handler) CreateBast(c *gin.Context) {
	cl := middleware.User(c)
	var in service.CreateBastInput
	if err := c.ShouldBindJSON(&in); err != nil {
		util.Fail(c.Writer, http.StatusBadRequest, "body JSON tidak valid")
		return
	}
	b, err := h.Cycle.CreateBast(cl, in)
	if err != nil {
		writeServiceError(c, err)
		return
	}
	util.OK(c.Writer, http.StatusCreated, b)
}

// ListBasts: GET /api/v1/basts
func (h *Handler) ListBasts(c *gin.Context) {
	companyID := middleware.User(c).CompanyID
	if halaman, perHalaman, aktif := modeHalaman(c); aktif {
		list, total, err := h.Cycle.Basts.ListHalaman(companyID, perHalaman, offsetHalaman(halaman, perHalaman))
		if err != nil {
			util.Fail(c.Writer, http.StatusInternalServerError, "gagal membaca BAST")
			return
		}
		util.OK(c.Writer, http.StatusOK, bungkusHalaman(list, total, halaman, perHalaman))
		return
	}
	list, err := h.Cycle.Basts.List(companyID)
	if err != nil {
		util.Fail(c.Writer, http.StatusInternalServerError, "gagal membaca BAST")
		return
	}
	util.OK(c.Writer, http.StatusOK, list)
}

// PrintBast: GET /api/v1/basts/{id}/print — halaman HTML sederhana siap
// cetak (Ctrl+P) berisi dokumen BAST resmi.
func (h *Handler) PrintBast(c *gin.Context) {
	id, err := strconv.ParseInt(c.Param("id"), 10, 64)
	if err != nil {
		util.Fail(c.Writer, http.StatusBadRequest, "id tidak valid")
		return
	}
	b, err := h.Cycle.Basts.FindByID(middleware.User(c).CompanyID, id)
	if err != nil || b == nil {
		util.Fail(c.Writer, http.StatusNotFound, "BAST tidak ditemukan")
		return
	}
	it, _ := h.ItemsRepo.FindByID(middleware.User(c).CompanyID, b.ItemID)
	namaBarang := ""
	if it != nil {
		namaBarang = it.Name
	}
	c.Writer.Header().Set("Content-Type", "text/html; charset=utf-8")
	fmt.Fprintf(c.Writer, `<!doctype html><html lang="id"><head><meta charset="utf-8">
<title>%s</title><style>body{font-family:Georgia,serif;max-width:720px;margin:40px auto;color:#222}
h1{font-size:20px;text-align:center}table{width:100%%;border-collapse:collapse;margin:16px 0}
td{border:1px solid #999;padding:8px}.ttd{display:flex;justify-content:space-between;margin-top:56px}</style></head>
<body>%s<h1>BERITA ACARA SERAH TERIMA BARANG</h1><p style="text-align:center">Nomor: %s</p>
<table><tr><td>Barang</td><td>%s — %s</td></tr><tr><td>Jenis</td><td>%s</td></tr>
<tr><td>Yang Menyerahkan</td><td>%s</td></tr><tr><td>Yang Menerima</td><td>%s</td></tr>
<tr><td>Tanggal</td><td>%s</td></tr><tr><td>Catatan</td><td>%s</td></tr></table>
<p>Barang diserahkan dalam kondisi sesuai foto kondisi &amp; foto nomor seri yang
terlampir sebagai bukti digital pada sistem InvenTrack (watermark: %s).</p>
<div class="ttd"><div>Yang Menyerahkan,<br><br><br>( %s )</div>
<div>Yang Menerima,<br><br><br>( %s )</div></div></body></html>`,
		html.EscapeString(b.BastNo), h.kopHTML(middleware.User(c).CompanyID),
		html.EscapeString(b.BastNo),
		html.EscapeString(b.ItemCode), html.EscapeString(namaBarang),
		html.EscapeString(b.Kind), html.EscapeString(b.FromParty),
		html.EscapeString(b.ToParty), html.EscapeString(b.BastDate),
		html.EscapeString(b.Note), html.EscapeString(b.ItemCode),
		html.EscapeString(b.FromParty), html.EscapeString(b.ToParty))
}

// ---- Peminjaman ----

// CreateLoan: POST /api/v1/loans
func (h *Handler) CreateLoan(c *gin.Context) {
	cl := middleware.User(c)
	var in service.CreateLoanInput
	if err := c.ShouldBindJSON(&in); err != nil {
		util.Fail(c.Writer, http.StatusBadRequest, "body JSON tidak valid")
		return
	}
	l, err := h.Cycle.CreateLoan(cl, in)
	if err != nil {
		writeServiceError(c, err)
		return
	}
	util.OK(c.Writer, http.StatusCreated, l)
}

// ListLoans: GET /api/v1/loans
func (h *Handler) ListLoans(c *gin.Context) {
	companyID := middleware.User(c).CompanyID
	if halaman, perHalaman, aktif := modeHalaman(c); aktif {
		list, total, err := h.Cycle.Loans.ListHalaman(companyID, perHalaman, offsetHalaman(halaman, perHalaman))
		if err != nil {
			util.Fail(c.Writer, http.StatusInternalServerError, "gagal membaca peminjaman")
			return
		}
		util.OK(c.Writer, http.StatusOK, bungkusHalaman(list, total, halaman, perHalaman))
		return
	}
	list, err := h.Cycle.Loans.List(companyID)
	if err != nil {
		util.Fail(c.Writer, http.StatusInternalServerError, "gagal membaca peminjaman")
		return
	}
	util.OK(c.Writer, http.StatusOK, list)
}

// GetLoan: GET /api/v1/loans/{id} — detail + bukti sebelum/sesudah.
func (h *Handler) GetLoan(c *gin.Context) {
	id, err := strconv.ParseInt(c.Param("id"), 10, 64)
	if err != nil {
		util.Fail(c.Writer, http.StatusBadRequest, "id tidak valid")
		return
	}
	d, err := h.Cycle.DetailLoan(middleware.User(c).CompanyID, id)
	if err != nil || d == nil {
		util.Fail(c.Writer, http.StatusNotFound, "peminjaman tidak ditemukan")
		return
	}
	util.OK(c.Writer, http.StatusOK, d)
}

// ApproveLoan: POST /api/v1/loans/{id}/approve {setuju: bool, catatan}
// Sejak M3 keputusan berjalan lewat mesin persetujuan generik
// (M3Service.PutuskanPeminjaman): pemisahan tugas & jenjang ditegakkan;
// penolakan wajib menyertakan catatan/alasan.
func (h *Handler) ApproveLoan(c *gin.Context) {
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
	l, err := h.M3.PutuskanPeminjaman(cl, id, *in.Approve, in.Note)
	if err != nil {
		writeServiceError(c, err)
		return
	}
	util.OK(c.Writer, http.StatusOK, l)
}

// CheckoutLoan: POST /api/v1/loans/{id}/checkout — keluarkan barang (foto keluar wajib).
func (h *Handler) CheckoutLoan(c *gin.Context) {
	cl := middleware.User(c)
	id, err := strconv.ParseInt(c.Param("id"), 10, 64)
	if err != nil {
		util.Fail(c.Writer, http.StatusBadRequest, "id tidak valid")
		return
	}
	l, err := h.Cycle.CheckoutLoan(cl, id)
	if err != nil {
		writeServiceError(c, err)
		return
	}
	util.OK(c.Writer, http.StatusOK, l)
}

// ReturnLoan: POST /api/v1/loans/{id}/return — terima kembali (foto masuk wajib).
func (h *Handler) ReturnLoan(c *gin.Context) {
	cl := middleware.User(c)
	id, err := strconv.ParseInt(c.Param("id"), 10, 64)
	if err != nil {
		util.Fail(c.Writer, http.StatusBadRequest, "id tidak valid")
		return
	}
	l, err := h.Cycle.ReturnLoan(cl, id)
	if err != nil {
		writeServiceError(c, err)
		return
	}
	util.OK(c.Writer, http.StatusOK, l)
}
