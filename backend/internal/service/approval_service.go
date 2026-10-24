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

// AmbangNilaiTinggi adalah batas nilai buku total (Rp) yang membuat
// mutasi wajib naik dua jenjang hingga Super Admin sebagai persetujuan
// akhir. Penghapusan SELALU dua jenjang, berapa pun nilainya.
const AmbangNilaiTinggi int64 = 25_000_000

// ErrTerlarang: peran/identitas pemanggil melarang aksi ini (dipetakan
// handler ke HTTP 403) — dipakai pemisahan tugas & salah jenjang.
type ErrTerlarang struct{ Msg string }

func (e ErrTerlarang) Error() string { return e.Msg }

// TahapanPersetujuan menentukan jumlah jenjang satu pengajuan:
//   - Peminjaman & Serah Terima: 1 jenjang (Pimpinan).
//   - Mutasi: 1 jenjang; menjadi 2 jenjang bila total nilai buku barang
//     yang dimutasi ≥ AmbangNilaiTinggi (Super Admin = persetujuan akhir).
//   - Penghapusan: SELALU 2 jenjang (Pimpinan → Super Admin), karena aset
//     keluar dari buku secara permanen.
func TahapanPersetujuan(jenis string, totalNilai int64) int {
	switch jenis {
	case "Penghapusan":
		return 2
	case "Mutasi":
		if totalNilai >= AmbangNilaiTinggi {
			return 2
		}
		return 1
	default: // Peminjaman, Serah Terima
		return 1
	}
}

// peranJenjang mengembalikan peran penanggung satu jenjang: jenjang
// terakhir pada pengajuan multi-jenjang dipegang Super Admin (persetujuan
// akhir); jenjang lain & pengajuan satu jenjang dipegang Pimpinan.
func peranJenjang(jenjang, total int) string {
	if total > 1 && jenjang == total {
		return models.RoleSuperAdmin
	}
	return models.RolePimpinan
}

// peranBolehMemutus: pada jenjang bukan-akhir, Pimpinan DAN Super Admin
// boleh memutus (Super Admin adalah atasan jenjang); pada jenjang akhir
// multi-jenjang, HANYA Super Admin.
func peranBolehMemutus(a *models.Approval, role string) bool {
	if a.StagesTotal > 1 && a.Stage == a.StagesTotal {
		return role == models.RoleSuperAdmin
	}
	return role == models.RolePimpinan || role == models.RoleSuperAdmin
}

// ApprovalEngine menjalankan mesin jenjang di atas ApprovalRepo.
type ApprovalEngine struct {
	Approvals *repository.ApprovalRepo
	Logs      *repository.LogRepo
	// Notif (M4, opsional): setiap pengajuan baru memicu outbox
	// "persetujuan_menunggu". Nil aman — mesin tetap jalan tanpa notifikasi.
	Notif *NotifService
}

func (e *ApprovalEngine) log(actor *util.Claims, action, entityID, desc string) {
	_ = e.Logs.Insert(models.ActivityLog{
		UserID: &actor.UserID, UserName: actor.Name, Action: action,
		Entity: "approvals", EntityID: entityID, Description: desc,
	})
}

// Buat membuat pengajuan baru: nomor APR otomatis, jenjang dihitung dari
// jenis + nilai, status awal "Menunggu" pada jenjang pertama.
func (e *ApprovalEngine) Buat(actor *util.Claims, jenis, refType string, refID int64,
	judul string, totalNilai int64) (*models.Approval, error) {

	no, err := e.Approvals.NextApprovalNo(time.Now().Year())
	if err != nil {
		return nil, err
	}
	total := TahapanPersetujuan(jenis, totalNilai)
	a := &models.Approval{
		ApprovalNo: no, Kind: jenis, RefType: refType, RefID: refID,
		Title: judul, ApplicantID: actor.UserID, Applicant: actor.Name,
		ApplicantUnit: actor.UnitID, TotalValue: totalNilai,
		Stage: 1, StagesTotal: total, CurrentRole: peranJenjang(1, total),
		Status: "Menunggu",
	}
	id, err := e.Approvals.Insert(a)
	if err != nil {
		return nil, err
	}
	a.ID = id
	e.log(actor, "APPROVAL_CREATE", no,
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
	// berikutnya pada pengajuan yang sama — tanpa ini satu Super Admin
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
	// Peran gabungan (M4): pemegang peran tambahan boleh memutus lewat
	// peran keduanya — tetapi pemisahan tugas di atas sudah memeriksa
	// IDENTITAS pengusul, jadi peran gabungan tidak pernah menjadi
	// jalan menyetujui usulan sendiri.
	if !peranBolehMemutus(a, actor.Role) &&
		!(actor.ExtraRole != "" && peranBolehMemutus(a, actor.ExtraRole)) {
		return HasilPutusan{}, ErrTerlarang{
			"jenjang ini tanggung jawab " + a.CurrentRole + " — peran Anda (" + actor.Role + ") tidak dapat memutusnya"}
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

	if !setuju {
		a.Status = "Ditolak"
		a.RejectReason = catatan
		if err := e.Approvals.Update(a); err != nil {
			return HasilPutusan{}, err
		}
		e.log(actor, "APPROVAL_REJECT", a.ApprovalNo,
			fmt.Sprintf("Menolak %s pada jenjang %d: %s — alasan: %s", a.Kind, act.Stage, a.Title, catatan))
		return HasilPutusan{Ditolak: true}, nil
	}

	if a.Stage < a.StagesTotal {
		a.Stage++
		a.CurrentRole = peranJenjang(a.Stage, a.StagesTotal)
		if err := e.Approvals.Update(a); err != nil {
			return HasilPutusan{}, err
		}
		e.log(actor, "APPROVAL_ADVANCE", a.ApprovalNo,
			fmt.Sprintf("Menyetujui %s jenjang %d — naik ke jenjang %d (%s): %s",
				a.Kind, act.Stage, a.Stage, a.CurrentRole, a.Title))
		return HasilPutusan{}, nil
	}

	a.Status = "Disetujui"
	if err := e.Approvals.Update(a); err != nil {
		return HasilPutusan{}, err
	}
	e.log(actor, "APPROVAL_APPROVE", a.ApprovalNo,
		fmt.Sprintf("Menyetujui FINAL %s (jenjang %d dari %d): %s", a.Kind, act.Stage, a.StagesTotal, a.Title))
	return HasilPutusan{Final: true}, nil
}

// Ambil memuat pengajuan + riwayat keputusannya (untuk detail antrean).
func (e *ApprovalEngine) Ambil(id int64) (*models.Approval, error) {
	a, err := e.Approvals.FindByID(id)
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
