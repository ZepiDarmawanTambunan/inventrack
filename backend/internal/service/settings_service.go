package service

// SettingsService — mesin PENGATURAN DINAMIS (Paket Dinamis).
//
// Sebelum paket ini, sejumlah perilaku menempel sebagai konstanta di
// kode: ambang nilai persetujuan Rp25.000.000, jumlah jenjang per jenis
// pengajuan, nama organisasi pada kop dokumen cetak, rumusan isi
// notifikasi, dan ambang hari pengingat garansi (90/30/7). Kini semua
// itu adalah PENGATURAN yang dapat diubah Super Admin dari aplikasi
// (PUT /api/v1/settings) tanpa mengubah kode.
//
// Prinsip desain:
//   - REGISTRI di kode adalah sumber kebenaran tentang kunci mana yang
//     SAH, tipe nilainya, nilai BAWAAN, dan batas validasinya. Tabel
//     settings hanya menyimpan nilai yang sudah diubah (pola lazy,
//     meniru notification_settings M4). Nilai efektif = baris DB bila
//     ada, selain itu bawaan registri — sehingga perilaku pada nilai
//     bawaan PERSIS sama dengan perilaku hardcoded sebelumnya.
//   - Validasi terpusat di sini dan mengembalikan ErrValidasi (→ 422).
//     Kunci tak dikenal ditolak — pengaturan tidak bisa "diciptakan"
//     dari luar registri.
//   - Setiap perubahan tercatat di log aktivitas (SETTINGS_UPDATE,
//     "kunci: lama → baru"), sejajar dengan koreksi data barang.
//   - Perubahan HANYA berlaku ke depan: mesin persetujuan membaca
//     aturan saat pengajuan DIBUAT dan menyimpannya sebagai potret
//     (stages_total) di baris pengajuan — pengajuan berjalan tidak
//     pernah dihitung ulang.

import (
	"fmt"
	"regexp"
	"sort"
	"strconv"
	"strings"

	"inventrack/backend/internal/models"
	"inventrack/backend/internal/repository"
	"inventrack/backend/internal/util"
)

// DefinisiKunci adalah satu entri registri pengaturan.
type DefinisiKunci struct {
	Kunci       string
	Kelompok    string // Persetujuan | Organisasi | Notifikasi | Garansi
	Tipe        string // angka | jenjang | teks | email | daftar_hari | template
	Bawaan      string
	Keterangan  string
	Batas       int64    // angka: nilai maks — teks/template: panjang maks — daftar_hari: jumlah entri maks
	Placeholder []string // khusus tipe template: placeholder yang sah
}

// PlaceholderUmum tersedia di semua template notifikasi.
var PlaceholderUmum = []string{"barang", "kode", "jumlah", "tanggal", "unit"}

// RegistriPengaturan adalah daftar lengkap kunci yang sah. Menambah
// pengaturan baru = menambah satu entri di sini (+ membaca nilainya
// di tempat yang relevan) — lihat PENJELASAN_KODE bab 16.
var RegistriPengaturan = []DefinisiKunci{
	// ---- Persetujuan ----
	{Kunci: "approval.threshold_nilai_tinggi", Kelompok: "Persetujuan", Tipe: "angka",
		Bawaan: strconv.FormatInt(AmbangNilaiTinggi, 10), Batas: 999999999999999,
		Keterangan: "Ambang nilai buku total (Rp) — mutasi dengan nilai ≥ ambang naik satu jenjang tambahan (jenjang terakhir Super Admin)."},
	{Kunci: "approval.jenjang_peminjaman", Kelompok: "Persetujuan", Tipe: "jenjang", Bawaan: "1",
		Keterangan: "Jumlah jenjang persetujuan peminjaman (1–3)."},
	{Kunci: "approval.jenjang_mutasi", Kelompok: "Persetujuan", Tipe: "jenjang", Bawaan: "1",
		Keterangan: "Jumlah jenjang dasar persetujuan mutasi (1–3) — ditambah satu jenjang (maks 3) bila nilai buku batch ≥ ambang."},
	{Kunci: "approval.jenjang_penghapusan", Kelompok: "Persetujuan", Tipe: "jenjang", Bawaan: "2",
		Keterangan: "Jumlah jenjang persetujuan penghapusan (1–3). Jenjang TERAKHIR penghapusan selalu Super Admin (persetujuan akhir), berapapun jumlahnya."},
	// ---- Organisasi & kop dokumen ----
	// Bawaan di bawah adalah nama perusahaan PERTAMA dan hanya
	// berlaku untuk konteks tanpa tenant; resolusi per tenant
	// mendahulukan nama perusahaan sendiri (lihat Nilai).
	{Kunci: "org.nama", Kelompok: "Organisasi", Tipe: "teks", Bawaan: "PT Nusantara Karya", Batas: 120,
		Keterangan: "Nama organisasi pada kop semua dokumen cetak (BAST, BA Mutasi, BA Penghapusan, BA Opname, KIB/DBR/Semesteran/Penyusutan)."},
	{Kunci: "org.kop_teks", Kelompok: "Organisasi", Tipe: "teks", Bawaan: "", Batas: 200,
		Keterangan: "Baris di bawah nama organisasi pada kop (mis. nama unit induk / moto / nomor izin). Kosong = tidak ditampilkan."},
	{Kunci: "org.alamat", Kelompok: "Organisasi", Tipe: "teks", Bawaan: "", Batas: 200,
		Keterangan: "Alamat organisasi pada kop dokumen. Kosong = tidak ditampilkan."},
	{Kunci: "org.telepon", Kelompok: "Organisasi", Tipe: "teks", Bawaan: "", Batas: 60,
		Keterangan: "Telepon organisasi pada kop dokumen. Kosong = tidak ditampilkan."},
	{Kunci: "org.email", Kelompok: "Organisasi", Tipe: "email", Bawaan: "", Batas: 120,
		Keterangan: "Email organisasi pada kop dokumen. Kosong = tidak ditampilkan."},
	// ---- Template notifikasi (mengatur ISI/baris tubuh notifikasi) ----
	{Kunci: "notif.template_persetujuan_menunggu", Kelompok: "Notifikasi", Tipe: "template", Batas: 600,
		Bawaan:      "{judul} ({nomor}) diajukan {pemohon} — menunggu keputusan jenjang {jenjang} dari {total}.",
		Placeholder: gabungPlaceholder("judul", "nomor", "pemohon", "jenjang", "total"),
		Keterangan:  "Isi notifikasi pengajuan baru menunggu persetujuan."},
	{Kunci: "notif.template_peminjaman_terlambat", Kelompok: "Notifikasi", Tipe: "template", Batas: 600,
		Bawaan:      "Peminjaman {kode} ({barang} oleh {peminjam}) seharusnya kembali {tanggal} dan belum dikembalikan.",
		Placeholder: gabungPlaceholder("peminjam", "nomor"),
		Keterangan:  "Isi notifikasi peminjaman melewati tanggal kembali. {kode} = nomor peminjaman, {barang} = kode aset."},
	{Kunci: "notif.template_stok_menipis", Kelompok: "Notifikasi", Tipe: "template", Batas: 600,
		Bawaan:      "Stok {barang} ({kode}) tersisa {jumlah} {unit}, di bawah minimum {minimum} — perlu pengadaan.",
		Placeholder: gabungPlaceholder("minimum", "satuan"),
		Keterangan:  "Isi notifikasi stok habis pakai di bawah minimum. {jumlah} = sisa stok, {unit}/{satuan} = satuan stok, {minimum} = stok minimum."},
	{Kunci: "notif.template_garansi_mendekati_habis", Kelompok: "Notifikasi", Tipe: "template", Batas: 600,
		Bawaan:      "Garansi {kode} ({barang}) berakhir {tanggal} — kelompok {kelompok} (sisa {sisa} hari).",
		Placeholder: gabungPlaceholder("kelompok", "sisa"),
		Keterangan:  "Isi notifikasi garansi mendekati habis. {tanggal} = akhir garansi, {kelompok} = kelompok ambang, {sisa} = sisa hari."},
	// ---- Garansi ----
	{Kunci: "garansi.ambang_hari", Kelompok: "Garansi", Tipe: "daftar_hari", Bawaan: "90,30,7", Batas: 5,
		Keterangan: "Daftar ambang hari pengelompokan pengingat garansi, menurun, pisahkan koma (mis. 90,30,7). Aset tampil bila sisa garansi ≤ ambang terbesar."},
}

func gabungPlaceholder(tambahan ...string) []string {
	out := append([]string{}, PlaceholderUmum...)
	return append(out, tambahan...)
}

// definisiMencari mencari definisi satu kunci di registri.
func definisiMencari(kunci string) *DefinisiKunci {
	for i := range RegistriPengaturan {
		if RegistriPengaturan[i].Kunci == kunci {
			return &RegistriPengaturan[i]
		}
	}
	return nil
}

// polaPlaceholder menangkap token {nama} pada template.
var polaPlaceholder = regexp.MustCompile(`\{([^{}]*)\}`)

// PlaceholderDari mengekstrak nama placeholder dari sebuah template.
func PlaceholderDari(tpl string) []string {
	var out []string
	for _, m := range polaPlaceholder.FindAllStringSubmatch(tpl, -1) {
		out = append(out, m[1])
	}
	return out
}

// validasiNilai memeriksa & menormalkan satu nilai menurut definisinya.
// Fungsi murni (tanpa DB) agar dapat diuji unit. Mengembalikan nilai
// ternormalisasi atau ErrValidasi.
func validasiNilai(def *DefinisiKunci, nilai string) (string, error) {
	switch def.Tipe {
	case "angka":
		n, err := strconv.ParseInt(strings.TrimSpace(nilai), 10, 64)
		if err != nil || n < 0 {
			return "", ErrValidasi{def.Kunci + ": nilai harus bilangan bulat ≥ 0"}
		}
		if def.Batas > 0 && n > def.Batas {
			return "", ErrValidasi{fmt.Sprintf("%s: nilai melebihi batas %d", def.Kunci, def.Batas)}
		}
		return strconv.FormatInt(n, 10), nil
	case "jenjang":
		n, err := strconv.Atoi(strings.TrimSpace(nilai))
		if err != nil || n < 1 || n > 3 {
			return "", ErrValidasi{def.Kunci + ": jenjang harus bilangan 1 sampai 3"}
		}
		return strconv.Itoa(n), nil
	case "daftar_hari":
		mentah := strings.FieldsFunc(nilai, func(r rune) bool { return r == ',' || r == ' ' })
		if len(mentah) == 0 {
			return "", ErrValidasi{def.Kunci + ": daftar hari tidak boleh kosong"}
		}
		if def.Batas > 0 && int64(len(mentah)) > def.Batas {
			return "", ErrValidasi{fmt.Sprintf("%s: paling banyak %d ambang", def.Kunci, def.Batas)}
		}
		seen := map[int]bool{}
		var hari []int
		for _, s := range mentah {
			n, err := strconv.Atoi(s)
			if err != nil || n < 1 || n > 365 {
				return "", ErrValidasi{def.Kunci + ": setiap ambang harus bilangan 1 sampai 365"}
			}
			if !seen[n] {
				seen[n] = true
				hari = append(hari, n)
			}
		}
		sort.Sort(sort.Reverse(sort.IntSlice(hari)))
		parts := make([]string, len(hari))
		for i, h := range hari {
			parts[i] = strconv.Itoa(h)
		}
		return strings.Join(parts, ","), nil
	case "template":
		if strings.TrimSpace(nilai) == "" {
			return "", ErrValidasi{def.Kunci + ": template tidak boleh kosong"}
		}
		if def.Batas > 0 && int64(len(nilai)) > def.Batas {
			return "", ErrValidasi{fmt.Sprintf("%s: template terlalu panjang (maks %d karakter)", def.Kunci, def.Batas)}
		}
		if strings.Count(nilai, "{") != strings.Count(nilai, "}") {
			return "", ErrValidasi{def.Kunci + ": kurung kurawal template tidak seimbang"}
		}
		sah := map[string]bool{}
		for _, p := range def.Placeholder {
			sah[p] = true
		}
		for _, p := range PlaceholderDari(nilai) {
			if !sah[p] {
				return "", ErrValidasi{fmt.Sprintf("%s: placeholder {%s} tidak dikenal untuk template ini", def.Kunci, p)}
			}
		}
		return nilai, nil
	case "email":
		nilai = strings.TrimSpace(nilai)
		if nilai != "" && !strings.Contains(nilai, "@") {
			return "", ErrValidasi{def.Kunci + ": alamat email tidak valid"}
		}
		fallthrough
	default: // teks
		if def.Batas > 0 && int64(len(nilai)) > def.Batas {
			return "", ErrValidasi{fmt.Sprintf("%s: teks terlalu panjang (maks %d karakter)", def.Kunci, def.Batas)}
		}
		return nilai, nil
	}
}

// RenderTemplate mengganti {placeholder} dengan nilai konteksnya.
// Placeholder yang tidak ada di konteks DIBIARKAN apa adanya —
// template tersimpan sudah divalidasi saat disimpan, jadi ini hanya
// jaring pengaman untuk template lama.
func RenderTemplate(tpl string, ctx map[string]string) string {
	out := tpl
	for k, v := range ctx {
		out = strings.ReplaceAll(out, "{"+k+"}", v)
	}
	return out
}

// ParseDaftarHari mengurai nilai daftar_hari menjadi []int menurun.
// Nilai rusak → bawaan 90,30,7 (perilaku sebelum Paket Dinamis).
func ParseDaftarHari(nilai string) []int {
	parts := strings.Split(nilai, ",")
	var out []int
	for _, p := range parts {
		if n, err := strconv.Atoi(strings.TrimSpace(p)); err == nil && n >= 1 {
			out = append(out, n)
		}
	}
	if len(out) == 0 {
		return []int{90, 30, 7}
	}
	sort.Sort(sort.Reverse(sort.IntSlice(out)))
	return out
}

// SettingsService membaca & mengubah pengaturan dinamis.
//
// SaaS Fase 1: pengaturan adalah milik TENANT. Instance dasar
// (CompanyID 0) hanya menghasilkan nilai bawaan registri; jalur yang
// melayani satu perusahaan wajib memakai Untuk(companyID) — salinan
// dangkal yang terikat ke tenant itu.
type SettingsService struct {
	Repo      *repository.SettingRepo
	Logs      *repository.LogRepo
	CompanyID int64
	// NamaPerusahaan (opsional, dipasang cmd/server) menyelesaikan
	// nama perusahaan dari tabel companies untuk cadangan org.nama:
	// kop dokumen & profil organisasi sebuah tenant TIDAK BOLEH
	// pernah jatuh ke nama perusahaan lain (bawaan registri
	// "PT Nusantara Karya" adalah nama perusahaan PERTAMA — hanya
	// sah sebagai bawaan konteks tanpa tenant / CompanyID 0).
	NamaPerusahaan func(companyID int64) string
}

// namaPerusahaanCadangan mengembalikan nama companies milik tenant
// service ini ("" bila resolver tak terpasang / tak ditemukan).
func (s *SettingsService) namaPerusahaanCadangan() string {
	if s == nil || s.NamaPerusahaan == nil || s.CompanyID <= 0 {
		return ""
	}
	return strings.TrimSpace(s.NamaPerusahaan(s.CompanyID))
}

// Untuk mengembalikan salinan service yang terikat ke satu tenant.
func (s *SettingsService) Untuk(companyID int64) *SettingsService {
	if s == nil {
		return nil
	}
	cp := *s
	cp.CompanyID = companyID
	return &cp
}

// Nilai mengembalikan nilai efektif satu kunci pada tenant service
// ini: baris DB bila ada, selain itu bawaan registri. Kunci tak
// dikenal → "".
//
// Pengecualian org.nama (audit statis 2026-11-02): bawaan registri
// kunci ini adalah nama perusahaan pertama, jadi untuk tenant
// berlaku urutan: baris DB bernilai → NAMA PERUSAHAAN SENDIRI
// (tabel companies) → barulah bawaan registri. Tanpa ini, tenant
// yang belum pernah menyimpan org.nama — atau yang mengosongkannya
// — akan mencetak dokumen berkop perusahaan lain.
func (s *SettingsService) Nilai(kunci string) string {
	def := definisiMencari(kunci)
	if def == nil {
		return ""
	}
	if s != nil && s.Repo != nil && s.CompanyID > 0 {
		if row, err := s.Repo.Find(s.CompanyID, kunci); err == nil && row != nil {
			if kunci == "org.nama" && strings.TrimSpace(row.Value) == "" {
				if nama := s.namaPerusahaanCadangan(); nama != "" {
					return nama
				}
			}
			return row.Value
		}
	}
	if kunci == "org.nama" {
		if nama := s.namaPerusahaanCadangan(); nama != "" {
			return nama
		}
	}
	return def.Bawaan
}

// SettingView adalah bentuk API satu pengaturan (nilai efektif + asal).
type SettingView struct {
	Kunci       string   `json:"kunci"`
	Nilai       string   `json:"nilai"`
	NilaiBawaan string   `json:"nilai_bawaan"`
	Tipe        string   `json:"tipe"`
	Kelompok    string   `json:"kelompok"`
	Keterangan  string   `json:"keterangan"`
	Placeholder []string `json:"placeholder,omitempty"`
	DiubahOleh  string   `json:"diubah_oleh,omitempty"`
	DiubahPada  string   `json:"diubah_pada,omitempty"`
}

// Semua mengembalikan seluruh pengaturan efektif tenant service
// ini untuk halaman Pengaturan (registri digabung baris DB).
func (s *SettingsService) Semua() ([]SettingView, error) {
	rows, err := s.Repo.All(s.CompanyID)
	if err != nil {
		return nil, err
	}
	byKey := map[string]*models.Setting{}
	for i := range rows {
		byKey[rows[i].Key] = &rows[i]
	}
	out := []SettingView{}
	for _, def := range RegistriPengaturan {
		v := SettingView{
			Kunci: def.Kunci, Nilai: def.Bawaan, NilaiBawaan: def.Bawaan,
			Tipe: def.Tipe, Kelompok: def.Kelompok, Keterangan: def.Keterangan,
			Placeholder: def.Placeholder,
		}
		if row := byKey[def.Kunci]; row != nil {
			v.Nilai = row.Value
			v.DiubahOleh = row.UpdatedBy
			v.DiubahPada = row.UpdatedAt
		}
		if def.Kunci == "org.nama" {
			// Nilai efektif & "bawaan" yang ditampilkan ke tenant ini
			// mengikuti resolusi Nilai(): cadangan nama perusahaan
			// SENDIRI — jangan pernah menampilkan nama perusahaan
			// pertama sebagai bawaan tenant lain.
			v.Nilai = s.Nilai(def.Kunci)
			if nama := s.namaPerusahaanCadangan(); nama != "" {
				v.NilaiBawaan = nama
			}
		}
		out = append(out, v)
	}
	return out, nil
}

// Ubah memvalidasi & menyimpan sekumpulan perubahan sekaligus.
// Semua kunci divalidasi LEBIH DULU — satu nilai tak sah membatalkan
// seluruh simpanan (tidak ada perubahan separuh). Hanya nilai yang
// benar-benar berubah yang ditulis & dicatat di log aktivitas.
// Mengembalikan daftar kunci yang berubah.
func (s *SettingsService) Ubah(actor *util.Claims, masukan map[string]string) ([]string, error) {
	// Urutkan kunci agar pemrosesan & log deterministik.
	kuncis := make([]string, 0, len(masukan))
	for k := range masukan {
		kuncis = append(kuncis, k)
	}
	sort.Strings(kuncis)

	type rencana struct {
		def        *DefinisiKunci
		lama, baru string
	}
	var daftar []rencana
	for _, k := range kuncis {
		def := definisiMencari(k)
		if def == nil {
			return nil, ErrValidasi{"kunci pengaturan tidak dikenal: " + k}
		}
		baru, err := validasiNilai(def, masukan[k])
		if err != nil {
			return nil, err
		}
		lama := s.Nilai(k)
		if baru != lama {
			daftar = append(daftar, rencana{def, lama, baru})
		}
	}
	berubah := []string{}
	for _, r := range daftar {
		row := &models.Setting{
			CompanyID: actor.CompanyID,
			Key:       r.def.Kunci, Value: r.baru, Type: r.def.Tipe,
			Description: r.def.Keterangan, UpdatedBy: actor.Name,
		}
		if err := s.Repo.Upsert(row); err != nil {
			return berubah, err
		}
		berubah = append(berubah, r.def.Kunci)
		if s.Logs != nil {
			_ = s.Logs.Insert(models.ActivityLog{
				CompanyID: actor.CompanyID,
				UserID:    &actor.UserID, UserName: actor.Name, Action: "SETTINGS_UPDATE",
				Entity: "settings", EntityID: r.def.Kunci,
				Description: "Mengubah pengaturan " + r.def.Kunci,
				Changes:     "nilai: " + tampilNilai(r.lama) + " → " + tampilNilai(r.baru),
			})
		}
	}
	return berubah, nil
}

// tampilNilai membuat nilai kosong terbaca di log perubahan.
func tampilNilai(v string) string {
	if v == "" {
		return "(kosong)"
	}
	return v
}

// angkaEfektif membaca nilai efektif satu kunci sebagai int64 dengan
// nilai cadangan bila rusak (tidak seharusnya terjadi — semua tulisan
// lewat validasi).
func (s *SettingsService) angkaEfektif(kunci string, cadangan int64) int64 {
	if n, err := strconv.ParseInt(strings.TrimSpace(s.Nilai(kunci)), 10, 64); err == nil {
		return n
	}
	return cadangan
}

// AturanJenjang menyusun aturan persetujuan efektif dari pengaturan —
// dibaca mesin persetujuan SETIAP pengajuan baru dibuat, lalu hasilnya
// menjadi potret di baris pengajuan (lihat ApprovalEngine.Buat).
func (s *SettingsService) AturanJenjang() AturanJenjang {
	return AturanJenjang{
		AmbangNilaiTinggi:  s.angkaEfektif("approval.threshold_nilai_tinggi", AmbangNilaiTinggi),
		JenjangPeminjaman:  int(s.angkaEfektif("approval.jenjang_peminjaman", 1)),
		JenjangMutasi:      int(s.angkaEfektif("approval.jenjang_mutasi", 1)),
		JenjangPenghapusan: int(s.angkaEfektif("approval.jenjang_penghapusan", 2)),
	}
}

// AmbangGaransi mengembalikan daftar ambang hari pengingat garansi
// (menurun) dari pengaturan.
func (s *SettingsService) AmbangGaransi() []int {
	return ParseDaftarHari(s.Nilai("garansi.ambang_hari"))
}

// ProfilOrganisasi adalah profil tampilan organisasi untuk kop dokumen.
type ProfilOrganisasi struct {
	Nama    string `json:"nama"`
	KopTeks string `json:"kop_teks"`
	Alamat  string `json:"alamat"`
	Telepon string `json:"telepon"`
	Email   string `json:"email"`
}

// ProfilOrganisasi membaca profil organisasi efektif dari pengaturan.
func (s *SettingsService) ProfilOrganisasi() ProfilOrganisasi {
	return ProfilOrganisasi{
		Nama:    s.Nilai("org.nama"),
		KopTeks: s.Nilai("org.kop_teks"),
		Alamat:  s.Nilai("org.alamat"),
		Telepon: s.Nilai("org.telepon"),
		Email:   s.Nilai("org.email"),
	}
}

// KunciTemplateNotif memetakan jenis peristiwa ke kunci templatenya.
// Jenis peristiwa tanpa template (jadwal, laporan rusak) → "".
func KunciTemplateNotif(eventType string) string {
	switch eventType {
	case "persetujuan_menunggu", "peminjaman_terlambat", "stok_menipis", "garansi_mendekati_habis":
		return "notif.template_" + eventType
	}
	return ""
}
