package service

import (
	"strings"
	"testing"
)

// Tes Paket Dinamis — fungsi murni: validasi nilai per tipe, render
// template, penguraian daftar hari, dan aturan jenjang dari pengaturan.
// Pembacaan nilai efektif dari DB diuji lewat skrip E2E (seksi S18).

func TestValidasiNilai(t *testing.T) {
	def := func(kunci string) *DefinisiKunci {
		d := definisiMencari(kunci)
		if d == nil {
			t.Fatalf("kunci %s tidak ada di registri", kunci)
		}
		return d
	}
	kasus := []struct {
		kunci, nilai string
		sah          bool
		hasil        string // nilai ternormalisasi yang diharapkan bila sah
	}{
		{"approval.threshold_nilai_tinggi", "30000000", true, "30000000"},
		{"approval.threshold_nilai_tinggi", "0", true, "0"},
		{"approval.threshold_nilai_tinggi", "-5", false, ""},
		{"approval.threshold_nilai_tinggi", "banyak", false, ""},
		{"approval.jenjang_peminjaman", "1", true, "1"},
		{"approval.jenjang_peminjaman", "3", true, "3"},
		{"approval.jenjang_peminjaman", "0", false, ""},
		{"approval.jenjang_peminjaman", "4", false, ""},
		{"approval.jenjang_penghapusan", "2", true, "2"},
		{"garansi.ambang_hari", "90,30,7", true, "90,30,7"},
		{"garansi.ambang_hari", "7,90,30", true, "90,30,7"}, // dinormalkan menurun
		{"garansi.ambang_hari", "45", true, "45"},
		{"garansi.ambang_hari", "", false, ""},
		{"garansi.ambang_hari", "0", false, ""},
		{"garansi.ambang_hari", "400", false, ""},
		{"garansi.ambang_hari", "90,abc", false, ""},
		{"org.nama", "PT Contoh Baru", true, "PT Contoh Baru"},
		{"org.email", "", true, ""},
		{"org.email", "kantor@contoh.id", true, "kantor@contoh.id"},
		{"org.email", "bukan-email", false, ""},
		{"notif.template_stok_menipis", "Sisa {jumlah} untuk {barang}", true, "Sisa {jumlah} untuk {barang}"},
		{"notif.template_stok_menipis", "Halo {siapa}", false, ""}, // placeholder tak dikenal
		{"notif.template_stok_menipis", "Kurung {barang tidak seimbang", false, ""},
		{"notif.template_stok_menipis", "", false, ""},
		{"notif.template_persetujuan_menunggu", "{judul} oleh {pemohon} jenjang {jenjang}/{total}", true, "{judul} oleh {pemohon} jenjang {jenjang}/{total}"},
	}
	for _, k := range kasus {
		hasil, err := validasiNilai(def(k.kunci), k.nilai)
		if k.sah && err != nil {
			t.Errorf("%s=%q seharusnya sah, error: %v", k.kunci, k.nilai, err)
		}
		if !k.sah && err == nil {
			t.Errorf("%s=%q seharusnya DITOLAK", k.kunci, k.nilai)
		}
		if k.sah && hasil != k.hasil {
			t.Errorf("%s=%q ternormalisasi %q, diharapkan %q", k.kunci, k.nilai, hasil, k.hasil)
		}
	}
}

// Template bawaan harus merender PERSIS rumusan isi notifikasi lama —
// inilah jaminan regresi nol pada nilai bawaan.
func TestTemplateBawaanSamaDenganRumusanLama(t *testing.T) {
	kasus := []struct {
		kunci string
		ctx   map[string]string
		lama  string
	}{
		{"notif.template_persetujuan_menunggu",
			map[string]string{"judul": "Pinjam Laptop", "nomor": "APR-2026-0001", "pemohon": "Bagas", "jenjang": "1", "total": "2"},
			"Pinjam Laptop (APR-2026-0001) diajukan Bagas — menunggu keputusan jenjang 1 dari 2."},
		{"notif.template_peminjaman_terlambat",
			map[string]string{"kode": "PJ-2026-001", "barang": "INV-ELK-0001", "peminjam": "Rizky", "tanggal": "2026-10-20"},
			"Peminjaman PJ-2026-001 (INV-ELK-0001 oleh Rizky) seharusnya kembali 2026-10-20 dan belum dikembalikan."},
		{"notif.template_stok_menipis",
			map[string]string{"barang": "Kertas A4", "kode": "HP-ATK-001", "jumlah": "3", "unit": "rim", "minimum": "5"},
			"Stok Kertas A4 (HP-ATK-001) tersisa 3 rim, di bawah minimum 5 — perlu pengadaan."},
		{"notif.template_garansi_mendekati_habis",
			map[string]string{"kode": "INV-ELK-0002", "barang": "Monitor", "tanggal": "2026-11-01", "kelompok": "30 hari", "sisa": "12"},
			"Garansi INV-ELK-0002 (Monitor) berakhir 2026-11-01 — kelompok 30 hari (sisa 12 hari)."},
	}
	for _, k := range kasus {
		def := definisiMencari(k.kunci)
		hasil := RenderTemplate(def.Bawaan, k.ctx)
		if hasil != k.lama {
			t.Errorf("%s:\n hasil %q\n lama  %q", k.kunci, hasil, k.lama)
		}
	}
}

func TestRenderTemplatePlaceholderTakDikenalDibiarkan(t *testing.T) {
	hasil := RenderTemplate("Halo {nama}, sisa {sisa}", map[string]string{"sisa": "3"})
	if !strings.Contains(hasil, "{nama}") || !strings.Contains(hasil, "sisa 3") {
		t.Errorf("render tidak sesuai harapan: %q", hasil)
	}
}

func TestParseDaftarHari(t *testing.T) {
	if got := ParseDaftarHari("90,30,7"); len(got) != 3 || got[0] != 90 || got[2] != 7 {
		t.Errorf("parse 90,30,7 salah: %v", got)
	}
	if got := ParseDaftarHari("rusak"); len(got) != 3 || got[0] != 90 {
		t.Errorf("nilai rusak harus kembali ke bawaan: %v", got)
	}
	if got := ParseDaftarHari("14,60"); len(got) != 2 || got[0] != 60 || got[1] != 14 {
		t.Errorf("parse harus terurut menurun: %v", got)
	}
}

// Aturan dari pengaturan: jenjang pengajuan baru mengikuti setelan,
// termasuk aturan aman penghapusan (jenjang akhir Owner) yang
// tercermin lewat peranJenjangUntuk (label) & izinBolehMemutus.
func TestTahapanDenganAturanPengaturan(t *testing.T) {
	kustom := AturanJenjang{AmbangNilaiTinggi: 1_000_000, JenjangPeminjaman: 2, JenjangMutasi: 2, JenjangPenghapusan: 3}
	kasus := []struct {
		jenis string
		nilai int64
		ingin int
	}{
		{"Peminjaman", 0, 2},
		{"Mutasi", 500_000, 2},   // di bawah ambang: dasar saja
		{"Mutasi", 1_500_000, 3}, // ≥ ambang: +1
		{"Penghapusan", 0, 3},
	}
	for _, k := range kasus {
		if got := TahapanDenganAturan(k.jenis, k.nilai, kustom); got != k.ingin {
			t.Errorf("TahapanDenganAturan(%s, %d) = %d, ingin %d", k.jenis, k.nilai, got, k.ingin)
		}
	}
	// Penghapusan 1 jenjang: satu-satunya jenjang adalah Owner
	// (peran puncak tenant; bernama Super Admin sebelum SaaS Fase 1).
	if peran := peranJenjangUntuk("Penghapusan", 1, 1); peran != "Owner" {
		t.Errorf("jenjang tunggal penghapusan harus Owner, dapat %q", peran)
	}
	// Peminjaman 1 jenjang tetap Pimpinan.
	if peran := peranJenjangUntuk("Peminjaman", 1, 1); peran != "Pimpinan / Kepala Unit" {
		t.Errorf("jenjang tunggal peminjaman harus Pimpinan, dapat %q", peran)
	}
}

// AturanJenjang dari service tanpa DB (Repo nil) harus mengembalikan
// bawaan registri — jalur yang dipakai tes & keadaan darurat.
func TestAturanJenjangTanpaBarisDB(t *testing.T) {
	s := &SettingsService{}
	a := s.AturanJenjang()
	if a != AturanBawaan {
		t.Errorf("AturanJenjang tanpa DB = %+v, ingin %+v", a, AturanBawaan)
	}
	if got := s.AmbangGaransi(); len(got) != 3 || got[0] != 90 {
		t.Errorf("AmbangGaransi bawaan salah: %v", got)
	}
	if p := s.ProfilOrganisasi(); p.Nama != "PT Nusantara Karya" {
		t.Errorf("ProfilOrganisasi bawaan salah: %+v", p)
	}
}
