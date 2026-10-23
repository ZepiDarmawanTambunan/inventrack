package service

import "testing"

// Tes aturan jenjang TahapanPersetujuan (M3): penghapusan selalu dua
// jenjang; mutasi dua jenjang hanya pada/atas ambang nilai tinggi;
// peminjaman & serah terima satu jenjang.
func TestTahapanPersetujuan(t *testing.T) {
	kasus := []struct {
		jenis string
		nilai int64
		ingin int
	}{
		{"Penghapusan", 0, 2},
		{"Penghapusan", 999_000_000, 2},
		{"Mutasi", AmbangNilaiTinggi - 1, 1},
		{"Mutasi", AmbangNilaiTinggi, 2},
		{"Mutasi", AmbangNilaiTinggi * 4, 2},
		{"Peminjaman", 999_000_000, 1},
		{"Serah Terima", 0, 1},
	}
	for _, k := range kasus {
		if got := TahapanPersetujuan(k.jenis, k.nilai); got != k.ingin {
			t.Errorf("TahapanPersetujuan(%q, %d) = %d, ingin %d", k.jenis, k.nilai, got, k.ingin)
		}
	}
}

// Foto pemusnahan wajib-bersyarat hanya untuk alasan yang melibatkan
// pemusnahan fisik / pelepasan lelang.
func TestPerluFotoPemusnahan(t *testing.T) {
	if !PerluFotoPemusnahan("Rusak Berat") || !PerluFotoPemusnahan("Dijual / Lelang") {
		t.Error("Rusak Berat & Dijual / Lelang harus mewajibkan foto pemusnahan")
	}
	for _, a := range []string{"Hilang", "Usang", "Tidak Ekonomis Diperbaiki"} {
		if PerluFotoPemusnahan(a) {
			t.Errorf("alasan %q tidak boleh mewajibkan foto pemusnahan", a)
		}
	}
}
