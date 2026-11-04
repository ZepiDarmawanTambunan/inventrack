package service

// Service M3: persetujuan berjenjang penuh (lewat ApprovalEngine),
// migrasi/mutasi massal, penghapusan aset, dan perawatan/servis.
//
// Semua gerbang — persetujuan sebelum eksekusi mutasi, gerbang bukti
// foto penghapusan & penutupan tiket servis — ditegakkan di sini, bukan
// di handler/UI, dengan prinsip yang sama seperti M1–M2.

import (
	"fmt"
	"strings"
	"time"

	"inventrack/backend/internal/models"
	"inventrack/backend/internal/repository"
	"inventrack/backend/internal/util"
)

// M3Service menampung repo & mesin yang dibutuhkan modul-modul M3.
type M3Service struct {
	Items       *repository.ItemRepo
	Evidence    *repository.EvidenceRepo
	Approvals   *repository.ApprovalRepo
	Mutations   *repository.MutationRepo
	Disposals   *repository.DisposalRepo
	Maintenance *repository.MaintenanceRepo
	Vendors     *repository.VendorRepo
	Loans       *repository.LoanRepo
	Logs        *repository.LogRepo
	ItemSvc     *ItemService
	Engine      *ApprovalEngine
	// Settings (Paket Dinamis, opsional): ambang hari pengingat
	// garansi dibaca dari pengaturan "garansi.ambang_hari".
	// Nil → bawaan 90,30,7 (perilaku sebelum Paket Dinamis).
	Settings *SettingsService
}

func (s *M3Service) log(actor *util.Claims, action, entity, entityID, desc string) {
	_ = s.Logs.Insert(models.ActivityLog{
		CompanyID: actor.CompanyID,
		UserID:    &actor.UserID, UserName: actor.Name, Action: action,
		Entity: entity, EntityID: entityID, Description: desc,
	})
}

func nilaiBukuItem(it *models.Item) int64 {
	return util.NilaiBuku(it.AcquisitionValue, it.Category, it.AcquisitionYear, time.Now().Year())
}

// ---------------- Persetujuan (keputusan terpusat) ----------------

// PutuskanPengajuan menerapkan satu keputusan pada pengajuan mana pun,
// lalu menjalankan efek samping FINAL ke entitas pemiliknya:
//   - Peminjaman ditolak → peminjaman batal, barang tetap tersedia;
//     disetujui final → peminjaman "Disetujui" (checkout tetap gerbang
//     foto keluar M2).
//   - Mutasi disetujui final → batch boleh dieksekusi; ditolak → batal.
//   - Penghapusan disetujui final → BA Penghapusan terbit & barang
//     berstatus "Dihapuskan" (dengan gerbang foto pemusnahan/lelang
//     wajib-bersyarat diperiksa SEBELUM keputusan dikonsumsi).
func (s *M3Service) PutuskanPengajuan(actor *util.Claims, approvalID int64, setuju bool, catatan string) (*models.Approval, error) {
	a, err := s.Approvals.FindByID(actor.CompanyID, approvalID)
	if err != nil {
		return nil, err
	}
	if a == nil {
		return nil, ErrTidakKetemu{"pengajuan tidak ditemukan"}
	}

	// Gerbang bukti pemusnahan/lelang penghapusan: diperiksa sebelum
	// keputusan final dikonsumsi, agar persetujuan tidak "hangus" hanya
	// karena berkas belum diunggah — petugas mengunggah, lalu memutus lagi.
	var buktiMusnahan *models.Evidence
	if a.Kind == "Penghapusan" && setuju && a.Stage == a.StagesTotal {
		d, err := s.Disposals.FindByID(actor.CompanyID, a.RefID)
		if err != nil {
			return nil, err
		}
		if d != nil && PerluFotoPemusnahan(d.Reason) {
			ev, err := s.Evidence.FindKindForAsset(actor.CompanyID, "disposals", d.DisposalNo, "foto_pemusnahan", d.ItemCode)
			if err != nil {
				return nil, err
			}
			if ev == nil {
				return nil, ErrValidasi{"BA Penghapusan belum dapat terbit: foto pemusnahan/lelang wajib diunggah untuk alasan " +
					d.Reason + " (unggah sebagai bukti foto_pemusnahan pada usulan " + d.DisposalNo + ")"}
			}
			buktiMusnahan = ev
		}
	}

	hasil, err := s.Engine.Putuskan(actor, a, setuju, catatan)
	if err != nil {
		return nil, err
	}

	switch a.Kind {
	case "Peminjaman":
		l, err := s.Loans.FindByID(actor.CompanyID, a.RefID)
		if err != nil || l == nil {
			return nil, err
		}
		if hasil.Ditolak {
			l.Status = "Ditolak"
			l.ApprovedBy = actor.Name
		} else if hasil.Final {
			l.Status = "Disetujui"
			l.ApprovedBy = actor.Name
		}
		if err := s.Loans.Update(l); err != nil {
			return nil, err
		}
	case "Mutasi":
		m, err := s.Mutations.FindByID(actor.CompanyID, a.RefID)
		if err != nil || m == nil {
			return nil, err
		}
		if hasil.Ditolak {
			m.Status = "Ditolak"
		} else if hasil.Final {
			m.Status = "Disetujui"
		}
		if err := s.Mutations.Update(m); err != nil {
			return nil, err
		}
	case "Penghapusan":
		d, err := s.Disposals.FindByID(actor.CompanyID, a.RefID)
		if err != nil || d == nil {
			return nil, err
		}
		if hasil.Ditolak {
			d.Status = "Ditolak"
			if err := s.Disposals.Update(d); err != nil {
				return nil, err
			}
		} else if hasil.Final {
			baNo, err := s.Disposals.NextBANo(actor.CompanyID, time.Now().Year())
			if err != nil {
				return nil, err
			}
			d.Status = "BA Terbit"
			d.BANo = baNo
			if buktiMusnahan != nil {
				d.EvidenceDestroy = &buktiMusnahan.ID
			}
			if err := s.Disposals.Update(d); err != nil {
				return nil, err
			}
			// Barang TIDAK dihapus dari data: statusnya "Dihapuskan" —
			// keluar dari hitungan aset aktif dashboard, tetap tertelusur.
			if err := s.Items.SetItemStatus(actor.CompanyID, d.ItemID, "Dihapuskan"); err != nil {
				return nil, err
			}
			s.log(actor, "DISPOSAL_BA", "disposals", d.DisposalNo,
				fmt.Sprintf("Berita Acara Penghapusan %s terbit untuk %s (%s) — barang keluar dari aset aktif", baNo, d.ItemCode, d.Reason))
		}
	}
	return s.Engine.Ambil(actor.CompanyID, a.ID)
}

// PutuskanPeminjaman adalah jalur persetujuan peminjaman M2 yang kini
// berjalan di atas mesin generik: mencari pengajuan generik peminjaman
// itu, lalu mendelegasikan ke PutuskanPengajuan.
func (s *M3Service) PutuskanPeminjaman(actor *util.Claims, loanID int64, setuju bool, catatan string) (*models.Loan, error) {
	l, err := s.Loans.FindByID(actor.CompanyID, loanID)
	if err != nil {
		return nil, err
	}
	if l == nil {
		return nil, ErrTidakKetemu{"peminjaman tidak ditemukan"}
	}
	if l.Status != "Menunggu Persetujuan" {
		return nil, ErrValidasi{"peminjaman tidak dalam status Menunggu Persetujuan"}
	}
	a, err := s.Approvals.FindByRef(actor.CompanyID, "loans", loanID)
	if err != nil {
		return nil, err
	}
	if a == nil {
		return nil, ErrValidasi{"pengajuan persetujuan generik untuk peminjaman ini tidak ditemukan"}
	}
	if _, err := s.PutuskanPengajuan(actor, a.ID, setuju, catatan); err != nil {
		return nil, err
	}
	return s.Loans.FindByID(actor.CompanyID, loanID)
}

// ---------------- Migrasi / Mutasi massal ----------------

// CreateMutationInput adalah data pembuatan batch mutasi.
type CreateMutationInput struct {
	Title          string  `json:"judul"`
	ToLocationCode string  `json:"lokasi_tujuan_kode"`
	ScheduleDate   string  `json:"jadwal"`
	ItemIDs        []int64 `json:"item_ids"`
	Note           string  `json:"catatan"`
}

// BuatMutasi membuat batch mutasi berstatus "Menunggu Persetujuan" +
// pengajuan generiknya. Batch TIDAK dapat dieksekusi sebelum pengajuan
// itu disetujui final (gerbang yang di prototipe dicatat sebagai urusan
// development — di sini ditegakkan di service EksekusiMutasi).
func (s *M3Service) BuatMutasi(actor *util.Claims, in CreateMutationInput) (*models.Mutation, error) {
	if len(in.ItemIDs) == 0 {
		return nil, ErrValidasi{"pilih minimal satu barang untuk dimutasi"}
	}
	loc, err := s.Items.LocationByCode(actor.CompanyID, in.ToLocationCode)
	if err != nil {
		return nil, err
	}
	if loc == nil {
		return nil, ErrValidasi{"lokasi tujuan tidak dikenal: " + in.ToLocationCode}
	}
	no, err := s.Mutations.NextMutationNo(actor.CompanyID, time.Now().Year())
	if err != nil {
		return nil, err
	}
	var total int64
	rows := []models.MutationItem{}
	judulBarang := []string{}
	for _, id := range in.ItemIDs {
		it, err := s.Items.FindByID(actor.CompanyID, id)
		if err != nil {
			return nil, err
		}
		if it == nil {
			return nil, ErrTidakKetemu{fmt.Sprintf("barang id %d tidak ditemukan", id)}
		}
		switch it.Status {
		case "Dihapuskan", "Dipinjam", "Dalam Perbaikan":
			return nil, ErrValidasi{"barang " + it.Code + " berstatus " + it.Status + " tidak dapat dimutasi"}
		}
		if it.LocationCode == in.ToLocationCode {
			return nil, ErrValidasi{"barang " + it.Code + " sudah berada di lokasi tujuan"}
		}
		// Satu barang tidak boleh dijanjikan ke dua batch berjalan
		// sekaligus (pola yang sama dengan penjaga usulan penghapusan
		// ganda; dulu dua batch aktif berisi barang yang sama sama-sama
		// lolos dan berlomba mengeksekusi — temuan probe API).
		if aktif, err := s.Mutations.BatchAktifUntukItem(actor.CompanyID, id); err != nil {
			return nil, err
		} else if aktif != nil {
			return nil, ErrValidasi{"barang " + it.Code + " sudah termasuk batch mutasi berjalan: " + aktif.MutationNo}
		}
		total += nilaiBukuItem(it)
		rows = append(rows, models.MutationItem{
			ItemID: it.ID, ItemCode: it.Code,
			FromLocation: it.LocationCode, ToLocation: in.ToLocationCode,
		})
		judulBarang = append(judulBarang, it.Code)
	}
	title := in.Title
	if title == "" {
		title = fmt.Sprintf("Mutasi %d barang ke %s", len(rows), loc.Name)
	}
	m := &models.Mutation{
		CompanyID:  actor.CompanyID,
		MutationNo: no, Title: title, ToLocation: in.ToLocationCode,
		ScheduleDate: in.ScheduleDate, Note: in.Note,
		Status: "Menunggu Persetujuan", TotalValue: total, CreatedBy: actor.Name,
	}
	id, err := s.Mutations.Insert(m, rows)
	if err != nil {
		return nil, err
	}
	m.ID = id
	a, err := s.Engine.Buat(actor, "Mutasi", "mutations", id,
		fmt.Sprintf("%s (%s) — %s", title, m.MutationNo, strings.Join(judulBarang, ", ")), total)
	if err != nil {
		return nil, err
	}
	m.ApprovalID = &a.ID
	if err := s.Mutations.Update(m); err != nil {
		return nil, err
	}
	s.log(actor, "MUTATION_CREATE", "mutations", m.MutationNo,
		fmt.Sprintf("Membuat batch mutasi %s: %d barang → %s (nilai buku total Rp%d) — menunggu persetujuan", m.MutationNo, len(rows), loc.Name, total))
	return s.DetailMutasi(actor.CompanyID, id)
}

// DetailMutasi memuat batch milik tenant + baris barangnya
// (nama & lokasi tujuan terisi).
func (s *M3Service) DetailMutasi(companyID, id int64) (*models.Mutation, error) {
	m, err := s.Mutations.FindByID(companyID, id)
	if err != nil || m == nil {
		return m, err
	}
	if loc, err := s.Items.LocationByCode(companyID, m.ToLocation); err == nil && loc != nil {
		m.ToLocName = loc.Name
	}
	rows, err := s.Mutations.Items(id)
	if err != nil {
		return nil, err
	}
	for i := range rows {
		if it, err := s.Items.FindByID(companyID, rows[i].ItemID); err == nil && it != nil {
			rows[i].ItemName = it.Name
		}
		// Bukti verifikasi yang sudah terunggah untuk baris ini.
		if ev, err := s.Evidence.FindKindForAsset(companyID, "mutations", m.MutationNo, "foto_verifikasi_mutasi", rows[i].ItemCode); err == nil && ev != nil {
			rows[i].EvidenceID = &ev.ID
		}
	}
	m.Items = rows
	return m, nil
}

// DaftarMutasi mendaftar batch milik tenant (ringkas, tanpa
// baris barang).
func (s *M3Service) DaftarMutasi(companyID int64) ([]models.Mutation, error) {
	list, err := s.Mutations.List(companyID)
	if err != nil {
		return nil, err
	}
	s.kayaMutasi(companyID, list)
	return list, nil
}

// DaftarMutasiHalaman adalah varian terpaginasi dari DaftarMutasi
// (S36): nama lokasi tujuan hanya dicari untuk irisan halaman.
func (s *M3Service) DaftarMutasiHalaman(companyID int64, limit, offset int) ([]models.Mutation, int64, error) {
	list, total, err := s.Mutations.ListHalaman(companyID, limit, offset)
	if err != nil {
		return nil, 0, err
	}
	s.kayaMutasi(companyID, list)
	return list, total, nil
}

func (s *M3Service) kayaMutasi(companyID int64, list []models.Mutation) {
	for i := range list {
		if loc, err := s.Items.LocationByCode(companyID, list[i].ToLocation); err == nil && loc != nil {
			list[i].ToLocName = loc.Name
		}
	}
}

// EksekusiMutasi memindahkan semua barang batch ke lokasi tujuan.
// Gerbangnya berlapis: (1) batch harus sudah "Disetujui" — eksekusi
// tanpa persetujuan ditolak; (2) SETIAP barang wajib punya foto
// verifikasi penempatan (kind foto_verifikasi_mutasi pada batch ini).
// Setelah berpindah, Berita Acara Mutasi bernomor terbit dan perpindahan
// setiap barang dicatat di log aktivitas.
func (s *M3Service) EksekusiMutasi(actor *util.Claims, mutationID int64) (*models.Mutation, error) {
	m, err := s.Mutations.FindByID(actor.CompanyID, mutationID)
	if err != nil {
		return nil, err
	}
	if m == nil {
		return nil, ErrTidakKetemu{"batch mutasi tidak ditemukan"}
	}
	if m.Status == "Dieksekusi" {
		return nil, ErrValidasi{"batch mutasi ini sudah dieksekusi"}
	}
	if m.Status != "Disetujui" {
		return nil, ErrValidasi{"batch mutasi belum disetujui (status: " + m.Status + ") — eksekusi wajib menunggu persetujuan berjenjang selesai"}
	}
	loc, err := s.Items.LocationByCode(actor.CompanyID, m.ToLocation)
	if err != nil {
		return nil, err
	}
	if loc == nil {
		return nil, ErrValidasi{"lokasi tujuan tidak dikenal: " + m.ToLocation}
	}
	rows, err := s.Mutations.Items(mutationID)
	if err != nil {
		return nil, err
	}
	// Gerbang bukti per barang — diperiksa SEMUA dulu, baru dieksekusi,
	// agar kegagalan tidak memindahkan sebagian batch.
	bukti := map[int64]int64{}
	kurang := []string{}
	for _, r := range rows {
		ev, err := s.Evidence.FindKindForAsset(actor.CompanyID, "mutations", m.MutationNo, "foto_verifikasi_mutasi", r.ItemCode)
		if err != nil {
			return nil, err
		}
		if ev == nil {
			kurang = append(kurang, r.ItemCode)
		} else {
			bukti[r.ID] = ev.ID
		}
	}
	if len(kurang) > 0 {
		return nil, ErrValidasi{"foto verifikasi penempatan belum diunggah untuk: " + strings.Join(kurang, ", ")}
	}
	baNo, err := s.Mutations.NextBANo(actor.CompanyID, time.Now().Year())
	if err != nil {
		return nil, err
	}
	for _, r := range rows {
		if err := s.Items.SetItemLocation(actor.CompanyID, r.ItemID, loc.Code, loc.UnitID); err != nil {
			return nil, err
		}
		if err := s.Mutations.SetItemEvidence(r.ID, bukti[r.ID]); err != nil {
			return nil, err
		}
		s.log(actor, "MUTATION_MOVE", "items", r.ItemCode,
			fmt.Sprintf("Mutasi %s (%s): %s berpindah %s → %s dengan foto verifikasi penempatan", m.MutationNo, baNo, r.ItemCode, r.FromLocation, loc.Code))
	}
	m.Status = "Dieksekusi"
	m.BastNo = baNo
	m.ExecutedAt = time.Now().Format("2006-01-02 15:04")
	// Klaim atomik Disetujui → Dieksekusi: eksekusi ganda bersamaan
	// hanya dicatat satu kali; yang kalah ditolak bersih (perpindahan
	// barangnya sendiri idempoten — tujuan yang sama).
	menang, err := s.Mutations.UpdateBilaStatus(m, "Disetujui")
	if err != nil {
		return nil, err
	}
	if !menang {
		return nil, ErrValidasi{"batch mutasi ini baru saja dieksekusi oleh permintaan lain — muat ulang daftar"}
	}
	s.log(actor, "MUTATION_EXECUTE", "mutations", m.MutationNo,
		fmt.Sprintf("Mengeksekusi batch mutasi %s — Berita Acara Mutasi %s terbit (%d barang → %s)", m.MutationNo, baNo, len(rows), loc.Name))
	return s.DetailMutasi(actor.CompanyID, mutationID)
}

// ---------------- Penghapusan aset ----------------

// DaftarAlasanPenghapusan adalah alasan sah sesuai prototipe.
var DaftarAlasanPenghapusan = map[string]bool{
	"Rusak Berat": true, "Hilang": true, "Usang": true,
	"Tidak Ekonomis Diperbaiki": true, "Dijual / Lelang": true,
}

// PerluFotoPemusnahan: foto pemusnahan/lelang wajib-bersyarat — hanya
// untuk alasan yang memang melibatkan pemusnahan fisik atau pelepasan
// lewat lelang/penjualan (matriks bukti prototipe). Alasan "Hilang"
// jelas tidak punya foto pemusnahan.
func PerluFotoPemusnahan(alasan string) bool {
	return alasan == "Rusak Berat" || alasan == "Dijual / Lelang"
}

// CreateDisposalInput adalah data usulan penghapusan.
type CreateDisposalInput struct {
	ItemID int64  `json:"item_id"`
	Reason string `json:"alasan"`
	Note   string `json:"keterangan"`
}

// UsulkanPenghapusan membuat usulan penghapusan + pengajuan generiknya
// (jumlah jenjang dari pengaturan approval.jenjang_penghapusan). Gerbang
// awal: foto kondisi terakhir barang
// (kind foto_kondisi_terakhir untuk aset ini) WAJIB sudah diunggah.
func (s *M3Service) UsulkanPenghapusan(actor *util.Claims, in CreateDisposalInput) (*models.Disposal, error) {
	if !DaftarAlasanPenghapusan[in.Reason] {
		return nil, ErrValidasi{"alasan penghapusan tidak dikenal: " + in.Reason}
	}
	it, err := s.Items.FindByID(actor.CompanyID, in.ItemID)
	if err != nil {
		return nil, err
	}
	if it == nil {
		return nil, ErrTidakKetemu{"barang tidak ditemukan"}
	}
	if it.Status == "Dihapuskan" {
		return nil, ErrValidasi{"barang ini sudah dihapuskan"}
	}
	if it.Status == "Dipinjam" || it.Status == "Dalam Perbaikan" {
		return nil, ErrValidasi{"barang berstatus " + it.Status + " tidak dapat diusulkan untuk dihapus"}
	}
	if aktif, err := s.Disposals.FindActiveByItem(actor.CompanyID, it.ID); err != nil {
		return nil, err
	} else if aktif != nil {
		return nil, ErrValidasi{"barang ini sudah punya usulan penghapusan berjalan: " + aktif.DisposalNo}
	}
	ev, err := RequireKindForAsset(s.Evidence, actor.CompanyID, "items", it.Code, "foto_kondisi_terakhir",
		"foto kondisi terakhir barang wajib diunggah sebelum mengusulkan penghapusan")
	if err != nil {
		return nil, err
	}
	no, err := s.Disposals.NextDisposalNo(actor.CompanyID, time.Now().Year())
	if err != nil {
		return nil, err
	}
	buku := nilaiBukuItem(it)
	d := &models.Disposal{
		CompanyID:  actor.CompanyID,
		DisposalNo: no, ItemID: it.ID, ItemCode: it.Code, Reason: in.Reason,
		Note: in.Note, BookValue: buku, Status: "Menunggu Persetujuan",
		EvidenceLast: &ev.ID, CreatedBy: actor.Name,
	}
	id, err := s.Disposals.Insert(d)
	if err != nil {
		return nil, err
	}
	d.ID = id
	a, err := s.Engine.Buat(actor, "Penghapusan", "disposals", id,
		fmt.Sprintf("Penghapusan %s — %s (%s)", it.Code, it.Name, in.Reason), buku)
	if err != nil {
		return nil, err
	}
	d.ApprovalID = &a.ID
	if err := s.Disposals.Update(d); err != nil {
		return nil, err
	}
	s.log(actor, "DISPOSAL_CREATE", "disposals", d.DisposalNo,
		fmt.Sprintf("Mengusulkan penghapusan %s (%s) — nilai buku Rp%d; menunggu persetujuan dua jenjang", it.Code, in.Reason, buku))
	return s.detailDisposal(d)
}

func (s *M3Service) detailDisposal(d *models.Disposal) (*models.Disposal, error) {
	if it, err := s.Items.FindByID(d.CompanyID, d.ItemID); err == nil && it != nil {
		d.ItemName = it.Name
	}
	return d, nil
}

// DetailPenghapusan mengambil satu usulan milik tenant + nama
// barangnya.
func (s *M3Service) DetailPenghapusan(companyID, id int64) (*models.Disposal, error) {
	d, err := s.Disposals.FindByID(companyID, id)
	if err != nil || d == nil {
		return d, err
	}
	return s.detailDisposal(d)
}

// DaftarPenghapusan mendaftar usulan milik tenant + nama barangnya.
func (s *M3Service) DaftarPenghapusan(companyID int64) ([]models.Disposal, error) {
	list, err := s.Disposals.List(companyID)
	if err != nil {
		return nil, err
	}
	for i := range list {
		_, _ = s.detailDisposal(&list[i])
	}
	return list, nil
}

// DaftarPenghapusanHalaman adalah varian terpaginasi dari
// DaftarPenghapusan (S36): detail hanya disusun untuk irisan
// halaman yang tampil.
func (s *M3Service) DaftarPenghapusanHalaman(companyID int64, limit, offset int) ([]models.Disposal, int64, error) {
	list, total, err := s.Disposals.ListHalaman(companyID, limit, offset)
	if err != nil {
		return nil, 0, err
	}
	for i := range list {
		_, _ = s.detailDisposal(&list[i])
	}
	return list, total, nil
}

// ---------------- Perawatan / Servis ----------------

// CreateTicketInput adalah data pembukaan tiket perawatan.
type CreateTicketInput struct {
	ItemID       int64  `json:"item_id"`
	Kind         string `json:"jenis"` // servis_berkala | kalibrasi | perbaikan
	VendorID     int64  `json:"vendor_id"`
	Description  string `json:"deskripsi"`
	ScheduleDate string `json:"jadwal"`
}

// DaftarJenisPerawatan adalah jenis tiket yang sah.
var DaftarJenisPerawatan = map[string]bool{
	"servis_berkala": true, "kalibrasi": true, "perbaikan": true,
}

// BukaTiket membuka tiket perawatan: foto sebelum (kind foto_sebelum
// untuk aset ini) WAJIB sudah diunggah; selama tiket aktif barang
// berstatus "Dalam Perbaikan" (status sebelum disimpan untuk dipulihkan
// persis saat tiket ditutup).
func (s *M3Service) BukaTiket(actor *util.Claims, in CreateTicketInput) (*models.MaintenanceTicket, error) {
	if !DaftarJenisPerawatan[in.Kind] {
		return nil, ErrValidasi{"jenis perawatan harus servis_berkala, kalibrasi, atau perbaikan"}
	}
	it, err := s.Items.FindByID(actor.CompanyID, in.ItemID)
	if err != nil {
		return nil, err
	}
	if it == nil {
		return nil, ErrTidakKetemu{"barang tidak ditemukan"}
	}
	if it.Status == "Dihapuskan" {
		return nil, ErrValidasi{"barang sudah dihapuskan — tidak dapat dirawat"}
	}
	if aktif, err := s.Maintenance.FindActiveByItem(actor.CompanyID, it.ID); err != nil {
		return nil, err
	} else if aktif != nil {
		return nil, ErrValidasi{"barang ini masih punya tiket perawatan aktif: " + aktif.TicketNo}
	}
	ev, err := RequireKind(s.Evidence, actor.CompanyID, "items", it.Code, "foto_sebelum",
		"foto sebelum (kondisi awal) wajib diunggah sebelum membuka tiket perawatan")
	if err != nil {
		return nil, err
	}
	vendorName := ""
	var vendorID *int64
	if in.VendorID > 0 {
		v, err := s.Vendors.FindByID(actor.CompanyID, in.VendorID)
		if err != nil {
			return nil, err
		}
		if v == nil {
			return nil, ErrValidasi{"vendor tidak dikenal"}
		}
		vendorName = v.Name
		vendorID = &v.ID
	}
	no, err := s.Maintenance.NextTicketNo(actor.CompanyID, time.Now().Year())
	if err != nil {
		return nil, err
	}
	t := &models.MaintenanceTicket{
		CompanyID: actor.CompanyID,
		TicketNo:  no, ItemID: it.ID, ItemCode: it.Code, Kind: in.Kind,
		VendorID: vendorID, VendorName: vendorName, Description: in.Description,
		ScheduleDate: in.ScheduleDate, Status: "Dalam Perbaikan",
		StatusBefore: it.Status, EvidenceBefore: &ev.ID,
		StartedAt: time.Now().Format("2006-01-02 15:04"), CreatedBy: actor.Name,
	}
	id, err := s.Maintenance.Insert(t)
	if err != nil {
		return nil, err
	}
	if err := s.Items.SetItemStatus(actor.CompanyID, it.ID, "Dalam Perbaikan"); err != nil {
		return nil, err
	}
	s.log(actor, "MAINTENANCE_OPEN", "maintenance", t.TicketNo,
		fmt.Sprintf("Membuka tiket %s (%s) untuk %s — vendor: %s; status barang menjadi Dalam Perbaikan", t.TicketNo, in.Kind, it.Code, vendorName))
	t.ID = id
	t.ItemName = it.Name
	return t, nil
}

// CloseTicketInput adalah data penutupan tiket.
type CloseTicketInput struct {
	Cost int64 `json:"biaya"`
}

// TutupTiket menutup tiket dengan gerbang bukti: foto sesudah + invoice
// vendor WAJIB (kind pada rujukan maintenance/<no tiket>); untuk jenis
// kalibrasi, sertifikat kalibrasi juga wajib. Biaya tercatat dan status
// barang dipulihkan ke status sebelum tiket dibuka.
func (s *M3Service) TutupTiket(actor *util.Claims, ticketID int64, in CloseTicketInput) (*models.MaintenanceTicket, error) {
	t, err := s.Maintenance.FindByID(actor.CompanyID, ticketID)
	if err != nil {
		return nil, err
	}
	if t == nil {
		return nil, ErrTidakKetemu{"tiket perawatan tidak ditemukan"}
	}
	if t.Status == "Selesai" {
		return nil, ErrValidasi{"tiket ini sudah ditutup"}
	}
	if in.Cost < 0 {
		return nil, ErrValidasi{"biaya tidak boleh negatif"}
	}
	evAfter, err := RequireKind(s.Evidence, actor.CompanyID, "maintenance", t.TicketNo, "foto_sesudah",
		"tiket belum dapat ditutup: foto sesudah perawatan wajib diunggah")
	if err != nil {
		return nil, err
	}
	evInv, err := RequireKind(s.Evidence, actor.CompanyID, "maintenance", t.TicketNo, "invoice_vendor",
		"tiket belum dapat ditutup: invoice vendor wajib diunggah")
	if err != nil {
		return nil, err
	}
	var evCert *models.Evidence
	if t.Kind == "kalibrasi" {
		evCert, err = RequireKind(s.Evidence, actor.CompanyID, "maintenance", t.TicketNo, "sertifikat_kalibrasi",
			"tiket kalibrasi belum dapat ditutup: sertifikat kalibrasi wajib diunggah")
		if err != nil {
			return nil, err
		}
	}
	t.Status = "Selesai"
	t.Cost = in.Cost
	t.EvidenceAfter = &evAfter.ID
	t.InvoiceEvidence = &evInv.ID
	if evCert != nil {
		t.CertEvidence = &evCert.ID
	}
	t.ClosedAt = time.Now().Format("2006-01-02 15:04")
	if err := s.Maintenance.Update(t); err != nil {
		return nil, err
	}
	pulih := t.StatusBefore
	if pulih == "" {
		pulih = "Siap Digunakan"
	}
	if err := s.Items.SetItemStatus(actor.CompanyID, t.ItemID, pulih); err != nil {
		return nil, err
	}
	s.log(actor, "MAINTENANCE_CLOSE", "maintenance", t.TicketNo,
		fmt.Sprintf("Menutup tiket %s untuk %s — biaya Rp%d tercatat; status barang kembali %s", t.TicketNo, t.ItemCode, in.Cost, pulih))
	out, err := s.Maintenance.FindByID(actor.CompanyID, ticketID)
	if err != nil {
		return nil, err
	}
	if it, err := s.Items.FindByID(actor.CompanyID, t.ItemID); err == nil && it != nil {
		out.ItemName = it.Name
	}
	return out, nil
}

// DaftarTiket mendaftar tiket perawatan milik tenant + nama
// barangnya.
func (s *M3Service) DaftarTiket(companyID int64, status string) ([]models.MaintenanceTicket, error) {
	list, err := s.Maintenance.List(companyID, status)
	if err != nil {
		return nil, err
	}
	s.kayaTiket(companyID, list)
	return list, nil
}

// DaftarTiketHalaman adalah varian terpaginasi dari DaftarTiket
// (S36): nama barang hanya dicari untuk irisan halaman.
func (s *M3Service) DaftarTiketHalaman(companyID int64, status string, limit, offset int) ([]models.MaintenanceTicket, int64, error) {
	list, total, err := s.Maintenance.ListHalaman(companyID, status, limit, offset)
	if err != nil {
		return nil, 0, err
	}
	s.kayaTiket(companyID, list)
	return list, total, nil
}

func (s *M3Service) kayaTiket(companyID int64, list []models.MaintenanceTicket) {
	for i := range list {
		if it, err := s.Items.FindByID(companyID, list[i].ItemID); err == nil && it != nil {
			list[i].ItemName = it.Name
		}
	}
}

// PengingatGaransi menyusun daftar aset yang garansinya sudah habis atau
// mendekati habis, dikelompokkan Habis / per ambang hari dari tanggal
// akhir garansi (kolom warranty_until pada aset). Daftar ambang dibaca
// dari pengaturan "garansi.ambang_hari" (bawaan 90,30,7): aset tampil
// bila sisa harinya ≤ ambang terbesar, dan kelompoknya adalah ambang
// TERKECIL yang masih ≥ sisa hari — pada bawaan, persis perilaku lama
// (kelompok "90 hari" / "30 hari" / "7 hari" / "Habis").
func (s *M3Service) PengingatGaransi(companyID int64) ([]models.WarrantyAlert, error) {
	items, err := s.Items.List(repository.ItemFilter{CompanyID: companyID})
	if err != nil {
		return nil, err
	}
	ambang := []int{90, 30, 7}
	if s.Settings != nil {
		ambang = s.Settings.Untuk(companyID).AmbangGaransi()
	}
	out := []models.WarrantyAlert{}
	today := time.Now().Truncate(24 * time.Hour)
	for _, it := range items {
		if it.WarrantyUntil == "" || it.Status == "Dihapuskan" {
			continue
		}
		until, err := time.Parse("2006-01-02", it.WarrantyUntil)
		if err != nil {
			continue
		}
		days := int(until.Sub(today).Hours() / 24)
		if days > ambang[0] {
			continue
		}
		bucket := fmt.Sprintf("%d hari", ambang[0])
		switch {
		case days < 0:
			bucket = "Habis"
		default:
			// ambang tersusun menurun: kelompok = ambang terkecil
			// yang masih menampung sisa hari.
			for _, t := range ambang {
				if days <= t {
					bucket = fmt.Sprintf("%d hari", t)
				}
			}
		}
		out = append(out, models.WarrantyAlert{
			ItemID: it.ID, ItemCode: it.Code, ItemName: it.Name,
			Until: it.WarrantyUntil, DaysLeft: days, Bucket: bucket,
		})
	}
	return out, nil
}

// RequireKindForAsset memeriksa gerbang bukti per-aset (rujukan + jenis +
// kode aset) — varian RequireKind untuk bukti yang terikat barang tertentu.
func RequireKindForAsset(repo *repository.EvidenceRepo, companyID int64, refType, refID, kind, pesan string) (*models.Evidence, error) {
	// Untuk bukti tingkat aset, ref_id adalah kode aset itu sendiri.
	e, err := repo.FindKind(companyID, refType, refID, kind)
	if err != nil {
		return nil, err
	}
	if e == nil {
		return nil, ErrValidasi{pesan}
	}
	return e, nil
}
