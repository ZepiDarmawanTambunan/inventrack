package service

// Service siklus aset M2: penerimaan barang masuk (GR), pelabelan &
// verifikasi, BAST, dan peminjaman/pengembalian.
//
// Prinsip yang sama dengan M1: semua gerbang bukti & aturan status hidup
// di sini (service), bukan di handler atau UI — supaya API selalu menegakkan
// aturan yang sama untuk web maupun klien lain nantinya.

import (
	"fmt"
	"strings"
	"time"

	"inventrack/backend/internal/models"
	"inventrack/backend/internal/repository"
	"inventrack/backend/internal/util"
)

// CycleService menampung repo yang dibutuhkan modul-modul M2.
type CycleService struct {
	Items    *repository.ItemRepo
	Evidence *repository.EvidenceRepo
	GRs      *repository.GRRepo
	Basts    *repository.BastRepo
	Loans    *repository.LoanRepo
	Logs     *repository.LogRepo
	ItemSvc  *ItemService // untuk mendaftarkan aset dari draf registrasi GR
	// M3: pengajuan peminjaman kini melahirkan pengajuan persetujuan
	// generik lewat mesin jenjang (ApprovalEngine) — lihat CreateLoan.
	Engine *ApprovalEngine
}

func (s *CycleService) log(actor *util.Claims, action, entity, entityID, desc string) {
	_ = s.Logs.Insert(models.ActivityLog{
		CompanyID: actor.CompanyID,
		UserID:    &actor.UserID, UserName: actor.Name, Action: action,
		Entity: entity, EntityID: entityID, Description: desc,
	})
}

// ---------------- Penerimaan Barang Masuk (GR) ----------------

// CreateReceiptInput adalah data penerimaan barang masuk.
// Bukti diunggah LEBIH DULU lewat endpoint evidence dengan
// ref_tipe="goods_receipts" & ref_id = nomor PO (foto_penerimaan &
// surat_jalan wajib; foto_kerusakan wajib bila ada penolakan).
type CreateReceiptInput struct {
	PONo          string `json:"no_po"`
	Sender        string `json:"pengirim"`
	ItemName      string `json:"nama_barang"`
	Category      string `json:"kategori"`
	Kind          string `json:"jenis"` // habis_pakai | aset_baru
	StockCode     string `json:"kode_stok"`
	WarehouseCode string `json:"gudang_kode"`
	QtyOrdered    int    `json:"jumlah_dipesan"`
	QtyReceived   int    `json:"jumlah_diterima"`
	QtyRejected   int    `json:"jumlah_ditolak"`
	Note          string `json:"catatan"`
}

// CreateReceipt mencatat penerimaan dengan gerbang bukti:
// foto penerimaan + surat jalan WAJIB sudah terunggah untuk PO ini;
// foto kerusakan wajib-bersyarat (hanya bila jumlah ditolak > 0).
// Hasilnya bercabang: habis pakai → stok naik tepat sejumlah diterima baik;
// aset baru → GR menjadi DRAF REGISTRASI (lihat RegisterFromReceipt).
// Penerimaan sebagian terjadi bila diterima+ditolak < dipesan:
// status PO "Belum Tuntas" dan sisa dicatat sebagai menyusul.
func (s *CycleService) CreateReceipt(actor *util.Claims, in CreateReceiptInput) (*models.GoodsReceipt, error) {
	if strings.TrimSpace(in.PONo) == "" || strings.TrimSpace(in.ItemName) == "" {
		return nil, ErrValidasi{"nomor PO dan nama barang wajib diisi"}
	}
	if in.Kind != "habis_pakai" && in.Kind != "aset_baru" {
		return nil, ErrValidasi{"jenis penerimaan harus habis_pakai atau aset_baru"}
	}
	// Pesan dipecah per sebab (temuan ronde review: penerimaan serba
	// nol dulu ditolak dengan pesan "melebihi dipesan" yang tidak
	// menjelaskan masalah sebenarnya).
	if in.QtyOrdered <= 0 {
		return nil, ErrValidasi{"jumlah dipesan harus lebih dari 0"}
	}
	if in.QtyReceived < 0 || in.QtyRejected < 0 {
		return nil, ErrValidasi{"jumlah diterima dan ditolak tidak boleh negatif"}
	}
	// Penerimaan serba nol tidak mencatat apa pun — tidak ada barang
	// masuk dan tidak ada penolakan — tetapi dulu tetap tersimpan
	// sebagai dokumen GR yang sah begitu gerbang fotonya terpenuhi
	// (temuan probe API menyeluruh; klaim perbaikan pesan ronde
	// review tidak menutup jalurnya).
	if in.QtyReceived == 0 && in.QtyRejected == 0 {
		return nil, ErrValidasi{"penerimaan kosong — jumlah diterima dan jumlah ditolak tidak boleh sama-sama nol"}
	}
	if in.QtyReceived+in.QtyRejected > in.QtyOrdered {
		return nil, ErrValidasi{"jumlah tidak konsisten: diterima + ditolak tidak boleh melebihi dipesan"}
	}
	// Penjaga over-receipt LINTAS dokumen (temuan uji manual Fase B):
	// pemeriksaan di atas hanya berlaku per dokumen — tanpa penjumlahan
	// kumulatif, nomor PO yang sama dapat diterima penuh berkali-kali dan
	// stok naik berlipat. Jumlah dipesan yang otoritatif adalah dokumen
	// pertama untuk PO ini; sisa dihitung dari akumulasi semua dokumen.
	prevReceived, prevRejected, poOrdered, err := s.GRs.SumByPO(actor.CompanyID, in.PONo)
	if err != nil {
		return nil, err
	}
	if poOrdered == 0 {
		poOrdered = int64(in.QtyOrdered)
	}
	sudahMasuk := prevReceived + prevRejected
	if sudahMasuk+int64(in.QtyReceived+in.QtyRejected) > poOrdered {
		return nil, ErrValidasi{fmt.Sprintf(
			"penerimaan untuk PO %s akan melebihi jumlah dipesan (%d): sudah tercatat %d, sisa tinggal %d",
			in.PONo, poOrdered, sudahMasuk, poOrdered-sudahMasuk)}
	}
	// Gerbang bukti penerimaan.
	if _, err := RequireKind(s.Evidence, actor.CompanyID, "goods_receipts", in.PONo, "foto_penerimaan",
		"foto penerimaan wajib diunggah sebelum mencatat penerimaan"); err != nil {
		return nil, err
	}
	if _, err := RequireKind(s.Evidence, actor.CompanyID, "goods_receipts", in.PONo, "surat_jalan",
		"surat jalan wajib diunggah sebelum mencatat penerimaan"); err != nil {
		return nil, err
	}
	if in.QtyRejected > 0 {
		if _, err := RequireKind(s.Evidence, actor.CompanyID, "goods_receipts", in.PONo, "foto_kerusakan",
			"ada penolakan — foto kerusakan wajib diunggah"); err != nil {
			return nil, err
		}
	}

	grNo, err := s.GRs.NextGRNo(actor.CompanyID, time.Now().Year())
	if err != nil {
		return nil, err
	}
	// Sisa & status PO kini KUMULATIF per nomor PO (bukan per dokumen):
	// penerimaan lanjutan mengurangi sisa yang sama sampai benar-benar tuntas.
	remaining := int(poOrdered - sudahMasuk - int64(in.QtyReceived+in.QtyRejected))
	poStatus := "Tuntas"
	if remaining > 0 {
		poStatus = "Belum Tuntas"
	}
	g := &models.GoodsReceipt{
		CompanyID: actor.CompanyID,
		GRNo:      grNo, PONo: in.PONo, Sender: in.Sender, ItemName: in.ItemName,
		Category: in.Category, Kind: in.Kind, StockCode: in.StockCode,
		WarehouseCode: in.WarehouseCode, QtyOrdered: int(poOrdered),
		QtyReceived: in.QtyReceived, QtyRejected: in.QtyRejected,
		QtyRemaining: remaining, POStatus: poStatus, Note: in.Note,
		CreatedBy: actor.Name,
	}

	if in.Kind == "habis_pakai" {
		stok, err := s.Items.FindStockByCode(actor.CompanyID, in.StockCode)
		if err != nil {
			return nil, err
		}
		if stok == nil {
			return nil, ErrValidasi{"kode stok tidak dikenal: " + in.StockCode}
		}
		if err := s.Items.AddStockQty(actor.CompanyID, in.StockCode, in.QtyReceived); err != nil {
			return nil, err
		}
	}
	id, err := s.GRs.Insert(g, actor.UserID)
	if err != nil {
		return nil, err
	}
	g.ID = id
	s.log(actor, "RECEIPT", "goods_receipts", g.GRNo,
		fmt.Sprintf("Menerima %s (PO %s): dipesan %d, diterima baik %d, ditolak %d — status PO %s",
			in.ItemName, in.PONo, in.QtyOrdered, in.QtyReceived, in.QtyRejected, poStatus))
	return s.GRs.FindByID(actor.CompanyID, id)
}

// RegisterFromReceipt melanjutkan DRAF REGISTRASI: data penerimaan
// (kategori, gudang tujuan, pengirim, nomor PO) terbawa otomatis ke
// pendaftaran aset — petugas tidak mengetik ulang. Nomor GR disimpan di
// aset sebagai gr_ref (benang merah) dan ditampilkan di detail barang.
// Foto keseluruhan memakai foto penerimaan GR; foto nameplate mengikuti
// keadaan seri seperti gerbang M1.
func (s *CycleService) RegisterFromReceipt(actor *util.Claims, grID int64, in CreateItemInput) (*models.Item, error) {
	g, err := s.GRs.FindByID(actor.CompanyID, grID)
	if err != nil {
		return nil, err
	}
	if g == nil {
		return nil, ErrTidakKetemu{"penerimaan (GR) tidak ditemukan"}
	}
	if g.Kind != "aset_baru" {
		return nil, ErrValidasi{"penerimaan ini bukan jenis aset baru — tidak ada draf registrasi"}
	}
	if g.RegisteredCount >= g.QtyReceived {
		return nil, ErrValidasi{"semua unit dari penerimaan ini sudah terdaftar"}
	}
	// Data terbawa dari GR bila petugas tidak mengisi ulang.
	if in.Category == "" {
		in.Category = g.Category
	}
	if in.LocationCode == "" {
		in.LocationCode = g.WarehouseCode
	}
	if in.Source == "" {
		in.Source = "Pembelian — " + g.Sender + " (PO " + g.PONo + ")"
	}
	in.PhotoOverall = true // foto penerimaan GR berperan sebagai foto keseluruhan
	it, err := s.ItemSvc.CreateFromDraft(actor, in, g.GRNo)
	if err != nil {
		return nil, err
	}
	if err := s.GRs.MarkRegistered(actor.CompanyID, grID, it.ID, g.RegisteredCount+1); err != nil {
		return nil, err
	}
	s.log(actor, "REGISTRASI_DRAF", "goods_receipts", g.GRNo,
		fmt.Sprintf("Mendaftarkan aset %s dari draf registrasi %s (PO %s)", it.Code, g.GRNo, g.PONo))
	return it, nil
}

// ---------------- Pelabelan & verifikasi ----------------

// PendingLabels mendaftar aset berstatus "Menunggu Pelabelan".
func (s *CycleService) PendingLabels(companyID int64, scopeUnitID *int64) ([]models.Item, error) {
	items, err := s.Items.List(repository.ItemFilter{CompanyID: companyID, Status: "Menunggu Pelabelan", ScopeUnitID: scopeUnitID})
	if err != nil {
		return nil, err
	}
	for i := range items {
		s.ItemSvc.Enrich(&items[i])
	}
	return items, nil
}

// VerifyLabel menyelesaikan tahap Pelabelan → Verifikasi: foto label
// tertempel (kind foto_label untuk aset ini) WAJIB ada; status berubah
// "Menunggu Pelabelan" → "Siap Digunakan" dan tercatat di galeri bukti
// detail barang (evidence berkode_aset = kode barang).
func (s *CycleService) VerifyLabel(actor *util.Claims, itemID int64) (*models.Item, error) {
	it, err := s.Items.FindByID(actor.CompanyID, itemID)
	if err != nil {
		return nil, err
	}
	if it == nil {
		return nil, ErrTidakKetemu{"barang tidak ditemukan"}
	}
	if it.Status != "Menunggu Pelabelan" {
		return nil, ErrValidasi{"barang tidak dalam status Menunggu Pelabelan"}
	}
	if _, err := RequireKind(s.Evidence, actor.CompanyID, "items", it.Code, "foto_label",
		"foto label tertempel wajib diunggah sebelum verifikasi pelabelan"); err != nil {
		return nil, err
	}
	if err := s.Items.SetItemStatus(actor.CompanyID, itemID, "Siap Digunakan"); err != nil {
		return nil, err
	}
	s.log(actor, "LABEL", "items", it.Code, "Verifikasi foto label tertempel — status menjadi Siap Digunakan")
	it.Status = "Siap Digunakan"
	return s.ItemSvc.Enrich(it), nil
}

// TempLabel mencatat fallback label sementara tulis tangan (hasil review
// prototipe): barang tetap "Menunggu Pelabelan" sampai label cetak
// ditempel & diverifikasi, tetapi keberadaannya teridentifikasi sementara.
func (s *CycleService) TempLabel(actor *util.Claims, itemID int64, note string) (*models.Item, error) {
	it, err := s.Items.FindByID(actor.CompanyID, itemID)
	if err != nil {
		return nil, err
	}
	if it == nil {
		return nil, ErrTidakKetemu{"barang tidak ditemukan"}
	}
	if strings.TrimSpace(note) == "" {
		note = "Label sementara tulis tangan berkode " + it.Code
	}
	if err := s.Items.SetLabelTemp(actor.CompanyID, itemID, note); err != nil {
		return nil, err
	}
	s.log(actor, "LABEL_SEMENTARA", "items", it.Code, "Memasang label sementara tulis tangan: "+note)
	it.LabelTemp = true
	it.LabelTempNote = note
	return s.ItemSvc.Enrich(it), nil
}

// ---------------- Serah Terima / BAST ----------------

// CreateBastInput adalah data BAST manual: jenis penyerahan atau mutasi.
// Jenis peminjaman/pengembalian TIDAK diterima di sini (satu jalur —
// peminjaman punya modulnya sendiri agar tidak terjadi pencatatan ganda).
type CreateBastInput struct {
	ItemID         int64  `json:"item_id"`
	Kind           string `json:"jenis"` // penyerahan | mutasi
	FromParty      string `json:"dari"`
	ToParty        string `json:"kepada"`
	ToLocationCode string `json:"lokasi_tujuan"`
	BastDate       string `json:"tanggal"`
	Note           string `json:"catatan"`
}

// CreateBast menerbitkan BAST dengan gerbang bukti: foto kondisi DAN foto
// nomor seri (kind foto_kondisi_bast & foto_seri_bast untuk aset ini)
// wajib sudah diunggah — tanpa keduanya BAST ditolak 422.
// Efeknya: penanggung jawab barang berpindah ke penerima; untuk mutasi,
// lokasi & unit barang ikut berpindah ke lokasi tujuan.
func (s *CycleService) CreateBast(actor *util.Claims, in CreateBastInput) (*models.Bast, error) {
	if in.Kind != "penyerahan" && in.Kind != "mutasi" {
		return nil, ErrValidasi{"jenis BAST manual hanya penyerahan atau mutasi — peminjaman dibuat dari modul Peminjaman"}
	}
	if strings.TrimSpace(in.ToParty) == "" {
		return nil, ErrValidasi{"pihak penerima wajib diisi"}
	}
	// Tanggal BAST tercetak apa adanya di dokumen resmi — string
	// tanggal tak sah ("2026-13-45", "kemarin") tidak boleh lolos
	// tersimpan (temuan ronde review).
	if in.BastDate != "" {
		if _, err := time.Parse("2006-01-02", in.BastDate); err != nil {
			return nil, ErrValidasi{"tanggal BAST harus tanggal yang sah berformat YYYY-MM-DD"}
		}
	}
	it, err := s.Items.FindByID(actor.CompanyID, in.ItemID)
	if err != nil {
		return nil, err
	}
	if it == nil {
		return nil, ErrTidakKetemu{"barang tidak ditemukan"}
	}
	evCond, err := RequireKind(s.Evidence, actor.CompanyID, "items", it.Code, "foto_kondisi_bast",
		"BAST belum dapat diterbitkan: foto kondisi barang wajib diunggah dulu")
	if err != nil {
		return nil, err
	}
	evSeri, err := RequireKind(s.Evidence, actor.CompanyID, "items", it.Code, "foto_seri_bast",
		"BAST belum dapat diterbitkan: foto nomor seri barang wajib diunggah dulu")
	if err != nil {
		return nil, err
	}
	no, err := s.Basts.NextBastNo(actor.CompanyID, time.Now().Year())
	if err != nil {
		return nil, err
	}
	date := in.BastDate
	if date == "" {
		date = time.Now().Format("2006-01-02")
	}
	b := &models.Bast{
		CompanyID: actor.CompanyID,
		BastNo:    no, ItemID: it.ID, ItemCode: it.Code, Kind: in.Kind,
		FromParty: in.FromParty, ToParty: in.ToParty, ToLocationCode: in.ToLocationCode,
		BastDate: date, Note: in.Note, Status: "Terbit",
		EvidenceCondition: &evCond.ID, EvidenceSerial: &evSeri.ID, CreatedBy: actor.Name,
	}
	id, err := s.Basts.Insert(b, actor.UserID)
	if err != nil {
		return nil, err
	}
	b.ID = id

	// Efek ke barang: penanggung jawab berpindah; mutasi memindahkan lokasi/unit.
	locCode, unitID := it.LocationCode, it.UnitID
	if in.Kind == "mutasi" && in.ToLocationCode != "" {
		if loc, err := s.Items.LocationByCode(actor.CompanyID, in.ToLocationCode); err == nil && loc != nil {
			locCode, unitID = loc.Code, loc.UnitID
		}
	}
	status := it.Status
	if in.Kind == "penyerahan" {
		status = "Digunakan"
	}
	if err := s.Items.SetItemPlacement(actor.CompanyID, it.ID, in.ToParty, locCode, unitID, status); err != nil {
		return nil, err
	}
	s.log(actor, "BAST", "basts", b.BastNo,
		fmt.Sprintf("Menerbitkan BAST %s (%s) untuk %s → %s", b.BastNo, in.Kind, it.Code, in.ToParty))
	return s.Basts.FindByID(actor.CompanyID, id)
}

// ---------------- Peminjaman & Pengembalian ----------------

// CreateLoanInput adalah pengajuan peminjaman.
type CreateLoanInput struct {
	ItemID       int64  `json:"item_id"`
	Borrower     string `json:"peminjam"`
	BorrowerUnit string `json:"unit_peminjam"`
	DueDate      string `json:"tanggal_kembali"`
	Purpose      string `json:"keperluan"`
}

// CreateLoan mengajukan peminjaman: status awal "Menunggu Persetujuan".
// Barang yang sedang dipinjam / menunggu pelabelan tidak dapat diajukan.
func (s *CycleService) CreateLoan(actor *util.Claims, in CreateLoanInput) (*models.Loan, error) {
	if strings.TrimSpace(in.Borrower) == "" || strings.TrimSpace(in.DueDate) == "" {
		return nil, ErrValidasi{"peminjam dan tanggal kembali wajib diisi"}
	}
	// Tanggal kembali harus tanggal kalender yang SAH (temuan uji manual
	// Fase B: string bebas seperti "besok" tersimpan apa adanya dan
	// merusak hitungan keterlambatan secara diam-diam). Tanggal lampau
	// sengaja DIIZINKAN: pencatatan peminjaman yang sudah berjalan
	// (backdating) adalah pemakaian nyata, dan keterlambatannya memang
	// harus terhitung saat pengembalian.
	tglKembali, err := time.Parse("2006-01-02", in.DueDate)
	if err != nil {
		return nil, ErrValidasi{"tanggal kembali harus berformat YYYY-MM-DD"}
	}
	// Tanggal nol/sentinel ("0001-01-01") lolos Parse tetapi bukan
	// tanggal nyata — hitungan keterlambatannya akan meledak menjadi
	// ratusan ribu hari (temuan ronde review).
	if tglKembali.Year() < 2000 {
		return nil, ErrValidasi{"tanggal kembali tidak sah — periksa kembali tanggalnya"}
	}
	it, err := s.Items.FindByID(actor.CompanyID, in.ItemID)
	if err != nil {
		return nil, err
	}
	if it == nil {
		return nil, ErrTidakKetemu{"barang tidak ditemukan"}
	}
	// Barang yang sedang keluar, belum berlabel, sedang diperbaiki, atau
	// sudah dihapuskan tidak dapat dipinjam (uji manual Fase B: status
	// Dalam Perbaikan & Dihapuskan sebelumnya lolos).
	switch it.Status {
	case "Dipinjam", "Menunggu Pelabelan", "Dalam Perbaikan", "Dihapuskan":
		return nil, ErrValidasi{"barang berstatus " + it.Status + " tidak dapat dipinjam"}
	}
	// Satu barang fisik = satu peminjaman aktif. Tanpa penjaga ini dua
	// pengajuan dapat sama-sama disetujui lalu sama-sama dikeluarkan.
	if aktif, err := s.Loans.FindActiveByItem(actor.CompanyID, it.ID); err != nil {
		return nil, err
	} else if aktif != nil {
		return nil, ErrValidasi{"barang masih memiliki peminjaman aktif " + aktif.LoanNo + " (status: " + aktif.Status + ")"}
	}
	no, err := s.Loans.NextLoanNo(actor.CompanyID, time.Now().Year())
	if err != nil {
		return nil, err
	}
	l := &models.Loan{
		CompanyID: actor.CompanyID,
		LoanNo:    no, ItemID: it.ID, ItemCode: it.Code, Borrower: in.Borrower,
		BorrowerUnit: in.BorrowerUnit, DueDate: in.DueDate, Purpose: in.Purpose,
		Status: "Menunggu Persetujuan", CreatedBy: actor.Name,
	}
	id, err := s.Loans.Insert(l, actor.UserID)
	if err != nil {
		return nil, err
	}
	l.ID = id
	// M3: setiap pengajuan peminjaman melahirkan pengajuan persetujuan
	// generik (1 jenjang — Pimpinan) agar antrean, pemisahan tugas, dan
	// riwayat keputusan berlaku seragam untuk semua jenis pengajuan.
	if s.Engine != nil {
		a, err := s.Engine.Buat(actor, "Peminjaman", "loans", id,
			fmt.Sprintf("Peminjaman %s (%s) untuk %s — kembali %s", it.Code, l.LoanNo, in.Borrower, in.DueDate),
			util.NilaiBuku(it.AcquisitionValue, it.Category, it.AcquisitionYear, time.Now().Year()))
		if err != nil {
			return nil, err
		}
		l.ApprovalID = &a.ID
		if err := s.Loans.Update(l); err != nil {
			return nil, err
		}
	}
	s.log(actor, "LOAN_CREATE", "loans", l.LoanNo,
		fmt.Sprintf("Mengajukan peminjaman %s untuk %s (kembali %s)", it.Code, in.Borrower, in.DueDate))
	return s.Loans.FindByID(actor.CompanyID, id)
}

// ApproveLoan (M2) telah DIGANTIKAN persetujuan berjenjang penuh M3:
// keputusan peminjaman berjalan lewat ApprovalEngine (pemisahan tugas +
// jenjang) di M3Service.PutuskanPeminjaman — lihat m3_service.go.
// Endpoint POST /loans/{id}/approve dipertahankan, perilakunya yang naik kelas.

// CheckoutLoan mengeluarkan barang yang sudah disetujui: foto keluar
// (kind foto_keluar untuk aset ini) WAJIB ada; BAST peminjaman terbit
// otomatis dan status barang menjadi "Dipinjam".
func (s *CycleService) CheckoutLoan(actor *util.Claims, loanID int64) (*models.Loan, error) {
	l, err := s.Loans.FindByID(actor.CompanyID, loanID)
	if err != nil {
		return nil, err
	}
	if l == nil {
		return nil, ErrTidakKetemu{"peminjaman tidak ditemukan"}
	}
	if l.Status != "Disetujui" {
		return nil, ErrValidasi{"peminjaman belum disetujui — tidak dapat dikeluarkan"}
	}
	it, err := s.Items.FindByID(actor.CompanyID, l.ItemID)
	if err != nil {
		return nil, err
	}
	// Cek ulang keadaan barang SAAT pengeluaran (temuan uji manual
	// Fase B): persetujuan diberikan di masa lalu — barang bisa saja
	// sudah keluar lewat peminjaman lain, masuk perbaikan, atau
	// dihapuskan sejak itu. Tanpa cek ini dua BAST dapat terbit untuk
	// satu barang fisik yang sama.
	if it.Status == "Dipinjam" || it.Status == "Dalam Perbaikan" || it.Status == "Dihapuskan" {
		return nil, ErrValidasi{"barang berstatus " + it.Status + " — tidak dapat dikeluarkan untuk peminjaman ini"}
	}
	// Foto keluar harus SEGAR: diunggah sejak pengajuan ini dibuat,
	// bukan sisa siklus pinjam sebelumnya.
	ev, err := RequireKindSince(s.Evidence, actor.CompanyID, "items", it.Code, "foto_keluar", sejak(l.CreatedAt),
		"foto kondisi keluar untuk peminjaman ini wajib diunggah sebelum barang diserahkan ke peminjam")
	if err != nil {
		return nil, err
	}
	// Penanda urutan menutup celah presisi cap waktu teks (detik) pada
	// perbandingan di atas: bila pengajuan baru dibuat pada detik yang
	// sama dengan unggahan foto siklus lama, perbandingan waktu saja
	// dapat meloloskan bukti basi. ID bukti yang sudah dikonsumsi
	// peminjaman lain atas barang ini tidak pernah sah lagi.
	if wm, err := s.Loans.MaxBuktiKonsumsi(actor.CompanyID, it.ID, l.ID, "checkout"); err != nil {
		return nil, err
	} else if ev.ID <= wm {
		return nil, ErrValidasi{"foto kondisi keluar ini sudah dipakai peminjaman sebelumnya — unggah foto keluar baru untuk peminjaman ini"}
	}
	no, err := s.Basts.NextBastNo(actor.CompanyID, time.Now().Year())
	if err != nil {
		return nil, err
	}
	b := &models.Bast{
		CompanyID: actor.CompanyID,
		BastNo:    no, ItemID: it.ID, ItemCode: it.Code, Kind: "peminjaman",
		FromParty: actor.Name, ToParty: l.Borrower, BastDate: time.Now().Format("2006-01-02"),
		Note: "BAST peminjaman " + l.LoanNo, Status: "Terbit",
		EvidenceCondition: &ev.ID, CreatedBy: actor.Name,
	}
	bastID, err := s.Basts.Insert(b, actor.UserID)
	if err != nil {
		return nil, err
	}
	l.Status = "Dipinjam"
	l.BastNo = b.BastNo // nomor final dari repo (bisa hasil coba ulang)
	l.CheckoutEvidence = &ev.ID
	l.CheckoutAt = time.Now().Format("2006-01-02 15:04")
	// KLAIM ATOMIK transisi Disetujui → Dipinjam: dua checkout
	// bersamaan hanya dimenangkan satu; yang kalah menerima penolakan
	// bersih dan BAST yang telanjur ia terbitkan dibatalkan lagi
	// (temuan ronde review: checkout paralel meledak 500 tabrakan
	// nomor BAST & nyaris menerbitkan dua dokumen).
	menang, err := s.Loans.UpdateBilaStatus(l, "Disetujui")
	if err != nil {
		return nil, err
	}
	if !menang {
		_ = s.Basts.Delete(bastID)
		return nil, ErrValidasi{"peminjaman ini baru saja dikeluarkan oleh permintaan lain — muat ulang daftar"}
	}
	if err := s.Items.SetItemStatus(actor.CompanyID, it.ID, "Dipinjam"); err != nil {
		return nil, err
	}
	s.log(actor, "LOAN_CHECKOUT", "loans", l.LoanNo,
		"Barang "+it.Code+" keluar dipinjam "+l.Borrower+" — BAST "+b.BastNo+" terbit")
	return s.Loans.FindByID(actor.CompanyID, loanID)
}

// ReturnLoan menerima pengembalian: foto masuk (kind foto_masuk) WAJIB —
// tanpa foto masuk pengembalian ditolak, karena foto inilah yang
// dibandingkan dengan foto keluar (sebelum vs sesudah) di detail.
// Keterlambatan dihitung dari tanggal rencana kembali.
func (s *CycleService) ReturnLoan(actor *util.Claims, loanID int64) (*models.Loan, error) {
	l, err := s.Loans.FindByID(actor.CompanyID, loanID)
	if err != nil {
		return nil, err
	}
	if l == nil {
		return nil, ErrTidakKetemu{"peminjaman tidak ditemukan"}
	}
	if l.Status != "Dipinjam" {
		return nil, ErrValidasi{"peminjaman tidak dalam status Dipinjam"}
	}
	it, err := s.Items.FindByID(actor.CompanyID, l.ItemID)
	if err != nil {
		return nil, err
	}
	// Foto masuk juga harus SEGAR: diunggah sejak barang keluar pada
	// peminjaman ini — foto masuk siklus lama tidak membuktikan apa pun
	// tentang pengembalian kali ini.
	ev, err := RequireKindSince(s.Evidence, actor.CompanyID, "items", it.Code, "foto_masuk", sejak(l.CheckoutAt),
		"foto kondisi masuk untuk peminjaman ini wajib diunggah sebelum pengembalian dicatat")
	if err != nil {
		return nil, err
	}
	// Penanda urutan (sama seperti gerbang foto keluar): foto masuk sah
	// hanya bila ID-nya melampaui bukti masuk yang sudah dikonsumsi
	// peminjaman lain DAN bukti keluar peminjaman ini sendiri.
	wm, err := s.Loans.MaxBuktiKonsumsi(actor.CompanyID, it.ID, l.ID, "return")
	if err != nil {
		return nil, err
	}
	if l.CheckoutEvidence != nil && *l.CheckoutEvidence > wm {
		wm = *l.CheckoutEvidence
	}
	if ev.ID <= wm {
		return nil, ErrValidasi{"foto kondisi masuk ini sudah dipakai sebelumnya — unggah foto masuk baru untuk pengembalian ini"}
	}
	now := time.Now()
	late := 0
	if due, err := time.Parse("2006-01-02", l.DueDate); err == nil {
		d := int(now.Sub(due).Hours() / 24)
		if d > 0 {
			late = d
		}
	}
	l.Status = "Kembali"
	l.ReturnEvidence = &ev.ID
	l.ReturnedAt = now.Format("2006-01-02 15:04")
	l.LateDays = late
	// Klaim atomik Dipinjam → Kembali (pengembalian ganda bersamaan
	// hanya dicatat satu kali).
	menang, err := s.Loans.UpdateBilaStatus(l, "Dipinjam")
	if err != nil {
		return nil, err
	}
	if !menang {
		return nil, ErrValidasi{"pengembalian ini baru saja dicatat oleh permintaan lain — muat ulang daftar"}
	}
	if err := s.Items.SetItemStatus(actor.CompanyID, it.ID, "Tersedia"); err != nil {
		return nil, err
	}
	s.log(actor, "LOAN_RETURN", "loans", l.LoanNo,
		fmt.Sprintf("Pengembalian %s tercatat (terlambat %d hari)", it.Code, late))
	return s.Loans.FindByID(actor.CompanyID, loanID)
}

// sejak menormalkan penanda waktu DB/aplikasi ke bentuk
// "2006-01-02 15:04:05" agar aman dibandingkan sebagai string di SQL
// (menangani varian dengan pemisah 'T' atau detik pecahan).
func sejak(s string) string {
	if len(s) > 19 {
		s = s[:19]
	}
	return strings.Replace(s, "T", " ", 1)
}

// LoanDetail melengkapi peminjaman dengan bukti keluar & masuk untuk
// tampilan perbandingan sebelum/sesudah di frontend.
type LoanDetail struct {
	Loan       *models.Loan     `json:"peminjaman"`
	FotoKeluar *models.Evidence `json:"foto_keluar,omitempty"`
	FotoMasuk  *models.Evidence `json:"foto_masuk,omitempty"`
}

// DetailLoan mengambil detail peminjaman milik tenant + bukti
// sebelum/sesudah.
func (s *CycleService) DetailLoan(companyID, id int64) (*LoanDetail, error) {
	l, err := s.Loans.FindByID(companyID, id)
	if err != nil || l == nil {
		return nil, err
	}
	d := &LoanDetail{Loan: l}
	if l.CheckoutEvidence != nil {
		d.FotoKeluar, _ = s.Evidence.FindByID(companyID, *l.CheckoutEvidence)
	}
	if l.ReturnEvidence != nil {
		d.FotoMasuk, _ = s.Evidence.FindByID(companyID, *l.ReturnEvidence)
	}
	return d, nil
}
