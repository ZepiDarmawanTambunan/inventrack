package util

import "testing"

// Nilai buku total 16 aset contoh prototipe harus Rp115.343.750
// (nilai perolehan total Rp258.950.000, tahun acuan 2026).
func TestNilaiBukuKanonik(t *testing.T) {
	type aset struct {
		nilai    int64
		kategori string
		tahun    int
	}
	asets := []aset{
		{18500000, "Elektronik & IT", 2023}, {2750000, "Elektronik & IT", 2022},
		{8900000, "Elektronik & IT", 2024}, {4600000, "Elektronik & IT", 2021},
		{5200000, "Furnitur", 2022}, {9800000, "Elektronik & IT", 2023},
		{128000000, "Elektronik & IT", 2024}, {3100000, "Furnitur", 2020},
		{15750000, "Furnitur", 2022}, {16900000, "Elektronik & IT", 2024},
		{3400000, "Elektronik & IT", 2024}, {1850000, "Furnitur", 2021},
		{5900000, "Elektronik & IT", 2023}, {6700000, "Elektronik & IT", 2023},
		{24500000, "Elektronik & IT", 2024}, {3100000, "Elektronik & IT", 2025},
	}
	var totalPerolehan, totalBuku int64
	for _, a := range asets {
		totalPerolehan += a.nilai
		totalBuku += NilaiBuku(a.nilai, a.kategori, a.tahun, 2026)
	}
	if totalPerolehan != 258950000 {
		t.Fatalf("total perolehan = %d, mau 258950000", totalPerolehan)
	}
	if totalBuku != 115343750 {
		t.Fatalf("total nilai buku = %d, mau 115343750", totalBuku)
	}
}

func TestJWTSignParse(t *testing.T) {
	tok, err := SignJWT("rahasia", Claims{UserID: 7, Name: "Uji", Role: "Auditor"}, 1)
	if err != nil {
		t.Fatal(err)
	}
	c, err := ParseJWT("rahasia", tok)
	if err != nil {
		t.Fatal(err)
	}
	if c.UserID != 7 || c.Role != "Auditor" {
		t.Fatalf("claims salah: %+v", c)
	}
	if _, err := ParseJWT("kunci-lain", tok); err == nil {
		t.Fatal("token seharusnya ditolak dengan kunci lain")
	}
}
