// Package rbac adalah katalog izin InvenTrack dan matriks bawaan
// (default) pembagian izin ke enam peran bawaan.
//
// Sejak migrasi 000006 (RBAC dinamis), PEMBAGIAN izin hidup di database
// (tabel roles + role_permissions) dan dapat diubah Super Admin dari
// aplikasi. Paket ini memegang dua hal yang memang urusan kode:
//  1. KATALOG: izin apa saja yang dikenal sistem (kunci stabil + label
//     Bahasa Indonesia + kelompok modul) — kode yang menegakkan izin
//     harus tahu izin itu ada.
//  2. DEFAULT: pembagian awal enam peran bawaan yang meniru persis
//     penegakan hardcoded era M1–M5 (dipakai seeder, pengisian awal
//     database lama, dan sebagai jalan pintas aman bila baris peran
//     belum ada di database).
//
// Yang TIDAK didinamiskan (invarian, ditegakkan di service tanpa
// memandang matriks): pemisahan tugas per identitas, anti-terkunci
// Super Admin (CoreOwner di bawah), dan cakupan unit sebagai
// wilayah terpisah dari izin.
package rbac

import (
	"sort"
	"strings"
)

// Permission adalah satu izin dalam katalog.
type Permission struct {
	Key   string `json:"kunci"`
	Label string `json:"label"`
	Group string `json:"kelompok"`
}

// MenuKeys adalah kunci menu dalam urutan tampil sidebar
// (19 menu aplikasi + langganan & tiket pengaduan sejak SaaS Fase 1).
var MenuKeys = []string{
	"dashboard", "inventaris", "denah", "gudang", "label", "scan",
	"bast", "peminjaman", "persetujuan", "migrasi", "penghapusan",
	"perawatan", "opname", "laporan", "dokumen", "notifikasi",
	"master", "organisasi", "pengaturan", "langganan", "tiket",
}

// MenuPerm mengembalikan kunci izin penampil menu ("menu.<kunci>").
func MenuPerm(menu string) string { return "menu." + menu }

// Catalog adalah seluruh izin yang dikenal sistem, berkelompok modul.
var Catalog = []Permission{
	// Menu — melihat modul (selaras dengan endpoint baca per modul).
	{MenuPerm("dashboard"), "Lihat Dashboard", "Menu"},
	{MenuPerm("inventaris"), "Lihat Data Inventaris", "Menu"},
	{MenuPerm("denah"), "Lihat Denah & Ruangan", "Menu"},
	{MenuPerm("gudang"), "Lihat Gudang & Penerimaan", "Menu"},
	{MenuPerm("label"), "Lihat Label & Cetak", "Menu"},
	{MenuPerm("scan"), "Lihat Scan QR", "Menu"},
	{MenuPerm("bast"), "Lihat Serah Terima / BAST", "Menu"},
	{MenuPerm("peminjaman"), "Lihat Peminjaman", "Menu"},
	{MenuPerm("persetujuan"), "Lihat Persetujuan", "Menu"},
	{MenuPerm("migrasi"), "Lihat Migrasi / Mutasi", "Menu"},
	{MenuPerm("penghapusan"), "Lihat Penghapusan", "Menu"},
	{MenuPerm("perawatan"), "Lihat Perawatan & Servis", "Menu"},
	{MenuPerm("opname"), "Lihat Audit / Stock Opname", "Menu"},
	{MenuPerm("laporan"), "Lihat & Cetak Laporan", "Menu"},
	{MenuPerm("dokumen"), "Lihat Dokumen", "Menu"},
	{MenuPerm("notifikasi"), "Lihat Notifikasi", "Menu"},
	{MenuPerm("master"), "Lihat Data Master", "Menu"},
	{MenuPerm("organisasi"), "Lihat Organisasi & Unit", "Menu"},
	{MenuPerm("pengaturan"), "Lihat Pengaturan", "Menu"},
	{MenuPerm("langganan"), "Lihat Langganan & Paket", "Menu"},
	{MenuPerm("tiket"), "Lihat Tiket Pengaduan", "Menu"},
	// Inventaris & siklus aset.
	{"items.create", "Tambah Barang", "Inventaris"},
	{"items.update", "Ubah / Koreksi Barang", "Inventaris"},
	{"receipts.create", "Catat Penerimaan Barang Masuk", "Gudang & Penerimaan"},
	{"receipts.register", "Daftarkan Aset dari Penerimaan", "Gudang & Penerimaan"},
	{"labels.verify", "Verifikasi Label Tertempel", "Label"},
	{"labels.temp", "Pasang Label Sementara", "Label"},
	{"evidence.upload", "Unggah Bukti Foto / Dokumen", "Bukti"},
	{"evidence.upload_opname", "Unggah Bukti Khusus Opname (Auditor)", "Bukti"},
	{"basts.create", "Buat Serah Terima / BAST", "BAST"},
	// Peminjaman & persetujuan.
	{"loans.create", "Ajukan Peminjaman", "Peminjaman"},
	{"loans.approve", "Setujui Peminjaman (jalur lama)", "Peminjaman"},
	{"loans.checkout", "Keluarkan Barang Pinjaman (Checkout)", "Peminjaman"},
	{"loans.return", "Terima Pengembalian Pinjaman", "Peminjaman"},
	{"approvals.decide", "Putuskan Pengajuan (jenjang biasa)", "Persetujuan"},
	{"approvals.decide_final", "Putuskan Pengajuan (jenjang akhir / persetujuan akhir)", "Persetujuan"},
	// Mutasi, penghapusan, perawatan.
	{"mutations.create", "Buat Batch Mutasi", "Mutasi"},
	{"mutations.execute", "Eksekusi Mutasi", "Mutasi"},
	{"disposals.create", "Usulkan Penghapusan", "Penghapusan"},
	{"maintenance.create", "Buka Tiket Perawatan", "Perawatan"},
	{"maintenance.close", "Tutup Tiket Perawatan", "Perawatan"},
	// Opname & lapangan.
	{"opname.create", "Buat Sesi Opname", "Opname"},
	{"opname.mark", "Tandai Hasil Periksa Opname", "Opname"},
	{"opname.finalize", "Finalisasi & Terbitkan BA Opname", "Opname"},
	{"scan.report", "Lapor Rusak via Scan QR", "Scan QR"},
	// Sistem.
	{"logs.view", "Lihat Log Aktivitas", "Sistem"},
	{"notifications.manage", "Ubah Pengaturan Notifikasi", "Sistem"},
	{"master.manage", "Kelola Data Master (tulis & hapus)", "Sistem"},
	{"users.manage", "Kelola Pengguna", "Sistem"},
	{"roles.manage", "Kelola Peran & Hak Akses", "Sistem"},
	{"settings.view", "Baca Pengaturan Sistem", "Sistem"},
	{"settings.update", "Ubah Pengaturan Sistem", "Sistem"},
	// SaaS (Fase 1): langganan & tiket pengaduan — pada matriks
	// bawaan hanya Owner yang memegangnya.
	{"billing.kelola", "Kelola Langganan & Pembayaran (checkout, riwayat)", "Langganan"},
	{"tiket.buat", "Buat Tiket Pengaduan ke Master", "Tiket Pengaduan"},
	{"tiket.balas", "Balas Tiket Pengaduan", "Tiket Pengaduan"},
}

// catalogSet untuk validasi cepat.
var catalogSet = func() map[string]bool {
	m := map[string]bool{}
	for _, p := range Catalog {
		m[p.Key] = true
	}
	return m
}()

// Known memeriksa kunci termasuk katalog.
func Known(key string) bool { return catalogSet[key] }

// CoreOwner adalah izin inti peran Owner (peran puncak tenant) yang
// TIDAK BOLEH dicabut (anti-terkunci): tanpa ketiganya tidak ada lagi
// yang bisa memulihkan akses perusahaan. Ditegakkan di RoleService,
// bukan matriks.
var CoreOwner = []string{"roles.manage", "users.manage", "settings.update"}

// Peran bawaan tenant (nama = nilai users.role). Sejak SaaS Fase 1
// peran puncak bernama "Owner" (dulu "Super Admin" — baris yang sama
// diganti nama oleh migrasi 000007).
const (
	Owner           = "Owner"
	AdminInventaris = "Admin Inventaris"
	Pimpinan        = "Pimpinan / Kepala Unit"
	AdminUnit       = "Admin Unit"
	Auditor         = "Auditor"
	Pegawai         = "Pegawai"
)

// BuiltinRoles adalah enam peran bawaan tenant berurutan tampil.
var BuiltinRoles = []string{Owner, AdminInventaris, Pimpinan, AdminUnit, Auditor, Pegawai}

// BuiltinScope adalah cakupan data bawaan per peran bawaan:
// "unit_sendiri" berarti data terfilter ke unit pengguna sendiri.
var BuiltinScope = map[string]string{
	Owner: "semua_unit", AdminInventaris: "semua_unit",
	Pimpinan: "semua_unit", AdminUnit: "unit_sendiri",
	Auditor: "semua_unit", Pegawai: "unit_sendiri",
}

// pencatat adalah himpunan izin tulis peran pencatat transaksi
// (Super Admin / Admin Inventaris / Admin Unit pada era hardcoded).
func pencatat() []string {
	return []string{
		"items.create", "items.update",
		"receipts.create", "receipts.register",
		"labels.verify", "labels.temp", "evidence.upload",
		"basts.create",
		"loans.create", "loans.checkout", "loans.return",
		"mutations.create", "mutations.execute", "disposals.create",
		"maintenance.create", "maintenance.close",
		"opname.create", "opname.mark", "opname.finalize",
		"scan.report",
	}
}

func menus(keys ...string) []string {
	out := make([]string, len(keys))
	for i, k := range keys {
		out[i] = MenuPerm(k)
	}
	return out
}

func gabung(daftar ...[]string) []string {
	set := map[string]bool{}
	var out []string
	for _, d := range daftar {
		for _, k := range d {
			if !set[k] {
				set[k] = true
				out = append(out, k)
			}
		}
	}
	sort.Strings(out)
	return out
}

// DefaultMatrix adalah pembagian izin bawaan per peran bawaan — meniru
// PERSIS penegakan hardcoded M1–M5 + matriks tampilan hasil audit M6:
//   - Owner: seluruh katalog (termasuk izin SaaS langganan & tiket —
//     Owner satu-satunya pemegang users/roles/settings.update dan
//     billing.kelola pada matriks bawaan).
//   - Admin Inventaris: semua menu aplikasi; tulis transaksi + master +
//     pengaturan notifikasi; TANPA persetujuan, users/roles,
//     settings.update, dan izin SaaS (langganan/tiket adalah urusan
//     Owner — menu.langganan & menu.tiket tidak diberikan).
//   - Pimpinan: menu pembaca + pemutus (tanpa master & pengaturan);
//     approvals.decide saja (jenjang akhir = decide_final, khusus Owner).
//   - Admin Unit: menu operasional unit (tanpa master & pengaturan).
//   - Auditor: menu baca luas; aksi HANYA memimpin opname + bukti
//     opname + log (read-only di semua transaksi).
//   - Pegawai: menu paling sempit (dashboard, inventaris, denah, scan,
//     peminjaman, notifikasi); aksi ajukan pinjam + lapor rusak.
var DefaultMatrix = map[string][]string{
	Owner: gabung(func() []string {
		all := make([]string, len(Catalog))
		for i, p := range Catalog {
			all[i] = p.Key
		}
		return all
	}()),
	AdminInventaris: gabung(
		// Semua menu APLIKASI (19) — menu SaaS (langganan, tiket)
		// sengaja tidak termasuk: itu wilayah Owner.
		menus("dashboard", "inventaris", "denah", "gudang", "label", "scan",
			"bast", "peminjaman", "persetujuan", "migrasi", "penghapusan",
			"perawatan", "opname", "laporan", "dokumen", "notifikasi",
			"master", "organisasi", "pengaturan"),
		pencatat(),
		[]string{"logs.view", "notifications.manage", "master.manage", "settings.view"},
	),
	Pimpinan: gabung(
		menus("dashboard", "inventaris", "denah", "gudang", "scan", "bast",
			"peminjaman", "persetujuan", "migrasi", "penghapusan", "perawatan",
			"opname", "laporan", "dokumen", "notifikasi", "organisasi"),
		[]string{"loans.approve", "approvals.decide", "settings.view", "logs.view"},
	),
	AdminUnit: gabung(
		menus("dashboard", "inventaris", "denah", "gudang", "label", "scan", "bast",
			"peminjaman", "persetujuan", "migrasi", "penghapusan", "perawatan",
			"opname", "laporan", "dokumen", "notifikasi", "organisasi"),
		pencatat(),
		[]string{"logs.view"},
	),
	Auditor: gabung(
		menus("dashboard", "inventaris", "denah", "gudang", "label", "scan", "bast",
			"peminjaman", "persetujuan", "migrasi", "penghapusan", "perawatan",
			"opname", "laporan", "dokumen", "notifikasi", "organisasi"),
		[]string{"opname.create", "opname.mark", "opname.finalize", "evidence.upload_opname", "logs.view"},
	),
	Pegawai: gabung(
		menus("dashboard", "inventaris", "denah", "scan", "peminjaman", "notifikasi"),
		[]string{"loans.create", "scan.report"},
	),
}

// DefaultsFor mengembalikan salinan matriks bawaan satu peran
// (nil bila peran bukan bawaan).
func DefaultsFor(role string) []string {
	d, ok := DefaultMatrix[role]
	if !ok {
		return nil
	}
	out := make([]string, len(d))
	copy(out, d)
	return out
}

// Union menggabungkan izin beberapa peran menurut matriks bawaan —
// dipakai sebagai jalan pintas aman (fallback) bila baris peran belum
// ada di database, dan oleh kode yang berjalan tanpa konteks DB.
func Union(roles ...string) []string {
	var daftar [][]string
	for _, r := range roles {
		if r == "" {
			continue
		}
		if d := DefaultsFor(r); d != nil {
			daftar = append(daftar, d)
		}
	}
	return gabung(daftar...)
}

// Has memeriksa izin efektif: bila daftar izin dari database tersedia
// (tidak nil) itulah yang berlaku; bila nil, matriks bawaan menurut
// nama peran dipakai. Inilah satu-satunya gerbang pemeriksaan izin di
// service & middleware agar perilakunya seragam.
func Has(perms []string, role, extraRole, key string) bool {
	if perms != nil {
		for _, p := range perms {
			if p == key {
				return true
			}
		}
		return false
	}
	for _, p := range Union(role, extraRole) {
		if p == key {
			return true
		}
	}
	return false
}

// HakAkses merangkum izin menjadi bentuk yang dikirim ke frontend:
// daftar kunci menu yang terlihat + daftar kunci aksi yang boleh.
func HakAkses(perms []string) (menu []string, aksi []string) {
	menu = []string{}
	aksi = []string{}
	set := map[string]bool{}
	for _, p := range perms {
		set[p] = true
	}
	for _, m := range MenuKeys {
		if set[MenuPerm(m)] {
			menu = append(menu, m)
		}
	}
	for _, p := range Catalog {
		if strings.HasPrefix(p.Key, "menu.") {
			continue
		}
		if set[p.Key] {
			aksi = append(aksi, p.Key)
		}
	}
	return menu, aksi
}
