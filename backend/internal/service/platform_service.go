package service

// PlatformSettingsService (SaaS Fase 2): pengelolaan pengaturan
// level platform di atas tabel platform_settings — token Midtrans
// (+ mode sandbox/production) dan kredensial Google Auth.
//
// Keamanan nilai sensitif:
//   - di database, SEMUA nilai tersimpan terenkripsi AES-256-GCM
//     (kunci diturunkan dari env PLATFORM_SECRET_KEY);
//   - API Master TIDAK PERNAH mengembalikan teks penuh token —
//     hanya penanda {diatur, ekor 4 karakter terakhir};
//   - satu-satunya teks penuh yang keluar adalah yang memang publik
//     menurut desain Midtrans/Google: client key Snap (dipakai
//     browser) & client id Google, lewat /platform/public-config.

import (
	"strings"

	"inventrack/backend/internal/repository"
	"inventrack/backend/internal/util"
)

// Kunci-kunci pengaturan platform yang dikenal.
const (
	KunciMidtransServerKey  = "midtrans_server_key"
	KunciMidtransClientKey  = "midtrans_client_key"
	KunciMidtransMode       = "midtrans_mode"
	KunciGoogleClientID     = "google_client_id"
	KunciGoogleClientSecret = "google_client_secret"
	// KunciGoogleAktif (permintaan Master 2026-10-30): saklar
	// aktif/nonaktif Login Google yang INDEPENDEN dari
	// kredensialnya — nilai terenkripsi "1" (aktif) / "0"
	// (nonaktif). Baris yang BELUM ada berarti AKTIF (perilaku
	// sebelum saklar ini ada tidak berubah).
	KunciGoogleAktif = "google_aktif"
)

// ModeMidtrans yang sah.
const (
	ModeSandbox    = "sandbox"
	ModeProduction = "production"
)

// PlatformSettingsService memegang repo + kunci enkripsi (byte,
// diturunkan sekali saat server menyala).
type PlatformSettingsService struct {
	Repo  *repository.SaasRepo
	Kunci []byte
}

// NilaiPlatform adalah seluruh pengaturan platform dalam keadaan
// TERDEKRIPSI — hanya untuk konsumsi internal server (memanggil
// Midtrans, memverifikasi webhook, OAuth Google). Jangan pernah
// menyalin struct ini mentah-mentah ke respons HTTP.
type NilaiPlatform struct {
	MidtransServerKey  string
	MidtransClientKey  string
	MidtransMode       string // sandbox | production (bawaan sandbox)
	GoogleClientID     string
	GoogleClientSecret string
	// GoogleAktif adalah saklar Master untuk Login Google:
	// bawaan TRUE (baris google_aktif belum ada = aktif, sama
	// seperti sebelum saklar dikenalkan); false hanya bila
	// Master secara eksplisit menonaktifkannya.
	GoogleAktif bool
}

// MidtransTerkonfigurasi: checkout hanya mungkin bila server key
// (dan idealnya client key untuk Snap JS) sudah diatur Master.
func (n *NilaiPlatform) MidtransTerkonfigurasi() bool {
	return n != nil && strings.TrimSpace(n.MidtransServerKey) != ""
}

// GoogleTerkonfigurasi: kedua kredensial OAuth harus ada.
func (n *NilaiPlatform) GoogleTerkonfigurasi() bool {
	return n != nil && n.GoogleClientID != "" && n.GoogleClientSecret != ""
}

// GoogleBolehDipakai: Login Google benar-benar dapat dipakai —
// kredensial terpasang DAN saklar Master menyala. Inilah yang
// menentukan tombol Google tampil dan alur /auth/google/* jalan.
func (n *NilaiPlatform) GoogleBolehDipakai() bool {
	return n != nil && n.GoogleTerkonfigurasi() && n.GoogleAktif
}

// Ambil membaca & mendekripsi seluruh pengaturan platform. Nilai
// yang gagal didekripsi (mis. PLATFORM_SECRET_KEY diganti)
// diperlakukan sebagai belum diatur — server tetap hidup dan
// Master dapat mengisi ulang dari panel.
func (s *PlatformSettingsService) Ambil() (*NilaiPlatform, error) {
	mentah, err := s.Repo.AmbilSemuaPlatformSettings()
	if err != nil {
		return nil, err
	}
	baca := func(kunci string) string {
		v := mentah[kunci]
		if v == "" {
			return ""
		}
		teks, err := util.DekripsiPlatform(s.Kunci, v)
		if err != nil {
			return ""
		}
		return teks
	}
	n := &NilaiPlatform{
		MidtransServerKey:  baca(KunciMidtransServerKey),
		MidtransClientKey:  baca(KunciMidtransClientKey),
		MidtransMode:       baca(KunciMidtransMode),
		GoogleClientID:     baca(KunciGoogleClientID),
		GoogleClientSecret: baca(KunciGoogleClientSecret),
		// Saklar Google: hanya nilai eksplisit "0" yang mematikan;
		// baris belum ada / nilai lain = aktif (bawaan lama).
		GoogleAktif: baca(KunciGoogleAktif) != "0",
	}
	if n.MidtransMode != ModeProduction {
		n.MidtransMode = ModeSandbox
	}
	return n, nil
}

// StatusRahasia adalah bentuk aman-sebar dari satu nilai sensitif:
// apakah sudah diatur + 4 karakter terakhirnya.
type StatusRahasia struct {
	Diatur bool   `json:"diatur"`
	Ekor   string `json:"ekor,omitempty"`
}

func statusDari(nilai string) StatusRahasia {
	if nilai == "" {
		return StatusRahasia{Diatur: false}
	}
	// Rahasia PENDEK (≤4 karakter) tidak boleh menampilkan ekor:
	// ekornya adalah nilai itu sendiri (bocor utuh). Tampilkan
	// penanda tersamar penuh untuk nilai sependek itu.
	if len(nilai) <= 4 {
		return StatusRahasia{Diatur: true, Ekor: "…••••"}
	}
	ekor := nilai[len(nilai)-4:]
	return StatusRahasia{Diatur: true, Ekor: "…" + ekor}
}

// PengaturanMasterView adalah respons GET /master/pengaturan:
// token ter-masking, mode & client id tampil (semi-publik).
type PengaturanMasterView struct {
	MidtransMode       string        `json:"midtrans_mode"`
	MidtransServerKey  StatusRahasia `json:"midtrans_server_key"`
	MidtransClientKey  StatusRahasia `json:"midtrans_client_key"`
	GoogleClientID     string        `json:"google_client_id"`
	GoogleClientSecret StatusRahasia `json:"google_client_secret"`
	// GoogleAktif: keadaan saklar Login Google (bawaan true).
	GoogleAktif bool `json:"google_aktif"`
	// GoogleRedirectURI (SaaS Fase 4): nilai TERHITUNG dari
	// konfigurasi server (bukan dari platform_settings) — diisi
	// handler dari GoogleService agar panel menampilkan persis
	// redirect_uri yang dipakai alur OAuth & harus didaftarkan
	// di Google Cloud Console.
	GoogleRedirectURI string `json:"google_redirect_uri,omitempty"`
}

// UntukMaster menyusun tampilan pengaturan yang aman untuk Master.
func (s *PlatformSettingsService) UntukMaster() (*PengaturanMasterView, error) {
	n, err := s.Ambil()
	if err != nil {
		return nil, err
	}
	return &PengaturanMasterView{
		MidtransMode:       n.MidtransMode,
		MidtransServerKey:  statusDari(n.MidtransServerKey),
		MidtransClientKey:  statusDari(n.MidtransClientKey),
		GoogleClientID:     n.GoogleClientID,
		GoogleClientSecret: statusDari(n.GoogleClientSecret),
		GoogleAktif:        n.GoogleAktif,
	}, nil
}

// KonfigurasiPublik adalah respons GET /platform/public-config —
// yang dibutuhkan browser untuk memuat Snap JS & tombol Google.
// Hanya memuat nilai yang memang publik menurut desain keduanya.
type KonfigurasiPublik struct {
	MidtransTerkonfigurasi bool   `json:"midtrans_terkonfigurasi"`
	MidtransClientKey      string `json:"midtrans_client_key"`
	MidtransMode           string `json:"midtrans_mode"`
	// GoogleTerkonfigurasi di sini berarti "tombol Google boleh
	// tampil & alurnya jalan": kredensial terpasang DAN saklar
	// Master menyala. GoogleAktif memaparkan saklarnya sendiri
	// agar antarmuka dapat membedakan "belum diatur" dari
	// "sengaja dinonaktifkan Master".
	GoogleTerkonfigurasi bool   `json:"google_terkonfigurasi"`
	GoogleAktif          bool   `json:"google_aktif"`
	GoogleClientID       string `json:"google_client_id"`
}

// UntukPublik menyusun konfigurasi publik dari pengaturan platform.
func (s *PlatformSettingsService) UntukPublik() (*KonfigurasiPublik, error) {
	n, err := s.Ambil()
	if err != nil {
		return nil, err
	}
	return &KonfigurasiPublik{
		MidtransTerkonfigurasi: n.MidtransTerkonfigurasi(),
		MidtransClientKey:      n.MidtransClientKey,
		MidtransMode:           n.MidtransMode,
		GoogleTerkonfigurasi:   n.GoogleBolehDipakai(),
		GoogleAktif:            n.GoogleAktif,
		GoogleClientID:         n.GoogleClientID,
	}, nil
}

// PengaturanInput adalah body PUT /master/pengaturan. Kaidah
// pembaruan sebagian (parsial):
//   - field TIDAK dikirim (nil) → nilai lama dipertahankan;
//   - field dikirim sebagai string KOSONG → juga dipertahankan
//     (formulir panel boleh mengirim kolom yang tak diisi);
//   - field hapus_* bernilai true → nilai dibuang (cara resmi
//     menghapus kredensial);
//   - selain itu nilai baru menggantikan (disimpan terenkripsi).
type PengaturanInput struct {
	MidtransMode       *string `json:"midtrans_mode"`
	MidtransServerKey  *string `json:"midtrans_server_key"`
	MidtransClientKey  *string `json:"midtrans_client_key"`
	GoogleClientID     *string `json:"google_client_id"`
	GoogleClientSecret *string `json:"google_client_secret"`
	// GoogleAktif: saklar Login Google — nil = tidak diubah;
	// true/false disimpan sebagai baris google_aktif ("1"/"0").
	// Mematikan saklar TIDAK menghapus Client ID/Secret.
	GoogleAktif             *bool `json:"google_aktif"`
	HapusMidtransServerKey  bool  `json:"hapus_midtrans_server_key"`
	HapusMidtransClientKey  bool  `json:"hapus_midtrans_client_key"`
	HapusGoogleClientID     bool  `json:"hapus_google_client_id"`
	HapusGoogleClientSecret bool  `json:"hapus_google_client_secret"`
}

// Simpan menerapkan pembaruan parsial lalu mengembalikan tampilan
// Master terbaru. Mode divalidasi hanya dua nilai yang sah.
func (s *PlatformSettingsService) Simpan(in PengaturanInput) (*PengaturanMasterView, error) {
	if in.MidtransMode != nil && strings.TrimSpace(*in.MidtransMode) != "" {
		mode := strings.TrimSpace(*in.MidtransMode)
		if mode != ModeSandbox && mode != ModeProduction {
			return nil, ErrValidasi{"mode Midtrans tidak sah: " + mode + " (pilihan: sandbox | production)"}
		}
	}
	tulis := func(kunci string, nilai *string, hapus bool) error {
		if hapus {
			return s.Repo.HapusPlatformSetting(kunci)
		}
		if nilai == nil || strings.TrimSpace(*nilai) == "" {
			return nil // biarkan nilai lama
		}
		sandi, err := util.EnkripsiPlatform(s.Kunci, strings.TrimSpace(*nilai))
		if err != nil {
			return err
		}
		return s.Repo.SimpanPlatformSetting(kunci, sandi)
	}
	for _, langkah := range []struct {
		kunci string
		nilai *string
		hapus bool
	}{
		{KunciMidtransMode, in.MidtransMode, false},
		{KunciMidtransServerKey, in.MidtransServerKey, in.HapusMidtransServerKey},
		{KunciMidtransClientKey, in.MidtransClientKey, in.HapusMidtransClientKey},
		{KunciGoogleClientID, in.GoogleClientID, in.HapusGoogleClientID},
		{KunciGoogleClientSecret, in.GoogleClientSecret, in.HapusGoogleClientSecret},
	} {
		if err := tulis(langkah.kunci, langkah.nilai, langkah.hapus); err != nil {
			return nil, err
		}
	}
	// Saklar Google disimpan terpisah dari pola hapus/ganti
	// kredensial: nil = biarkan; selain itu tulis "1"/"0"
	// terenkripsi seperti nilai platform lainnya.
	if in.GoogleAktif != nil {
		nilai := "0"
		if *in.GoogleAktif {
			nilai = "1"
		}
		sandi, err := util.EnkripsiPlatform(s.Kunci, nilai)
		if err != nil {
			return nil, err
		}
		if err := s.Repo.SimpanPlatformSetting(KunciGoogleAktif, sandi); err != nil {
			return nil, err
		}
	}
	return s.UntukMaster()
}
