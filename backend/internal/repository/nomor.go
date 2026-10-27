package repository

// Helper nomor dokumen & klaim transisi keadaan (Ronde Review 2026-10-27).
//
// Dua balapan nyata ditemukan uji eksploratif ronde ini:
//  1. Nomor dokumen dibuat dengan pola "SELECT MAX + 1" (nextNo) di luar
//     kunci apa pun — dua permintaan bersamaan membaca MAX yang sama,
//     satu insert menang, yang lain menabrak indeks unik (MySQL 1062)
//     dan meledak menjadi 500. Obatnya di sini: insert yang gagal karena
//     nomor duplikat DICOBA ULANG dengan nomor yang dibuat ulang
//     (buatBernomor), maksimal 5 kali.
//  2. Transisi keadaan baca–periksa–tulis (putusan persetujuan, checkout,
//     pengembalian, eksekusi mutasi, finalisasi opname) dapat dilalui
//     dua permintaan bersamaan karena keduanya membaca keadaan lama
//     yang sama. Obatnya: update kondisional "…BilaStatus/BilaJenjang"
//     di masing-masing repo (UPDATE … WHERE status/jenjang = harapan)
//     — tepat satu permintaan yang mengklaim transisi; sisanya menerima
//     penolakan bersih.

import (
	"strconv"
	"strings"
	"time"
)

// duplikatKunci melaporkan apakah err adalah pelanggaran indeks unik
// MySQL (Error 1062) — satu-satunya kegagalan insert yang layak dicoba
// ulang dengan nomor dokumen baru.
func duplikatKunci(err error) bool {
	return err != nil && strings.Contains(err.Error(), "1062")
}

// buatBernomor menjalankan create; bila gagal karena nomor dokumen
// duplikat, nomor dibuat ulang lewat segarkan lalu create dicoba lagi.
func buatBernomor(create func() error, segarkan func() error) error {
	err := create()
	for i := 0; i < 5 && duplikatKunci(err); i++ {
		if rerr := segarkan(); rerr != nil {
			return rerr
		}
		err = create()
	}
	return err
}

// tahunNomor mengekstrak tahun dari nomor dokumen berpola
// "PREFIKS-<tahun>-<urut>" (BAST-2026-0001, PJ-2026-001, …). Bila pola
// tak terbaca, tahun berjalan dipakai.
func tahunNomor(no string) int {
	bagian := strings.Split(no, "-")
	if len(bagian) >= 2 {
		if y, err := strconv.Atoi(bagian[1]); err == nil && y >= 2000 && y <= 9999 {
			return y
		}
	}
	return time.Now().Year()
}
