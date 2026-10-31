package service

// BrandingService — BRANDING PER PERUSAHAAN + BRANDING GLOBAL
// (permintaan Zepi 2026-10-31).
//
// Setiap perusahaan dapat mengatur judul aplikasi, warna primer &
// sekunder UI, logo, dan favicon-nya sendiri; tampilan itu berlaku
// untuk SEMUA akun perusahaan tersebut (bukan hanya Owner), karena
// branding menempel ke perusahaan, bukan ke pengguna. Mengubahnya
// dipegang pemegang izin settings (bawaan: Owner).
//
// Resolusi EFEKTIF satu sumber (BrandingService.Efektif), tiga lapis
// per elemen:
//   1. nilai perusahaan (tabel settings, kunci branding.*);
//   2. nilai global Master (platform_settings, kunci branding_*);
//   3. bawaan kode di bawah ini.
// Master mengatur lapisan global dari panelnya; nilai global TIDAK
// PERNAH menimpa nilai perusahaan — ia hanya mengisi elemen yang
// belum diatur perusahaan.
//
// Penyimpanan berkas mengikuti pola EvidenceService: berkas di
// folder uploads/ di luar database (subfolder branding/), database
// hanya menyimpan path relatifnya. Nilai global disimpan di
// platform_settings mengikuti pola Fase 2 (terenkripsi di DB) —
// isinya sendiri bukan rahasia: ia ditampilkan utuh di panel Master,
// public-config, dan /auth/me.

import (
	"bytes"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"unicode/utf8"

	"inventrack/backend/internal/models"
	"inventrack/backend/internal/repository"
	"inventrack/backend/internal/util"
)

// Bawaan kode (lapis terakhir resolusi branding).
const (
	BawaanJudulAplikasi      = "InvenTrack"
	BawaanWarnaPrimer        = "#ea580c" // oranye hangat — --primary di globals.css
	BawaanWarnaSekunder      = "#7c3aed" // ungu aksen — pasangan playful bawaan
	BawaanFaviconAda         = false
	URLBrandingLogo          = "/api/v1/branding/logo"
	URLBrandingFavicon       = "/api/v1/branding/favicon"
	URLBrandingLogoPublik    = "/api/v1/platform/branding/logo"
	URLBrandingFaviconPublik = "/api/v1/platform/branding/favicon"
)

// Kunci settings tenant untuk branding perusahaan.
const (
	KunciTenantBrandingJudul         = "branding.judul"
	KunciTenantBrandingWarnaPrimer   = "branding.warna_primer"
	KunciTenantBrandingWarnaSekunder = "branding.warna_sekunder"
	KunciTenantBrandingLogoPath      = "branding.logo_path"
	KunciTenantBrandingFaviconPath   = "branding.favicon_path"
)

// Kunci platform_settings untuk branding global Master — dideklarasikan
// di platform_service.go bersama kunci platform lainnya dan dibaca
// lewat PlatformSettingsService.Ambil().

// Batas unggahan branding.
const (
	MaksLogoBytes    = 1 << 20   // 1 MB
	MaksFaviconBytes = 256 << 10 // 256 KB
)

// NilaiBranding adalah nilai MENTAH satu lapis (perusahaan atau
// global): string kosong / path kosong berarti "tidak diatur di
// lapis ini" → resolusi turun ke lapis berikutnya.
type NilaiBranding struct {
	Judul         string `json:"judul"`
	WarnaPrimer   string `json:"warna_primer"`
	WarnaSekunder string `json:"warna_sekunder"`
	LogoAda       bool   `json:"logo_ada"`
	FaviconAda    bool   `json:"favicon_ada"`
	logoPath      string
	faviconPath   string
}

// BrandingView adalah respons GET /pengaturan/branding: nilai efektif
// yang sedang tampil + nilai mentah perusahaan + nilai mentah global,
// agar formulir dapat menunjukkan elemen mana yang diwarisi.
type BrandingView struct {
	Efektif    models.BrandingEfektif `json:"efektif"`
	Perusahaan NilaiBranding          `json:"perusahaan"`
	Global     NilaiBranding          `json:"global"`
}

// BrandingService menampung dependensi branding.
type BrandingService struct {
	Settings  *repository.SettingRepo
	Platform  *PlatformSettingsService
	Logs      *repository.LogRepo
	UploadDir string
}

var polaWarnaHex = regexp.MustCompile(`^#[0-9a-fA-F]{6}$`)

// ValidasiJudulBranding: 1–60 karakter (sesudah dipangkas).
func ValidasiJudulBranding(judul string) (string, error) {
	j := strings.TrimSpace(judul)
	if j == "" {
		return "", ErrValidasi{"judul aplikasi tidak boleh kosong"}
	}
	if utf8.RuneCountInString(j) > 60 {
		return "", ErrValidasi{"judul aplikasi terlalu panjang (maks 60 karakter)"}
	}
	return j, nil
}

// ValidasiWarnaBranding: format hex #RRGGBB, dinormalkan huruf kecil.
func ValidasiWarnaBranding(nama, warna string) (string, error) {
	w := strings.TrimSpace(warna)
	if !polaWarnaHex.MatchString(w) {
		return "", ErrValidasi{nama + " harus berformat hex #RRGGBB (mis. #7c3aed)"}
	}
	return strings.ToLower(w), nil
}

// MentahPerusahaan membaca nilai branding mentah satu perusahaan
// dari tabel settings-nya.
func (s *BrandingService) MentahPerusahaan(companyID int64) (NilaiBranding, error) {
	rows, err := s.Settings.All(companyID)
	if err != nil {
		return NilaiBranding{}, err
	}
	var n NilaiBranding
	for _, r := range rows {
		switch r.Key {
		case KunciTenantBrandingJudul:
			n.Judul = r.Value
		case KunciTenantBrandingWarnaPrimer:
			n.WarnaPrimer = r.Value
		case KunciTenantBrandingWarnaSekunder:
			n.WarnaSekunder = r.Value
		case KunciTenantBrandingLogoPath:
			n.logoPath = r.Value
			n.LogoAda = r.Value != ""
		case KunciTenantBrandingFaviconPath:
			n.faviconPath = r.Value
			n.FaviconAda = r.Value != ""
		}
	}
	return n, nil
}

// MentahGlobal membaca nilai branding mentah global dari pengaturan
// platform (sudah terdekripsi oleh PlatformSettingsService).
func (s *BrandingService) MentahGlobal() (NilaiBranding, error) {
	p, err := s.Platform.Ambil()
	if err != nil {
		return NilaiBranding{}, err
	}
	return NilaiBranding{
		Judul:         p.BrandingJudul,
		WarnaPrimer:   p.BrandingWarnaPrimer,
		WarnaSekunder: p.BrandingWarnaSekunder,
		LogoAda:       p.BrandingLogoPath != "",
		FaviconAda:    p.BrandingFaviconPath != "",
		logoPath:      p.BrandingLogoPath,
		faviconPath:   p.BrandingFaviconPath,
	}, nil
}

// resolusi menggabungkan dua lapis mentah + bawaan kode menjadi
// nilai efektif. URL berkas menunjuk endpoint penyaji sesuai konteks:
// tenant (ber-token) atau publik (global, pra-login).
func resolusi(perusahaan, global NilaiBranding, publik bool) models.BrandingEfektif {
	pilih := func(a, b, bawaan string) string {
		if a != "" {
			return a
		}
		if b != "" {
			return b
		}
		return bawaan
	}
	e := models.BrandingEfektif{
		Judul:         pilih(perusahaan.Judul, global.Judul, BawaanJudulAplikasi),
		WarnaPrimer:   pilih(perusahaan.WarnaPrimer, global.WarnaPrimer, BawaanWarnaPrimer),
		WarnaSekunder: pilih(perusahaan.WarnaSekunder, global.WarnaSekunder, BawaanWarnaSekunder),
		LogoAda:       perusahaan.LogoAda || global.LogoAda,
		FaviconAda:    perusahaan.FaviconAda || global.FaviconAda,
	}
	urlLogo, urlFavicon := URLBrandingLogo, URLBrandingFavicon
	if publik {
		urlLogo, urlFavicon = URLBrandingLogoPublik, URLBrandingFaviconPublik
	}
	if e.LogoAda {
		e.LogoURL = urlLogo
	}
	if e.FaviconAda {
		e.FaviconURL = urlFavicon
	}
	return e
}

// Efektif adalah resolusi branding untuk satu perusahaan (konteks
// tenant — URL berkas versi ber-token).
func (s *BrandingService) Efektif(companyID int64) (models.BrandingEfektif, error) {
	per, err := s.MentahPerusahaan(companyID)
	if err != nil {
		return models.BrandingEfektif{}, err
	}
	glo, err := s.MentahGlobal()
	if err != nil {
		return models.BrandingEfektif{}, err
	}
	return resolusi(per, glo, false), nil
}

// EfektifGlobal adalah resolusi untuk konteks tanpa perusahaan:
// panel Master & halaman pra-login (login/daftar) — lapis perusahaan
// kosong, URL berkas versi publik.
func (s *BrandingService) EfektifGlobal() (models.BrandingEfektif, error) {
	glo, err := s.MentahGlobal()
	if err != nil {
		return models.BrandingEfektif{}, err
	}
	return resolusi(NilaiBranding{}, glo, true), nil
}

// Lihat menyusun BrandingView untuk formulir pengaturan perusahaan.
func (s *BrandingService) Lihat(companyID int64) (*BrandingView, error) {
	per, err := s.MentahPerusahaan(companyID)
	if err != nil {
		return nil, err
	}
	glo, err := s.MentahGlobal()
	if err != nil {
		return nil, err
	}
	return &BrandingView{
		Efektif:    resolusi(per, glo, false),
		Perusahaan: per,
		Global:     glo,
	}, nil
}

// BrandingInput adalah body PUT /pengaturan/branding. Semantik
// per field (pointer — membedakan "tidak dikirim" dari "kosong"):
//   - nil        → tidak diubah;
//   - ""         → nilai perusahaan DIBUANG (kembali mewarisi
//     global / bawaan kode);
//   - nilai lain → divalidasi lalu disimpan sebagai nilai perusahaan.
type BrandingInput struct {
	Judul         *string `json:"judul"`
	WarnaPrimer   *string `json:"warna_primer"`
	WarnaSekunder *string `json:"warna_sekunder"`
}

// SimpanPerusahaan menerapkan pembaruan branding teks perusahaan.
// Perubahan tercatat di log aktivitas perusahaan (BRANDING_UPDATE).
func (s *BrandingService) SimpanPerusahaan(actor *util.Claims, in BrandingInput) error {
	cid := actor.CompanyID
	tulis := func(kunci, keterangan string, nilai *string, validasi func(string) (string, error)) error {
		if nilai == nil {
			return nil
		}
		v := strings.TrimSpace(*nilai)
		if v == "" {
			return s.Settings.Delete(cid, kunci)
		}
		norm, err := validasi(v)
		if err != nil {
			return err
		}
		return s.Settings.Upsert(&models.Setting{
			CompanyID: cid, Key: kunci, Value: norm,
			Type: "teks", Description: keterangan, UpdatedBy: actor.Name,
		})
	}
	if err := tulis(KunciTenantBrandingJudul, "Judul aplikasi perusahaan", in.Judul, ValidasiJudulBranding); err != nil {
		return err
	}
	if err := tulis(KunciTenantBrandingWarnaPrimer, "Warna primer UI perusahaan", in.WarnaPrimer,
		func(v string) (string, error) { return ValidasiWarnaBranding("warna primer", v) }); err != nil {
		return err
	}
	if err := tulis(KunciTenantBrandingWarnaSekunder, "Warna sekunder UI perusahaan", in.WarnaSekunder,
		func(v string) (string, error) { return ValidasiWarnaBranding("warna sekunder", v) }); err != nil {
		return err
	}
	if s.Logs != nil {
		_ = s.Logs.Insert(models.ActivityLog{
			CompanyID: cid, UserID: &actor.UserID, UserName: actor.Name,
			Action: "BRANDING_UPDATE", Entity: "branding",
			Description: "Branding perusahaan diperbarui dari halaman Pengaturan",
		})
	}
	return nil
}

// ---------- Berkas logo & favicon ----------

// jenis berkas branding: "logo" | "favicon".
func ekstensiLogoSah(ext string) bool {
	switch ext {
	case ".png", ".jpg", ".jpeg", ".webp", ".svg":
		return true
	}
	return false
}

func ekstensiFaviconSah(ext string) bool {
	return ext == ".png" || ext == ".ico"
}

// deteksiIsiGambar memeriksa MAGIC BYTES isi berkas terhadap format
// yang diklaim ekstensinya — berkas teks berganti nama ditolak,
// sejajar pemeriksaan integritas EvidenceService.
func deteksiIsiGambar(data []byte, ext string) (string, bool) {
	switch ext {
	case ".png":
		if bytes.HasPrefix(data, []byte{0x89, 0x50, 0x4E, 0x47, 0x0D, 0x0A, 0x1A, 0x0A}) {
			return "image/png", true
		}
	case ".jpg", ".jpeg":
		if bytes.HasPrefix(data, []byte{0xFF, 0xD8, 0xFF}) {
			return "image/jpeg", true
		}
	case ".webp":
		if len(data) >= 12 && string(data[:4]) == "RIFF" && string(data[8:12]) == "WEBP" {
			return "image/webp", true
		}
	case ".svg":
		head := data
		if len(head) > 1024 {
			head = head[:1024]
		}
		trim := bytes.TrimSpace(bytes.TrimPrefix(head, []byte{0xEF, 0xBB, 0xBF}))
		if bytes.HasPrefix(trim, []byte("<")) && bytes.Contains(bytes.ToLower(head), []byte("<svg")) {
			return "image/svg+xml", true
		}
	case ".ico":
		if bytes.HasPrefix(data, []byte{0x00, 0x00, 0x01, 0x00}) {
			return "image/x-icon", true
		}
	}
	return "", false
}

// TipeKontenBerkas memetakan ekstensi path tersimpan ke Content-Type
// penyajian.
func TipeKontenBerkas(path string) string {
	switch strings.ToLower(filepath.Ext(path)) {
	case ".png":
		return "image/png"
	case ".jpg", ".jpeg":
		return "image/jpeg"
	case ".webp":
		return "image/webp"
	case ".svg":
		return "image/svg+xml"
	case ".ico":
		return "image/x-icon"
	}
	return "application/octet-stream"
}

// terimaBerkas memvalidasi & menyimpan satu berkas branding ke
// subfolder branding/ di UploadDir dengan nama tetap per pemilik
// (menimpa unggahan sebelumnya; berkas lama berekstensi lain
// dibersihkan). Mengembalikan path relatif yang disimpan.
func (s *BrandingService) terimaBerkas(namaDasar, jenis string, src io.Reader, origName string) (string, error) {
	ext := strings.ToLower(filepath.Ext(origName))
	var maks int64
	if jenis == "logo" {
		if !ekstensiLogoSah(ext) {
			return "", ErrValidasi{"format logo tidak didukung (pakai PNG/JPG/WebP/SVG)"}
		}
		maks = MaksLogoBytes
	} else {
		if !ekstensiFaviconSah(ext) {
			return "", ErrValidasi{"format favicon tidak didukung (pakai PNG/ICO)"}
		}
		maks = MaksFaviconBytes
	}
	data, err := io.ReadAll(io.LimitReader(src, maks+1))
	if err != nil {
		return "", fmt.Errorf("gagal membaca berkas branding")
	}
	if len(data) == 0 {
		return "", ErrValidasi{"berkas kosong tidak dapat dipakai sebagai " + jenis}
	}
	if int64(len(data)) > maks {
		if jenis == "logo" {
			return "", ErrValidasi{"ukuran logo melebihi batas 1 MB"}
		}
		return "", ErrValidasi{"ukuran favicon melebihi batas 256 KB"}
	}
	if _, ok := deteksiIsiGambar(data, ext); !ok {
		return "", ErrValidasi{"isi berkas bukan gambar " + strings.TrimPrefix(ext, ".") + " yang sah"}
	}
	dir := filepath.Join(s.UploadDir, "branding")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return "", err
	}
	// Bersihkan varian ekstensi lain milik pemilik yang sama agar
	// tidak ada berkas yatim yang membingungkan penyajian.
	for _, e := range []string{".png", ".jpg", ".jpeg", ".webp", ".svg", ".ico"} {
		if e != ext {
			_ = os.Remove(filepath.Join(dir, namaDasar+e))
		}
	}
	rel := filepath.Join("branding", namaDasar+ext)
	if err := os.WriteFile(filepath.Join(s.UploadDir, rel), data, 0o644); err != nil {
		return "", err
	}
	return rel, nil
}

// UnggahPerusahaan menyimpan logo/favicon milik perusahaan.
func (s *BrandingService) UnggahPerusahaan(actor *util.Claims, jenis string, src io.Reader, origName string) error {
	nama := fmt.Sprintf("company-%d-%s", actor.CompanyID, jenis)
	rel, err := s.terimaBerkas(nama, jenis, src, origName)
	if err != nil {
		return err
	}
	kunci := KunciTenantBrandingLogoPath
	ket := "Logo perusahaan"
	if jenis == "favicon" {
		kunci = KunciTenantBrandingFaviconPath
		ket = "Favicon perusahaan"
	}
	if err := s.Settings.Upsert(&models.Setting{
		CompanyID: actor.CompanyID, Key: kunci, Value: rel,
		Type: "berkas", Description: ket, UpdatedBy: actor.Name,
	}); err != nil {
		return err
	}
	if s.Logs != nil {
		_ = s.Logs.Insert(models.ActivityLog{
			CompanyID: actor.CompanyID, UserID: &actor.UserID, UserName: actor.Name,
			Action: "BRANDING_UPLOAD", Entity: "branding",
			Description: ket + " perusahaan diperbarui",
		})
	}
	return nil
}

// HapusPerusahaan membuang logo/favicon perusahaan (kembali
// mewarisi global / tanpa berkas khusus).
func (s *BrandingService) HapusPerusahaan(actor *util.Claims, jenis string) error {
	mentah, err := s.MentahPerusahaan(actor.CompanyID)
	if err != nil {
		return err
	}
	kunci, path := KunciTenantBrandingLogoPath, mentah.logoPath
	if jenis == "favicon" {
		kunci, path = KunciTenantBrandingFaviconPath, mentah.faviconPath
	}
	if path != "" {
		_ = os.Remove(filepath.Join(s.UploadDir, path))
	}
	return s.Settings.Delete(actor.CompanyID, kunci)
}

// UnggahGlobal menyimpan logo/favicon global Master.
func (s *BrandingService) UnggahGlobal(jenis string, src io.Reader, origName string) error {
	rel, err := s.terimaBerkas("global-"+jenis, jenis, src, origName)
	if err != nil {
		return err
	}
	return s.Platform.SimpanBrandingBerkas(jenis, rel)
}

// HapusGlobal membuang logo/favicon global Master.
func (s *BrandingService) HapusGlobal(jenis string) error {
	mentah, err := s.MentahGlobal()
	if err != nil {
		return err
	}
	path := mentah.logoPath
	if jenis == "favicon" {
		path = mentah.faviconPath
	}
	if path != "" {
		_ = os.Remove(filepath.Join(s.UploadDir, path))
	}
	return s.Platform.SimpanBrandingBerkas(jenis, "")
}

// PathEfektif mengembalikan path relatif berkas branding efektif
// untuk konteks tenant (perusahaan → global); "" bila tidak ada.
func (s *BrandingService) PathEfektif(companyID int64, jenis string) (string, error) {
	per, err := s.MentahPerusahaan(companyID)
	if err != nil {
		return "", err
	}
	p := per.logoPath
	if jenis == "favicon" {
		p = per.faviconPath
	}
	if p != "" {
		return p, nil
	}
	glo, err := s.MentahGlobal()
	if err != nil {
		return "", err
	}
	if jenis == "favicon" {
		return glo.faviconPath, nil
	}
	return glo.logoPath, nil
}

// PathGlobal mengembalikan path relatif berkas branding global saja
// (konteks publik pra-login & panel Master); "" bila tidak ada.
func (s *BrandingService) PathGlobal(jenis string) (string, error) {
	glo, err := s.MentahGlobal()
	if err != nil {
		return "", err
	}
	if jenis == "favicon" {
		return glo.faviconPath, nil
	}
	return glo.logoPath, nil
}
