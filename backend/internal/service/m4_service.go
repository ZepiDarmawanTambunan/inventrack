package service

// Service M4: stock opname/audit, laporan resmi (KIB, DBR,
// semesteran, penyusutan), daftar dokumen terbit, scan QR, dan denah.
//
// Prinsip yang sama seperti M1–M3: semua aturan di sini (service) —
// gerbang foto lokasi kosong opname, finalisasi → Berita Acara,
// tindak lanjut selisih LEWAT mesin persetujuan M3 (bukan penyesuaian
// diam-diam), dan laporan yang selalu DIHITUNG dari data saat diminta
// (tidak ada angka laporan yang disimpan/diketik).

import (
	"fmt"
	"math"
	"strings"
	"time"

	"inventrack/backend/internal/models"
	"inventrack/backend/internal/repository"
	"inventrack/backend/internal/util"
)

// M4Service menampung repo & mesin yang dibutuhkan modul-modul M4.
type M4Service struct {
	Items     *repository.ItemRepo
	Users     *repository.UserRepo
	Evidence  *repository.EvidenceRepo
	Opname    *repository.OpnameRepo
	GRs       *repository.GRRepo
	Basts     *repository.BastRepo
	Loans     *repository.LoanRepo
	Mutations *repository.MutationRepo
	Disposals *repository.DisposalRepo
	Master    *repository.MasterRepo
	Logs      *repository.LogRepo
	ItemSvc   *ItemService
	Engine    *ApprovalEngine
	Notif     *NotifService
}

func (s *M4Service) log(actor *util.Claims, action, entity, entityID, desc string) {
	_ = s.Logs.Insert(models.ActivityLog{
		CompanyID: actor.CompanyID,
		UserID:    &actor.UserID, UserName: actor.Name, Action: action,
		Entity: entity, EntityID: entityID, Description: desc,
	})
}

// ---------------- Stock Opname ----------------

// CreateOpnameInput adalah data pembuatan sesi opname.
type CreateOpnameInput struct {
	Title        string `json:"judul"`
	ScopeType    string `json:"cakupan_tipe"` // lokasi | unit | semua
	LocationCode string `json:"cakupan_lokasi_kode"`
	UnitID       *int64 `json:"cakupan_unit_id"`
	AuditDate    string `json:"tanggal"`
	LeaderName   string `json:"pemimpin"` // kosong = pemanggil (Auditor pemimpin sesi)
}

// BuatSesi membuat sesi opname berstatus DRAF + potret daftar periksa
// barang pada cakupannya. Barang "Dihapuskan" tidak ikut diperiksa
// (bukan lagi aset aktif). Sesi Draf tersimpan di database sehingga
// dapat dilanjutkan petugas/shift mana pun.
func (s *M4Service) BuatSesi(actor *util.Claims, in CreateOpnameInput) (*models.OpnameSession, error) {
	scope := in.ScopeType
	if scope == "" {
		scope = "semua"
	}
	if scope != "lokasi" && scope != "unit" && scope != "semua" {
		return nil, ErrValidasi{"cakupan_tipe harus lokasi, unit, atau semua"}
	}
	f := repository.ItemFilter{CompanyID: actor.CompanyID, ScopeUnitID: ScopeOf(actor)}
	switch scope {
	case "lokasi":
		loc, err := s.Items.LocationByCode(actor.CompanyID, in.LocationCode)
		if err != nil {
			return nil, err
		}
		if loc == nil {
			return nil, ErrValidasi{"lokasi cakupan tidak dikenal: " + in.LocationCode}
		}
		f.Location = in.LocationCode
	case "unit":
		if in.UnitID == nil {
			return nil, ErrValidasi{"cakupan unit wajib memilih unit_id"}
		}
		f.UnitID = in.UnitID
	}
	items, err := s.Items.List(f)
	if err != nil {
		return nil, err
	}
	rows := []models.OpnameItem{}
	for _, it := range items {
		if it.Status == "Dihapuskan" {
			continue
		}
		rows = append(rows, models.OpnameItem{
			ItemID: it.ID, ItemCode: it.Code, LocationCode: it.LocationCode,
			CheckStatus: "Belum Dicek",
		})
	}
	if len(rows) == 0 {
		return nil, ErrValidasi{"tidak ada barang pada cakupan itu untuk diperiksa"}
	}
	no, err := s.Opname.NextOpnameNo(actor.CompanyID, time.Now().Year())
	if err != nil {
		return nil, err
	}
	leader := in.LeaderName
	if leader == "" {
		leader = actor.Name
	}
	title := in.Title
	if title == "" {
		title = "Stock Opname " + no
	}
	date := in.AuditDate
	if date == "" {
		date = time.Now().Format("2006-01-02")
	}
	sess := &models.OpnameSession{
		CompanyID: actor.CompanyID,
		OpnameNo:  no, Title: title, ScopeType: scope,
		ScopeLocCode: in.LocationCode, ScopeUnitID: in.UnitID,
		AuditDate: date, LeaderName: leader, Status: "Draf",
		CreatedBy: actor.Name,
	}
	// Pemimpin sesi dicatat dari pembuat yang memegang izin memimpin
	// opname (bawaan: Auditor sebagai pemimpin audit) — atribusi,
	// bukan penegakan.
	if actorHas(actor, "opname.finalize") {
		sess.LeaderID = &actor.UserID
	}
	id, err := s.Opname.Insert(sess, rows)
	if err != nil {
		return nil, err
	}
	sess.ID = id
	s.log(actor, "OPNAME_CREATE", "opname", sess.OpnameNo,
		fmt.Sprintf("Membuat sesi opname %s (%s) — cakupan %s, %d barang dalam daftar periksa; pemimpin: %s",
			sess.OpnameNo, title, scope, len(rows), leader))
	return s.DetailSesi(actor.CompanyID, id)
}

// ScopeOf mengekstrak cakupan unit pemanggil — sejak RBAC dinamis
// memakai sifat cakupan peran dari database (claims.Scope), sama
// seperti middleware.ScopeUnitID, lewat helper bersama scopedUnit.
func ScopeOf(actor *util.Claims) *int64 {
	return scopedUnit(actor)
}

// DetailSesi memuat sesi milik tenant + daftar periksa (nama
// barang terisi) + ringkasan.
func (s *M4Service) DetailSesi(companyID, id int64) (*models.OpnameSession, error) {
	sess, err := s.Opname.FindByID(companyID, id)
	if err != nil || sess == nil {
		return sess, err
	}
	if sess.ScopeLocCode != "" {
		if loc, err := s.Items.LocationByCode(companyID, sess.ScopeLocCode); err == nil && loc != nil {
			sess.ScopeLocName = loc.Name
		}
	}
	rows, err := s.Opname.Items(id)
	if err != nil {
		return nil, err
	}
	stats := &models.OpnameStats{Total: len(rows)}
	for i := range rows {
		if it, err := s.Items.FindByID(companyID, rows[i].ItemID); err == nil && it != nil {
			rows[i].ItemName = it.Name
		}
		switch rows[i].CheckStatus {
		case "Ditemukan":
			stats.Checked++
			stats.Found++
		case "Tidak Ditemukan":
			stats.Checked++
			stats.NotFound++
		case "Selisih Kondisi":
			stats.Checked++
			stats.ConditionDiff++
		}
	}
	stats.Discrepancy = stats.NotFound + stats.ConditionDiff
	sess.Items = rows
	sess.Stats = stats
	return sess, nil
}

// DaftarSesi mendaftar sesi opname milik tenant + ringkasan
// hitungan tiap sesi.
func (s *M4Service) DaftarSesi(companyID int64, status string) ([]models.OpnameSession, error) {
	list, err := s.Opname.List(companyID, status)
	if err != nil {
		return nil, err
	}
	s.kayaSesi(companyID, list)
	return list, nil
}

// DaftarSesiHalaman adalah varian terpaginasi dari DaftarSesi
// (S36): statistik sesi (yang membaca ulang detail per sesi)
// hanya disusun untuk irisan halaman yang tampil — pada jalur
// lama seluruh sesi dihitung ulang setiap halaman dibuka.
func (s *M4Service) DaftarSesiHalaman(companyID int64, status string, limit, offset int) ([]models.OpnameSession, int64, error) {
	list, total, err := s.Opname.ListHalaman(companyID, status, limit, offset)
	if err != nil {
		return nil, 0, err
	}
	s.kayaSesi(companyID, list)
	return list, total, nil
}

func (s *M4Service) kayaSesi(companyID int64, list []models.OpnameSession) {
	for i := range list {
		full, err := s.DetailSesi(companyID, list[i].ID)
		if err == nil && full != nil {
			list[i].Stats = full.Stats
			list[i].ScopeLocName = full.ScopeLocName
			list[i].Items = nil
		}
	}
}

// MarkOpnameInput adalah hasil pemeriksaan satu barang opname.
type MarkOpnameInput struct {
	ItemID         int64  `json:"item_id"`
	Result         string `json:"hasil"` // Ditemukan | Tidak Ditemukan | Selisih Kondisi
	ConditionFound string `json:"kondisi_ditemukan"`
	Note           string `json:"catatan"`
}

// TandaiPeriksa mencatat hasil pemeriksaan fisik satu barang dalam
// sesi DRAF. Aturan lapangan:
//   - "Tidak Ditemukan": foto lokasi kosong (kind foto_lokasi_kosong
//     pada rujukan opname/<no sesi> untuk aset ini) WAJIB-BERSYARAT —
//     tanpa foto, klaim "tidak ada" tidak dapat dipertanggungjawabkan.
//   - "Selisih Kondisi": kondisi fisik yang ditemukan wajib diisi dan
//     kondisi barang di data diperbarui DENGAN catatan di log (bukan
//     edit diam-diam): nilai sebelum → sesudah tercatat.
//   - Pemeriksa dicatat per baris — baris yang sama boleh ditandai
//     ulang petugas lain selama sesi masih Draf (pekerjaan berganti shift).
func (s *M4Service) TandaiPeriksa(actor *util.Claims, sessionID int64, in MarkOpnameInput) (*models.OpnameSession, error) {
	sess, err := s.Opname.FindByID(actor.CompanyID, sessionID)
	if err != nil {
		return nil, err
	}
	if sess == nil {
		return nil, ErrTidakKetemu{"sesi opname tidak ditemukan"}
	}
	if sess.Status != "Draf" {
		return nil, ErrValidasi{"sesi sudah Final — hasil pemeriksaan tidak dapat diubah lagi"}
	}
	row, err := s.Opname.FindItem(sessionID, in.ItemID)
	if err != nil {
		return nil, err
	}
	if row == nil {
		return nil, ErrValidasi{"barang itu tidak ada dalam daftar periksa sesi ini"}
	}
	it, err := s.Items.FindByID(actor.CompanyID, in.ItemID)
	if err != nil || it == nil {
		return nil, ErrTidakKetemu{"barang tidak ditemukan"}
	}
	if ScopeOf(actor) != nil && it.UnitID != *ScopeOf(actor) {
		return nil, ErrDiLuarCakupan
	}

	var bukti *models.Evidence
	switch in.Result {
	case "Ditemukan":
		// Foto temuan dipakai bila ada (tidak wajib untuk barang yang
		// ditemukan dalam kondisi sesuai data).
		bukti, _ = s.Evidence.FindKindForAsset(actor.CompanyID, "opname", sess.OpnameNo, "foto_temuan_opname", it.Code)
	case "Tidak Ditemukan":
		ev, err := s.Evidence.FindKindForAsset(actor.CompanyID, "opname", sess.OpnameNo, "foto_lokasi_kosong", it.Code)
		if err != nil {
			return nil, err
		}
		if ev == nil {
			return nil, ErrValidasi{"barang dinyatakan tidak ditemukan — foto lokasi kosong (tempat seharusnya barang berada) wajib diunggah untuk " + it.Code}
		}
		bukti = ev
	case "Selisih Kondisi":
		if strings.TrimSpace(in.ConditionFound) == "" {
			return nil, ErrValidasi{"kondisi yang ditemukan wajib diisi untuk hasil Selisih Kondisi"}
		}
		bukti, _ = s.Evidence.FindKindForAsset(actor.CompanyID, "opname", sess.OpnameNo, "foto_temuan_opname", it.Code)
		// Kondisi master diperbarui mengikuti temuan fisik — tercatat
		// sebagai perubahan sebelum → sesudah di log aktivitas.
		if in.ConditionFound != it.Condition {
			old := it.Condition
			if err := s.Items.SetItemCondition(actor.CompanyID, it.ID, in.ConditionFound); err != nil {
				return nil, err
			}
			s.log(actor, "OPNAME_CONDITION", "items", it.Code,
				fmt.Sprintf("Opname %s: kondisi %s diperbarui dari temuan fisik — kondisi: %s → %s", sess.OpnameNo, it.Code, old, in.ConditionFound))
		}
	default:
		return nil, ErrValidasi{"hasil harus Ditemukan, Tidak Ditemukan, atau Selisih Kondisi"}
	}

	row.CheckStatus = in.Result
	row.ConditionFound = in.ConditionFound
	row.Note = in.Note
	if bukti != nil {
		row.EvidenceID = &bukti.ID
	}
	row.CheckedBy = actor.Name
	row.CheckedAt = time.Now().Format("2006-01-02 15:04")
	if err := s.Opname.UpdateItem(row); err != nil {
		return nil, err
	}
	s.log(actor, "OPNAME_CHECK", "opname", sess.OpnameNo,
		fmt.Sprintf("Memeriksa %s pada opname %s: hasil %s%s", it.Code, sess.OpnameNo, in.Result,
			map[bool]string{true: " (kondisi ditemukan: " + in.ConditionFound + ")", false: ""}[in.ConditionFound != ""]))
	return s.DetailSesi(actor.CompanyID, sessionID)
}

// FinalisasiSesi menutup sesi: semua baris wajib sudah diperiksa, lalu
// Berita Acara Opname terbit (nomor BAO). Setiap selisih menjadi
// TINDAK LANJUT resmi — usulan penghapusan yang berjalan lewat mesin
// persetujuan generik M3 (dua jenjang, BA Penghapusan terbit dari
// sana) — TIDAK ada penyesuaian/ penghapusan diam-diam di sini:
//   - Tidak Ditemukan            → usulan penghapusan alasan "Hilang"
//   - Selisih Kondisi rusak berat → usulan penghapusan alasan "Rusak Berat"
//
// Selisih kondisi ringan (mis. "Rusak Ringan", "Perlu Perbaikan") cukup
// tercatat sebagai pembaruan kondisi + log, tanpa usulan penghapusan.
func (s *M4Service) FinalisasiSesi(actor *util.Claims, sessionID int64) (*models.OpnameSession, error) {
	sess, err := s.DetailSesi(actor.CompanyID, sessionID)
	if err != nil || sess == nil {
		return nil, ErrTidakKetemu{"sesi opname tidak ditemukan"}
	}
	if sess.Status != "Draf" {
		return nil, ErrValidasi{"sesi sudah Final (BA " + sess.BANo + ")"}
	}
	if sess.Stats.Checked < sess.Stats.Total {
		return nil, ErrValidasi{fmt.Sprintf("sesi belum dapat difinalisasi: %d dari %d barang belum diperiksa",
			sess.Stats.Total-sess.Stats.Checked, sess.Stats.Total)}
	}
	baNo, err := s.Opname.NextBANo(actor.CompanyID, time.Now().Year())
	if err != nil {
		return nil, err
	}
	raw, err := s.Opname.FindByID(actor.CompanyID, sessionID)
	if err != nil {
		return nil, err
	}
	raw.Status = "Final"
	raw.BANo = baNo
	raw.FinalizedBy = actor.Name
	raw.FinalizedAt = time.Now().Format("2006-01-02 15:04")
	// Klaim atomik Draf → Final SEBELUM tindak lanjut dibuat:
	// finalisasi ganda bersamaan hanya dimenangkan satu; yang kalah
	// berhenti di sini dan tidak membuat usulan penghapusan ganda.
	menang, err := s.Opname.UpdateSessionBilaStatus(raw, "Draf")
	if err != nil {
		return nil, err
	}
	if !menang {
		return nil, ErrValidasi{"sesi ini baru saja difinalisasi oleh permintaan lain — muat ulang daftar"}
	}
	s.log(actor, "OPNAME_FINAL", "opname", sess.OpnameNo,
		fmt.Sprintf("Memfinalisasi opname %s — Berita Acara Opname %s terbit (%d barang diperiksa, %d selisih)",
			sess.OpnameNo, baNo, sess.Stats.Total, sess.Stats.Discrepancy))

	// Tindak lanjut selisih → usulan penghapusan lewat mesin M3.
	followUps := []string{}
	for _, row := range sess.Items {
		alasan := ""
		switch {
		case row.CheckStatus == "Tidak Ditemukan":
			alasan = "Hilang"
		case row.CheckStatus == "Selisih Kondisi" && row.ConditionFound == "Rusak Berat":
			alasan = "Rusak Berat"
		}
		if alasan == "" {
			continue
		}
		it, err := s.Items.FindByID(actor.CompanyID, row.ItemID)
		if err != nil || it == nil || it.Status == "Dihapuskan" {
			continue
		}
		if aktif, err := s.Disposals.FindActiveByItem(actor.CompanyID, it.ID); err == nil && aktif != nil {
			followUps = append(followUps, aktif.DisposalNo+" (sudah berjalan)")
			continue
		}
		no, err := s.Disposals.NextDisposalNo(actor.CompanyID, time.Now().Year())
		if err != nil {
			return nil, err
		}
		d := &models.Disposal{
			CompanyID:  actor.CompanyID,
			DisposalNo: no, ItemID: it.ID, ItemCode: it.Code, Reason: alasan,
			Note: fmt.Sprintf("Tindak lanjut Berita Acara Opname %s (sesi %s): %s", baNo, sess.OpnameNo,
				map[bool]string{true: "barang tidak ditemukan saat pemeriksaan fisik", false: "kondisi ditemukan Rusak Berat saat opname"}[alasan == "Hilang"]),
			BookValue: nilaiBukuItem(it), Status: "Menunggu Persetujuan",
			EvidenceLast: row.EvidenceID, CreatedBy: actor.Name,
		}
		did, err := s.Disposals.Insert(d)
		if err != nil {
			return nil, err
		}
		d.ID = did
		a, err := s.Engine.Buat(actor, "Penghapusan", "disposals", did,
			fmt.Sprintf("Penghapusan %s — %s (%s, dari Opname %s)", it.Code, it.Name, alasan, baNo),
			d.BookValue)
		if err != nil {
			return nil, err
		}
		d.ApprovalID = &a.ID
		if err := s.Disposals.Update(d); err != nil {
			return nil, err
		}
		followUps = append(followUps, d.DisposalNo+" / "+a.ApprovalNo)
		s.log(actor, "OPNAME_FOLLOWUP", "disposals", d.DisposalNo,
			fmt.Sprintf("Selisih opname %s untuk %s menjadi usulan penghapusan %s (pengajuan %s) — menunggu persetujuan berjenjang",
				sess.OpnameNo, it.Code, d.DisposalNo, a.ApprovalNo))
	}
	out, err := s.DetailSesi(actor.CompanyID, sessionID)
	if err != nil {
		return nil, err
	}
	out.FollowUps = followUps
	return out, nil
}

// ---------------- Laporan resmi (dihitung dari data) ----------------

// activeItems memuat barang dalam cakupan pemanggil, tanpa yang sudah
// dihapuskan — basis semua laporan resmi.
func (s *M4Service) activeItems(actor *util.Claims, f repository.ItemFilter) ([]models.Item, error) {
	f.CompanyID = actor.CompanyID
	f.ScopeUnitID = ScopeOf(actor)
	items, err := s.Items.List(f)
	if err != nil {
		return nil, err
	}
	out := []models.Item{}
	for i := range items {
		if items[i].Status == "Dihapuskan" {
			continue
		}
		out = append(out, *s.ItemSvc.Enrich(&items[i]))
	}
	return out, nil
}

// LaporanKIB menyusun Kartu Inventaris Barang (opsional per kategori).
func (s *M4Service) LaporanKIB(actor *util.Claims, kategori string) (*models.KIBReport, error) {
	items, err := s.activeItems(actor, repository.ItemFilter{Category: kategori})
	if err != nil {
		return nil, err
	}
	rep := &models.KIBReport{Rows: items, Category: kategori, Count: len(items)}
	for _, it := range items {
		rep.TotalAcquisition += it.AcquisitionValue
		rep.TotalBook += it.BookValue
	}
	return rep, nil
}

// LaporanDBR menyusun Daftar Barang per Ruangan/lokasi: penanggung
// jawab dari kolom lokasi, atau — bila kosong — penanggung jawab
// terbanyak dari barang yang tercatat di lokasi itu.
func (s *M4Service) LaporanDBR(actor *util.Claims) ([]models.DBRRoom, error) {
	locs, err := s.Items.ListLocations(actor.CompanyID)
	if err != nil {
		return nil, err
	}
	scope := ScopeOf(actor)
	out := []models.DBRRoom{}
	for _, loc := range locs {
		if scope != nil && loc.UnitID != *scope {
			continue
		}
		items, err := s.activeItems(actor, repository.ItemFilter{Location: loc.Code})
		if err != nil {
			return nil, err
		}
		pj := loc.Custodian
		if pj == "" && len(items) > 0 {
			hitung := map[string]int{}
			for _, it := range items {
				hitung[it.Custodian]++
			}
			terbanyak := 0
			for nama, n := range hitung {
				if n > terbanyak {
					terbanyak, pj = n, nama
				}
			}
		}
		out = append(out, models.DBRRoom{
			Location: loc, Custodian: pj, Count: len(items), Items: items,
		})
	}
	return out, nil
}

// LaporanSemesteran menyusun rekap satu semester: keadaan aset aktif
// per kategori & kondisi, serta gerak periode itu (penerimaan, mutasi
// yang dieksekusi, penghapusan yang BA-nya terbit, peminjaman baru).
// Periode dibandingkan sebagai awalan teks tanggal "YYYY-MM" karena
// seluruh tanggal sistem disimpan sebagai teks ISO.
func (s *M4Service) LaporanSemesteran(actor *util.Claims, tahun, semester int) (*models.SemesterReport, error) {
	if tahun <= 0 {
		tahun = time.Now().Year()
	}
	if semester != 1 && semester != 2 {
		if time.Now().Month() <= 6 {
			semester = 1
		} else {
			semester = 2
		}
	}
	bulanAwal, bulanAkhir := 1, 6
	label := "Januari–Juni"
	if semester == 2 {
		bulanAwal, bulanAkhir = 7, 12
		label = "Juli–Desember"
	}
	inPeriod := func(tgl string) bool {
		if len(tgl) < 7 {
			return false
		}
		var y, m int
		if _, err := fmt.Sscanf(tgl[:7], "%d-%d", &y, &m); err != nil {
			return false
		}
		return y == tahun && m >= bulanAwal && m <= bulanAkhir
	}

	items, err := s.activeItems(actor, repository.ItemFilter{})
	if err != nil {
		return nil, err
	}
	rep := &models.SemesterReport{
		Year: tahun, Semester: semester,
		PeriodLabel: fmt.Sprintf("Semester %d Tahun %d (%s)", semester, tahun, label),
		ByCondition: map[string]int{},
		ByCategory:  []models.CategoryAggregate{},
	}
	catIdx := map[string]int{}
	for _, it := range items {
		rep.TotalItems++
		rep.TotalBook += it.BookValue
		rep.ByCondition[it.Condition]++
		idx, ok := catIdx[it.Category]
		if !ok {
			rep.ByCategory = append(rep.ByCategory, models.CategoryAggregate{Category: it.Category})
			idx = len(rep.ByCategory) - 1
			catIdx[it.Category] = idx
		}
		rep.ByCategory[idx].Count++
		rep.ByCategory[idx].AcquisitionValue += it.AcquisitionValue
		rep.ByCategory[idx].BookValue += it.BookValue
	}
	if grs, err := s.GRs.List(actor.CompanyID); err == nil {
		for _, g := range grs {
			if inPeriod(g.CreatedAt) {
				rep.ReceiptsCount++
				rep.ReceiptsQty += g.QtyReceived
			}
		}
	}
	if muts, err := s.Mutations.List(actor.CompanyID); err == nil {
		for _, m := range muts {
			if m.Status == "Dieksekusi" && inPeriod(m.ExecutedAt) {
				rep.MutationsCount++
				if rows, err := s.Mutations.Items(m.ID); err == nil {
					rep.MutationsItems += len(rows)
				}
			}
		}
	}
	if disps, err := s.Disposals.List(actor.CompanyID); err == nil {
		for _, d := range disps {
			if d.BANo != "" && inPeriod(d.CreatedAt) {
				rep.DisposalsCount++
				rep.DisposalsValue += d.BookValue
			}
		}
	}
	if loans, err := s.Loans.List(actor.CompanyID); err == nil {
		for _, l := range loans {
			if inPeriod(l.CreatedAt) {
				rep.LoansCount++
			}
		}
	}
	return rep, nil
}

// LaporanPenyusutan menyusun rincian penyusutan garis lurus per barang:
// penyusutan per tahun dibulatkan (nilai perolehan / umur ekonomis),
// akumulasi = perolehan − nilai buku (rumus util.NilaiBuku yang sama
// dengan dashboard & KIB — satu sumber kebenaran angka).
func (s *M4Service) LaporanPenyusutan(actor *util.Claims) ([]models.DepreciationRow, error) {
	items, err := s.activeItems(actor, repository.ItemFilter{})
	if err != nil {
		return nil, err
	}
	year := time.Now().Year()
	out := []models.DepreciationRow{}
	for _, it := range items {
		umur := 0
		if it.CategoryRel != nil {
			umur = it.CategoryRel.EconomicLife
		}
		if umur <= 0 {
			umur = util.UmurEkonomis[it.Category]
		}
		if umur <= 0 {
			umur = 5
		}
		pakai := year - it.AcquisitionYear
		if pakai < 0 {
			pakai = 0
		}
		if pakai > umur {
			pakai = umur
		}
		perTahun := int64(math.Round(float64(it.AcquisitionValue) / float64(umur)))
		out = append(out, models.DepreciationRow{
			ItemID: it.ID, ItemCode: it.Code, ItemName: it.Name, Category: it.Category,
			Year: it.AcquisitionYear, Acquisition: it.AcquisitionValue,
			EconomicLife: umur, PerYear: perTahun, YearsUsed: pakai,
			Accumulated: it.AcquisitionValue - it.BookValue, BookValue: it.BookValue,
			RemainingLife: umur - pakai,
		})
	}
	return out, nil
}

// ---------------- Dokumen terbit ----------------

// DaftarDokumen menyusun daftar dokumen resmi yang sudah diterbitkan
// sistem dari tabel pemiliknya masing-masing (BAST, mutasi, penghapusan,
// opname) + pintu masuk laporan. Bukan tabel baru — dokumen adalah
// keadaan entitas pemiliknya.
func (s *M4Service) DaftarDokumen(actor *util.Claims) ([]models.Document, error) {
	docs := []models.Document{}
	if basts, err := s.Basts.List(actor.CompanyID); err == nil {
		for _, b := range basts {
			docs = append(docs, models.Document{
				Kind: "BAST", No: b.BastNo,
				Title: "Serah terima " + b.Kind + " — " + b.ItemCode + " kepada " + b.ToParty,
				Date:  b.BastDate, PrintURL: fmt.Sprintf("/api/v1/basts/%d/print", b.ID),
			})
		}
	}
	if muts, err := s.Mutations.List(actor.CompanyID); err == nil {
		for _, m := range muts {
			if m.BastNo == "" {
				continue
			}
			docs = append(docs, models.Document{
				Kind: "BA Mutasi", No: m.BastNo,
				Title: m.Title + " (" + m.MutationNo + ")",
				Date:  m.ExecutedAt, PrintURL: fmt.Sprintf("/api/v1/mutations/%d/print", m.ID),
			})
		}
	}
	if disps, err := s.Disposals.List(actor.CompanyID); err == nil {
		for _, d := range disps {
			if d.BANo == "" {
				continue
			}
			docs = append(docs, models.Document{
				Kind: "BA Penghapusan", No: d.BANo,
				Title: "Penghapusan " + d.ItemCode + " — " + d.Reason + " (" + d.DisposalNo + ")",
				Date:  d.CreatedAt, PrintURL: fmt.Sprintf("/api/v1/disposals/%d/print", d.ID),
			})
		}
	}
	if sessions, err := s.Opname.List(actor.CompanyID, "Final"); err == nil {
		for _, sn := range sessions {
			docs = append(docs, models.Document{
				Kind: "BA Opname", No: sn.BANo,
				Title: sn.Title + " (" + sn.OpnameNo + ")",
				Date:  sn.FinalizedAt, PrintURL: fmt.Sprintf("/api/v1/opname/%d/print", sn.ID),
			})
		}
	}
	docs = append(docs,
		models.Document{Kind: "Laporan", No: "KIB", Title: "Kartu Inventaris Barang", PrintURL: "/api/v1/reports/kib/print"},
		models.Document{Kind: "Laporan", No: "DBR", Title: "Daftar Barang Ruangan", PrintURL: "/api/v1/reports/dbr/print"},
		models.Document{Kind: "Laporan", No: "Semesteran", Title: "Laporan Rekap Semesteran", PrintURL: "/api/v1/reports/semester/print"},
		models.Document{Kind: "Laporan", No: "Penyusutan", Title: "Rincian Penyusutan per Barang", PrintURL: "/api/v1/reports/penyusutan/print"},
	)
	return docs, nil
}

// ---------------- Scan QR ----------------

// potongKode memangkas kode untuk pesan error: kode hasil pindai/
// ketik dapat berisi ribuan karakter dan tidak boleh menggembungkan
// respons error (temuan ronde review).
func potongKode(kode string) string {
	if len(kode) > 50 {
		return kode[:50] + "…"
	}
	return kode
}

// ScanLookup mencari barang dari kode aset (payload QR label M2 =
// kode aset persis) dan menghitung aksi cepat yang BOLEH dilakukan
// peran pemanggil — dihitung di backend agar klien lain (aplikasi HP)
// mendapat aturan yang sama, bukan menebak dari tampilan.
func (s *M4Service) ScanLookup(actor *util.Claims, kode string) (*models.ScanResult, error) {
	kode = strings.TrimSpace(kode)
	if kode == "" {
		return nil, ErrValidasi{"kode aset kosong — pindai QR atau ketik kode aset"}
	}
	it, err := s.Items.FindByCode(actor.CompanyID, kode)
	if err != nil {
		return nil, err
	}
	if it == nil {
		return nil, ErrTidakKetemu{"kode aset tidak dikenal: " + potongKode(kode)}
	}
	if ScopeOf(actor) != nil && it.UnitID != *ScopeOf(actor) {
		return nil, ErrDiLuarCakupan
	}
	res := &models.ScanResult{Item: s.ItemSvc.Enrich(it), Actions: []string{"detail"}}
	// Aksi cepat dihitung dari IZIN efektif pemanggil (RBAC dinamis),
	// bukan lagi daftar nama peran: memberi/mencabut izin di matriks
	// langsung mengubah aksi yang ditawarkan halaman Scan.
	if actorHas(actor, "loans.create") && it.Status != "Dihapuskan" && it.Status != "Dipinjam" {
		res.Actions = append(res.Actions, "ajukan_pinjam")
	}
	if actorHas(actor, "scan.report") && it.Status != "Dihapuskan" {
		res.Actions = append(res.Actions, "lapor_rusak")
	}
	if sess, err := s.Opname.ActiveDraftForItem(actor.CompanyID, it.ID); err == nil && sess != nil {
		if actorHas(actor, "opname.mark") {
			res.Actions = append(res.Actions, "tandai_opname")
			res.OpnameID = sess.ID
			res.OpnameNo = sess.OpnameNo
		}
	}
	if it.Status == "Menunggu Pelabelan" && actorHas(actor, "labels.verify") {
		res.Actions = append(res.Actions, "verifikasi_label")
	}
	return res, nil
}

// LaporRusak mencatat laporan kerusakan dari lapangan (scan QR):
// baris log aktivitas + notifikasi internal ke Admin Inventaris.
// Laporan TIDAK mengubah data barang — petugas yang menindaklanjuti
// (membuka tiket perawatan bergerbang foto seperti biasa).
func (s *M4Service) LaporRusak(actor *util.Claims, kode, catatan string) (*models.Item, error) {
	it, err := s.Items.FindByCode(actor.CompanyID, strings.TrimSpace(kode))
	if err != nil {
		return nil, err
	}
	if it == nil {
		return nil, ErrTidakKetemu{"kode aset tidak dikenal: " + potongKode(kode)}
	}
	if it.Status == "Dihapuskan" {
		return nil, ErrValidasi{"barang ini sudah dihapuskan"}
	}
	s.log(actor, "LAPOR_RUSAK", "items", it.Code,
		fmt.Sprintf("Laporan rusak dari scan QR untuk %s (%s): %s", it.Code, it.Name, catatan))
	if s.Notif != nil {
		_, _ = s.Notif.Emit(actor.CompanyID, "laporan_rusak",
			"Laporan barang rusak — "+it.Code,
			fmt.Sprintf("%s (%s) dilaporkan %s dari lapangan: %s", it.Code, it.Name, actor.Name, catatan),
			"items", it.Code)
	}
	return s.ItemSvc.Enrich(it), nil
}

// ---------------- Denah & Ruangan ----------------

// Denah menyusun hierarki gedung → lantai → ruangan (+ jumlah barang
// aktif per ruangan) dan daftar gudang + zona — bahan visual denah.
func (s *M4Service) Denah(actor *util.Claims) (map[string]any, error) {
	buildings, err := s.Master.ListBuildings(actor.CompanyID)
	if err != nil {
		return nil, err
	}
	floors, err := s.Master.ListFloors(actor.CompanyID)
	if err != nil {
		return nil, err
	}
	rooms, err := s.Master.ListRooms(actor.CompanyID)
	if err != nil {
		return nil, err
	}
	scope := ScopeOf(actor)
	counts := map[string]int{}
	if items, err := s.Items.List(repository.ItemFilter{CompanyID: actor.CompanyID, ScopeUnitID: scope}); err == nil {
		for _, it := range items {
			if it.Status != "Dihapuskan" {
				counts[it.LocationCode]++
			}
		}
	}
	namaGedung := map[int64]string{}
	for _, b := range buildings {
		namaGedung[b.ID] = b.Name
	}
	var denah []models.FloorplanFloor
	for _, f := range floors {
		fp := models.FloorplanFloor{
			BuildingID: f.BuildingID, BuildingName: namaGedung[f.BuildingID],
			FloorID: f.ID, FloorName: f.Name, Rooms: []models.Room{},
		}
		for _, rm := range rooms {
			if rm.FloorID != f.ID {
				continue
			}
			if scope != nil && rm.UnitID != *scope {
				continue
			}
			cp := rm
			cp.ItemCount = counts[rm.Code]
			fp.Rooms = append(fp.Rooms, cp)
		}
		if len(fp.Rooms) > 0 {
			denah = append(denah, fp)
		}
	}
	if denah == nil {
		denah = []models.FloorplanFloor{}
	}
	warehouses, err := s.Master.ListWarehouses(actor.CompanyID)
	if err != nil {
		return nil, err
	}
	for i := range warehouses {
		zones, err := s.Master.ListZones(actor.CompanyID, warehouses[i].ID)
		if err == nil {
			warehouses[i].Zones = zones
		}
		warehouses[i].ItemCount = counts[warehouses[i].Code]
	}
	return map[string]any{"lantai": denah, "gudang": warehouses}, nil
}
