package handler

// Pagination preventif daftar TENANT (ronde UX 2026-11-04, S36).
//
// Endpoint daftar lama tenant (/items, /loans, /users, dst.)
// mengembalikan SELURUH baris sebagai array — halaman inventaris
// merender ratusan baris sekaligus dan muatnya makin berat seiring
// data tumbuh. Kini endpoint yang sama menerima parameter
// `halaman` & `per_halaman` (pola yang SUDAH dipakai panel Master
// & tiket sejak Fase 3/4 — lihat helper paginasi() di
// master_admin_handler.go):
//
//   - Bila salah satu parameter hadir → respons berbentuk amplop
//     {daftar, total, halaman, per_halaman} (bentuk Halaman<T> yang
//     sama dengan daftar Master/tiket).
//   - Bila keduanya absen → respons TETAP array penuh seperti
//     semula, karena banyak konsumen lain (dropdown formulir
//     peminjaman/mutasi/penghapusan/dst.) membaca daftar utuh dari
//     endpoint yang sama. Kontrak lama tidak dipatahkan.
//
// Pagination diterapkan di SQL (COUNT + LIMIT/OFFSET per
// perusahaan) — bukan memotong array di handler — dan selalu
// ter-scope company_id: total sebuah perusahaan tidak pernah
// menghitung baris perusahaan lain.

import "github.com/gin-gonic/gin"

// modeHalaman membaca parameter pagination; aktif hanya bila
// pemanggil MEMINTA pagination secara eksplisit.
func modeHalaman(c *gin.Context) (halaman, perHalaman int, aktif bool) {
	q := c.Request.URL.Query()
	_, adaHalaman := q["halaman"]
	_, adaPer := q["per_halaman"]
	if !adaHalaman && !adaPer {
		return 0, 0, false
	}
	halaman, perHalaman = paginasi(c)
	return halaman, perHalaman, true
}

// offsetHalaman mengubah nomor halaman 1-based menjadi offset SQL.
func offsetHalaman(halaman, perHalaman int) int {
	return (halaman - 1) * perHalaman
}

// hasilHalaman adalah amplop pagination sisi server — cermin
// persis interface Halaman<T> di web/lib/api.ts.
type hasilHalaman[T any] struct {
	Daftar     []T `json:"daftar"`
	Total      int `json:"total"`
	Halaman    int `json:"halaman"`
	PerHalaman int `json:"per_halaman"`
}

// bungkusHalaman menyusun amplop dari irisan halaman + total;
// daftar nil dinormalkan menjadi array kosong agar JSON selalu
// berbentuk [] (bukan null) seperti daftar Master/tiket.
func bungkusHalaman[T any](daftar []T, total int64, halaman, perHalaman int) hasilHalaman[T] {
	if daftar == nil {
		daftar = []T{}
	}
	return hasilHalaman[T]{
		Daftar:     daftar,
		Total:      int(total),
		Halaman:    halaman,
		PerHalaman: perHalaman,
	}
}
