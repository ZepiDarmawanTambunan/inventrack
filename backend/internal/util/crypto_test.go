package util

import "testing"

// Uji bolak-balik enkripsi platform: nilai yang dienkripsi dengan
// kunci dari PLATFORM_SECRET_KEY harus kembali persis, kunci lain
// harus gagal, dan dua enkripsi nilai yang sama harus berbeda
// (nonce acak per nilai).
func TestEnkripsiPlatformBolakBalik(t *testing.T) {
	kunci := TurunkanKunciPlatform("frasa-uji")
	if len(kunci) != 32 {
		t.Fatalf("panjang kunci = %d, ingin 32", len(kunci))
	}
	const nilai = "SB-Mid-server-contoh-1234567890"
	sandi, err := EnkripsiPlatform(kunci, nilai)
	if err != nil {
		t.Fatalf("enkripsi gagal: %v", err)
	}
	if sandi == nilai {
		t.Fatal("hasil enkripsi tidak boleh sama dengan teks biasa")
	}
	balik, err := DekripsiPlatform(kunci, sandi)
	if err != nil {
		t.Fatalf("dekripsi gagal: %v", err)
	}
	if balik != nilai {
		t.Fatalf("hasil dekripsi = %q, ingin %q", balik, nilai)
	}
	sandi2, _ := EnkripsiPlatform(kunci, nilai)
	if sandi2 == sandi {
		t.Fatal("dua enkripsi nilai sama harus berbeda (nonce acak)")
	}
	kunciLain := TurunkanKunciPlatform("frasa-lain")
	if _, err := DekripsiPlatform(kunciLain, sandi); err == nil {
		t.Fatal("dekripsi dengan kunci salah harus gagal")
	}
	if _, err := DekripsiPlatform(kunci, "bukan-base64!!"); err == nil {
		t.Fatal("dekripsi data rusak harus gagal")
	}
}
