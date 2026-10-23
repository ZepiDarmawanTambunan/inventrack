package util

import "math"

// UmurEkonomis adalah umur ekonomis default per kategori (tahun),
// sama dengan yang dipakai prototipe InvenTrack.
var UmurEkonomis = map[string]int{
	"Elektronik & IT":   4,
	"Furnitur":          8,
	"Kendaraan":         5,
	"Mesin & Perkakas":  6,
	"ATK & Habis Pakai": 2,
}

// NilaiBuku menghitung nilai buku dengan metode garis lurus,
// identik dengan rumus prototipe:
//
//	penyusutan/tahun = nilai perolehan / umur ekonomis (dibulatkan)
//	nilai buku       = nilai perolehan − penyusutan × tahun pakai (min. 0)
//
// Tahun pakai dibatasi umur ekonomis dan dihitung dari tahun berjalan.
func NilaiBuku(nilaiPerolehan int64, kategori string, tahunPerolehan, tahunBerjalan int) int64 {
	umur, ok := UmurEkonomis[kategori]
	if !ok || umur <= 0 {
		umur = 5
	}
	pakai := tahunBerjalan - tahunPerolehan
	if pakai < 0 {
		pakai = 0
	}
	if pakai > umur {
		pakai = umur
	}
	perTahun := int64(math.Round(float64(nilaiPerolehan) / float64(umur)))
	buku := nilaiPerolehan - perTahun*int64(pakai)
	if buku < 0 {
		buku = 0
	}
	return buku
}
