package service

// Mesin persetujuan berjenjang generik (M3) — dipakai peminjaman, mutasi/
// migrasi, penghapusan, dan (bila relevan) serah terima.
//
// Kenapa mesinnya di service, bukan di UI atau handler?
//   - PEMISAHAN TUGAS adalah aturan keamanan: pengusul tidak boleh
//     menyetujui usulannya sendiri. Bila aturan itu hanya "tombol
//     disembunyikan di UI", pemanggil API lain (atau UI yang diubah)
//     dapat melewatinya. Di service, aturan berlaku untuk SEMUA
//     pemanggil — persis pelajaran kasus prototipe APR-2026-013, di mana
//     usulan Bagas dikunci walau ia sendiri yang masuk ke antrean.
//   - Jenjang juga aturan bisnis: berapa jenjang & siapa penanggungnya
//     ditentukan dari JENIS pengajuan + NILAI-nya (lihat
//     TahapanPersetujuan), bukan dari layar yang sedang dibuka.
//
// Mesin ini hanya mengubah keadaan pengajuan + mencatat keputusan per
// jenjang (approval_actions) & log aktivitas. Efek samping ke entitas
// pemilik (peminjaman di-checkout, batch mutasi dieksekusi, BA
// penghapusan terbit) dilakukan service pemilik setelah mesin menyatakan
// keputusan FINAL — supaya satu aturan jenjang, banyak efek.

import (
	"errors"
	"fmt"
	"time"

	"inventrack/backend/internal/models"
	"inventrack/backend/internal/repository"
	"inventrack/backend/internal/util"
)

// AmbangNilaiTinggi adalah nilai BAWAAN batas nilai buku total (Rp)
// yang membuat mutasi naik satu jenjang tambahan hingga Owner
// sebagai persetujuan akhir. Sejak Paket Dinamis nilai efektifnya
// adalah pengaturan "approval.threshold_nilai_tinggi" yang dapat
// diubah Owner — konstanta ini hanya nilai bawaannya (dan
// cadangan bila pengaturan tak terbaca).
const AmbangNilaiTinggi int64 = 25_000_000

// ErrTerlarang: peran/identitas pemanggil melarang aksi ini (dipetakan
// handler ke HTTP 403) — dipakai pemisahan tugas & salah jenjang.
type ErrTerlarang struct{ Msg string }

func (e ErrTerlarang) Error() string { return e.Msg }

// AturanJenjang adalah potret aturan persetujuan yang berlaku pada
// satu momen: ambang nilai + jumlah jenjang dasar per jenis pengajuan.
// Sejak Paket Dinamis aturan ini dibaca dari PENGATURAN
// (SettingsService.AturanJenjang) setiap pengajuan dibuat — bukan lagi
// konstanta. AturanBawaan mereproduksi perilaku hardcoded sebelumnya.
type AturanJenjang struct {
	AmbangNilaiTinggi  int64
	JenjangPeminjaman  int
	JenjangMutasi      int
	JenjangPenghapusan int
}

// AturanBawaan: ambang Rp25 juta, peminjaman 1 jenjang, mutasi 1
// jenjang, penghapusan 2 jenjang (perilaku sebelum Paket Dinamis).
var AturanBawaan = AturanJenjang{
	AmbangNilaiTinggi:  AmbangNilaiTinggi,
	JenjangPeminjaman:  1,
	JenjangMutasi:      1,
	JenjangPenghapusan: 2,
}

// batasiJenjang menahan jumlah jenjang pada rentang sah 1–3.
func batasiJenjang(n int) int {
	if n < 1 {
		return 1
	}
	if n > 3 {
		return 3
	}
	return n
}

// TahapanDenganAturan menentukan jumlah jenjang satu pengajuan dari
// aturan yang diberikan:
//   - Peminjaman & Serah Terima: jenjang dasar peminjaman.
//   - Mutasi: jenjang dasar mutasi, DITAMBAH satu jenjang (maks 3)
//     bila total nilai buku barang yang dimutasi ≥ ambang.
//   - Penghapusan: jenjang dasar penghapusan — aset keluar dari buku
//     secara permanen, dan jenjang terakhirnya selalu Owner
//     (lihat peranJenjangUntuk).
func TahapanDenganAturan(jenis string, totalNilai int64, a AturanJenjang) int {
	switch jenis {
	case "Penghapusan":
		return batasiJenjang(a.JenjangPenghapusan)
	case "Mutasi":
		n := batasiJenjang(a.JenjangMutasi)
		if totalNilai >= a.AmbangNilaiTinggi && n < 3 {
			n++
		}
		return n
	default: // Peminjaman, Serah Terima
		return batasiJenjang(a.JenjangPeminjaman)
	}
}

// TahapanPersetujuan adalah perilaku bawaan (aturan hardcoded lama) —
// dipertahankan sebagai pembanding & dipakai tes; jalur produksi
// memakai TahapanDenganAturan dengan aturan dari pengaturan.
func TahapanPersetujuan(jenis string, totalNilai int64) int {
	return TahapanDenganAturan(jenis, totalNilai, AturanBawaan)
}

// peranJenjangUntuk mengembalikan peran penanggung satu jenjang:
// jenjang terakhir pengajuan multi-jenjang dipegang Owner
// (persetujuan akhir); KHUSUS Penghapusan, jenjang terakhir selalu
// Owner berapapun jumlah jenjangnya — penghapusan tidak pernah
// tuntas tanpa persetujuan akhir Owner, sekalipun jumlah
// jenjangnya disetel menjadi 1. Jenjang lain dipegang Pimpinan.
func peranJenjangUntuk(jenis string, jenjang, total int) string {
	if jenjang == total && (total > 1 || jenis == "Penghapusan") {
		return models.RoleOwner
	}
	return models.RolePimpinan
}

// izinBolehMemutus (RBAC dinamis): sejak pembagian izin hidup di
// database, penanggung jenjang dinyatakan sebagai IZIN, bukan nama
// peran — jenjang biasa mensyaratkan approvals.decide; jenjang akhir
// yang menjadi persetujuan akhir (multi-jenjang, atau penghapusan)
// mensyaratkan approvals.decide_final. Pada matriks bawaan ini persis
// perilaku lama: Pimpinan memegang decide, Owner memegang
// keduanya. Nama peran pada CurrentRole kini hanya LABEL tampil
// jenjang (peranJenjangUntuk), bukan penegakan.
func izinBolehMemutus(a *models.Approval, actor *util.Claims) bool {
	if a.Stage == a.StagesTotal && (a.StagesTotal > 1 || a.Kind == "Penghapusan") {
		return actorHas(actor, "approvals.decide_final")
	}
	return actorHas(actor, "approvals.decide")
}

// ApprovalEngine menjalankan mesin jenjang di atas ApprovalRepo.
type ApprovalEngine struct {
	Approvals *repository.ApprovalRepo
	Logs      *repository.LogRepo
	// Notif (M4, opsional): setiap pengajuan baru memicu outbox
	// "persetujuan_menunggu". Nil aman — mesin tetap jalan tanpa notifikasi.
	Notif *NotifService
	// Settings (Paket Dinamis, opsional): aturan jenjang & ambang
	// dibaca dari pengaturan. Nil → AturanBawaan (perilaku lama).
	Settings *SettingsService
}

// aturan mengembalikan aturan jenjang efektif TENANT tertentu
// (pengaturan kini milik perusahaan — SaaS Fase 1).
func (e *ApprovalEngine) aturan(companyID int64) AturanJenjang {
	if e.Settings != nil {
		return e.Settings.Untuk(companyID).AturanJenjang()
	}
	return AturanBawaan
}

func (e *ApprovalEngine) log(actor *util.Claims, action, entityID, desc string) {
	_ = e.Logs.Insert(models.ActivityLog{
		CompanyID: actor.CompanyID,
		UserID:    &actor.UserID, UserName: actor.Name, Action: action,
		Entity: "approvals", EntityID: entityID, Description: desc,
	})
}

// Buat membuat pengajuan baru: nomor APR otomatis, jenjang dihitung dari
// jenis + nilai, status awal "Menunggu" pada jenjang pertama.
func (e *ApprovalEngine) Buat(actor *util.Claims, jenis, refType string, refID int64,
	judul string, totalNilai int64) (*models.Approval, error) {

	no, err := e.Approvals.NextApprovalNo(actor.CompanyID, time.Now().Year())
	if err != nil {
		return nil, err
	}
	// POTRET ATURAN (Paket Dinamis): jumlah jenjang dihitung dari
	// pengaturan yang berlaku SAAT pengajuan dibuat dan disimpan di
	// baris pengajuan (StagesTotal). Perubahan pengaturan sesudahnya
	// hanya memengaruhi pengajuan BARU — pengajuan berjalan tidak
	// pernah dihitung ulang.
	total := TahapanDenganAturan(jenis, totalNilai, e.aturan(actor.CompanyID))
	a := &models.Approval{
		CompanyID:  actor.CompanyID,
		ApprovalNo: no, Kind: jenis, RefType: refType, RefID: refID,
		Title: judul, ApplicantID: actor.UserID, Applicant: actor.Name,
		ApplicantUnit: actor.UnitID, TotalValue: totalNilai,
		Stage: 1, StagesTotal: total, CurrentRole: peranJenjangUntuk(jenis, 1, total),
		Status: "Menunggu",
	}
	id, err := e.Approvals.Insert(a)
	if err != nil {
		return nil, err
	}
	a.ID = id
	e.log(actor, "APPROVAL_CREATE", a.ApprovalNo,
		fmt.Sprintf("Mengajukan %s: %s (jenjang %d dari %d — %s)", jenis, judul, 1, total, a.CurrentRole))
	e.Notif.EmitPersetujuan(a) // M4: outbox persetujuan menunggu (nil aman)
	return a, nil
}

// HasilPutusan merangkum keluaran satu keputusan jenjang.
type HasilPutusan struct {
	Final   bool // true bila keputusan ini mengakhiri pengajuan sebagai Disetujui
	Ditolak bool
}

// Putuskan menerapkan satu keputusan pada jenjang berjalan.
//
// Urutan pemeriksaan disengaja:
//  1. Pengajuan harus masih "Menunggu".
//  2. PEMISAHAN TUGAS: pengusul tidak dapat memutus usulannya sendiri —
//     diperiksa SEBELUM peran, supaya pesannya tegas & tidak bocor lewat
//     jalur peran mana pun (walau pengusul adalah Pimpinan/Super Admin).
//  3. Peran pemanggil harus penanggung jenjang berjalan.
//  4. Penolakan wajib beralasan.
//
// Efek per keputusan: menyetujui di jenjang bukan-akhir menaikkan
// jenjang; menyetujui di jenjang akhir menutup sebagai "Disetujui";
// menolak di jenjang mana pun menutup sebagai "Ditolak". Setiap langkah
// dicatat di approval_actions + log aktivitas.
func (e *ApprovalEngine) Putuskan(actor *util.Claims, a *models.Approval, setuju bool, catatan string) (HasilPutusan, error) {
	if a.Status != "Menunggu" {
		return HasilPutusan{}, ErrValidasi{"pengajuan sudah diputus (status: " + a.Status + ")"}
	}
	if a.ApplicantID == actor.UserID {
		return HasilPutusan{}, ErrTerlarang{
			"Pemisahan tugas: pengusul tidak dapat menyetujui/menolak usulannya sendiri — " +
				"keputusan dialihkan ke pemegang peran pada jenjang ini yang bukan pengusul"}
	}
	// Cakupan unit pemutus (temuan uji manual Fase B): pejabat yang
	// terikat satu unit (claims.UnitID terisi) hanya boleh memutus
	// pengajuan dari unitnya sendiri. Tanpa ini Pimpinan unit A dapat
	// menyetujui mutasi/penghapusan unit B hanya karena perannya cocok.
	if actor.UnitID != nil && (a.ApplicantUnit == nil || *a.ApplicantUnit != *actor.UnitID) {
		return HasilPutusan{}, ErrTerlarang{
			"pengajuan ini berasal dari unit lain — di luar cakupan unit Anda"}
	}
	// Satu orang, satu jenjang (temuan uji manual Fase B): pejabat yang
	// sudah memutus jenjang sebelumnya tidak boleh memutus jenjang
	// berikutnya pada pengajuan yang sama — tanpa ini satu Owner
	// dapat menuntaskan penghapusan dua jenjang sendirian dan
	// pengendalian berjenjang runtuh menjadi satu orang.
	if acts, err := e.Approvals.ListActions(a.ID); err == nil {
		for _, ac := range acts {
			if ac.ActorID == actor.UserID {
				return HasilPutusan{}, ErrTerlarang{
					"Anda sudah memutus jenjang sebelumnya pada pengajuan ini — " +
						"jenjang berikutnya wajib diputus pejabat yang berbeda"}
			}
		}
	}
	// Izin gabungan (peran utama + tambahan, dari database) menentukan
	// boleh/tidaknya memutus — tetapi pemisahan tugas di atas sudah
	// memeriksa IDENTITAS pengusul, jadi izin gabungan tidak pernah
	// menjadi jalan menyetujui usulan sendiri.
	if !izinBolehMemutus(a, actor) {
		return HasilPutusan{}, ErrTerlarang{
			"jenjang ini tanggung jawab " + a.CurrentRole + " — peran Anda (" + actor.Role + ") tidak memiliki izin memutusnya"}
	}
	if !setuju && catatan == "" {
		return HasilPutusan{}, ErrValidasi{"alasan penolakan wajib diisi"}
	}

	keputusan := "Ditolak"
	if setuju {
		keputusan = "Disetujui"
	}
	now := time.Now().Format("2006-01-02 15:04")
	act := &models.ApprovalAction{
		ApprovalID: a.ID, Stage: a.Stage, ActorID: actor.UserID,
		Actor: actor.Name, ActorRole: actor.Role, Decision: keputusan, Note: catatan,
	}
	if err := e.Approvals.InsertAction(act); err != nil {
		return HasilPutusan{}, err
	}
	a.LastDecidedBy = actor.Name
	a.LastDecidedAt = now

	// klaim menerapkan transisi keadaan pengajuan sebagai KLAIM
	// ATOMIK pada jenjang yang dibaca pemanggil (stageHarapan): bila
	// permintaan lain sudah memutus jenjang yang sama lebih dulu,
	// klaim gagal — catatan keputusan barusan dibatalkan lagi dan
	// putusan ini ditolak sebagai keputusan ganda (temuan ronde
	// review: dua putusan akhir paralel sama-sama tercatat 200 dan
	// jenjang akhir terputus dua kali).
	stageHarapan := act.Stage
	klaim := func() error {
		ok, err := e.Approvals.UpdateBilaJenjang(a, stageHarapan)
		if err != nil {
			return err
		}
		if !ok {
			_ = e.Approvals.DeleteAction(act.ID)
			return ErrValidasi{"pengajuan ini baru saja diputus pada jenjang yang sama oleh permintaan lain — keputusan ganda ditolak; muat ulang antrean"}
		}
		return nil
	}

	if !setuju {
		a.Status = "Ditolak"
		a.RejectReason = catatan
		if err := klaim(); err != nil {
			return HasilPutusan{}, err
		}
		e.log(actor, "APPROVAL_REJECT", a.ApprovalNo,
			fmt.Sprintf("Menolak %s pada jenjang %d: %s — alasan: %s", a.Kind, act.Stage, a.Title, catatan))
		return HasilPutusan{Ditolak: true}, nil
	}

	if a.Stage < a.StagesTotal {
		a.Stage++
		a.CurrentRole = peranJenjangUntuk(a.Kind, a.Stage, a.StagesTotal)
		if err := klaim(); err != nil {
			return HasilPutusan{}, err
		}
		e.log(actor, "APPROVAL_ADVANCE", a.ApprovalNo,
			fmt.Sprintf("Menyetujui %s jenjang %d — naik ke jenjang %d (%s): %s",
				a.Kind, act.Stage, a.Stage, a.CurrentRole, a.Title))
		return HasilPutusan{}, nil
	}

	a.Status = "Disetujui"
	if err := klaim(); err != nil {
		return HasilPutusan{}, err
	}
	e.log(actor, "APPROVAL_APPROVE", a.ApprovalNo,
		fmt.Sprintf("Menyetujui FINAL %s (jenjang %d dari %d): %s", a.Kind, act.Stage, a.StagesTotal, a.Title))
	return HasilPutusan{Final: true}, nil
}

// Ambil memuat pengajuan milik tenant + riwayat keputusannya
// (untuk detail antrean).
func (e *ApprovalEngine) Ambil(companyID, id int64) (*models.Approval, error) {
	a, err := e.Approvals.FindByID(companyID, id)
	if err != nil || a == nil {
		return a, err
	}
	acts, err := e.Approvals.ListActions(id)
	if err != nil {
		return nil, err
	}
	a.Actions = acts
	return a, nil
}

// ErrTidakDitemukan dipakai bersama service M3 untuk objek yang hilang.
var ErrTidakDitemukan = errors.New("data tidak ditemukan")
