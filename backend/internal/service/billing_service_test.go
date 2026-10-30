package service

// Uji unit pemilihan host Midtrans menurut mode platform
// (permintaan Master 2026-10-30: mode dev/production harus
// benar-benar mengganti host Snap — fungsi murni ini adalah
// satu-satunya penentu host pada Checkout, dan halaman
// Langganan memilih host snap.js dari nilai mode yang sama di
// public-config).

import "testing"

func TestSnapBaseURLMenurutMode(t *testing.T) {
	if got := snapBaseURL(ModeProduction); got != "https://app.midtrans.com" {
		t.Fatalf("mode production harus ke host live, aktual %q", got)
	}
	if got := snapBaseURL(ModeSandbox); got != "https://app.sandbox.midtrans.com" {
		t.Fatalf("mode sandbox harus ke host sandbox, aktual %q", got)
	}
	// Nilai tak dikenal jatuh ke sandbox (bawaan aman NilaiPlatform
	// juga menormalkan mode selain production menjadi sandbox).
	if got := snapBaseURL("lainnya"); got != "https://app.sandbox.midtrans.com" {
		t.Fatalf("mode tak dikenal harus jatuh ke sandbox, aktual %q", got)
	}
}
