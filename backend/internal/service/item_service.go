package service

import (
	"errors"
	"fmt"
	"strings"
	"time"

	"inventrack/backend/internal/models"
	"inventrack/backend/internal/repository"
	"inventrack/backend/internal/util"
)

// ItemService menerapkan aturan bisnis inventaris:
// kode otomatis, gerbang bukti registrasi, status awal, koreksi beralasan,
// dan pengayaan nilai buku + nama lokasi/unit pada setiap hasil baca.
type ItemService struct {
	Items *repository.ItemRepo
	Users *repository.UserRepo
	Logs  *repository.LogRepo
}

// CreateItemInput adalah data tambah barang LAMA (fisik sudah ada di lokasi).
// Catatan M1: bukti foto disederhanakan menjadi flag boolean (foto sudah
// diunggah/diambil petugas) — unggahan berkas aslinya menyusul di M2.
type CreateItemInput struct {
	Name             string `json:"nama"`
	Category         string `json:"kategori"`
	Brand            string `json:"merk"`
	LocationCode     string `json:"lokasi_kode"`
	Custodian        string `json:"penanggung_jawab"`
	Condition        string `json:"kondisi"`
	AcquisitionValue int64  `json:"nilai_perolehan"`
	AcquisitionYear  int    `json:"tahun_perolehan"`
	Source           string `json:"sumber_perolehan"`
	SerialNumber     string `json:"nomor_seri"`
	SerialState      string `json:"keadaan_seri"` // "ya" | "rusak" | "tidak"
	PhotoOverall     bool   `json:"foto_keseluruhan"`
	PhotoNameplate   bool   `json:"foto_nameplate"`
	InvoiceStatus    string `json:"status_faktur"` // "diunggah" | "kemudian"
}

// UpdateItemInput adalah data edit barang; Alasan WAJIB diisi (koreksi berjejak).
type UpdateItemInput struct {
	CreateItemInput
	Status string `json:"status"`
	Reason string `json:"alasan"`
}

// Enrich melengkapi item dengan nilai buku, nama lokasi & nama unit.
func (s *ItemService) Enrich(it *models.Item) *models.Item {
	it.BookValue = util.NilaiBuku(it.AcquisitionValue, it.Category, it.AcquisitionYear, time.Now().Year())
	if loc, err := s.Items.LocationByCode(it.CompanyID, it.LocationCode); err == nil && loc != nil {
		it.LocationName = loc.Name
		it.LocationDetail = loc.Detail
	}
	if name, err := s.Users.UnitName(it.UnitID); err == nil {
		it.UnitName = name
	}
	return it
}

// List mengambil daftar barang (sudah dibatasi cakupan oleh handler/middleware).
func (s *ItemService) List(f repository.ItemFilter) ([]models.Item, error) {
	items, err := s.Items.List(f)
	if err != nil {
		return nil, err
	}
	for i := range items {
		s.Enrich(&items[i])
	}
	return items, nil
}

// ListHalaman adalah varian terpaginasi dari List (S36):
// pengayaan hanya menyentuh irisan halaman yang tampil.
func (s *ItemService) ListHalaman(f repository.ItemFilter, limit, offset int) ([]models.Item, int64, error) {
	items, total, err := s.Items.ListHalaman(f, limit, offset)
	if err != nil {
		return nil, 0, err
	}
	for i := range items {
		s.Enrich(&items[i])
	}
	return items, total, nil
}

// Get mengambil satu barang milik tenant; mengembalikan
// ErrDiLuarCakupan bila barang berada di luar cakupan unit pengguna.
// Barang perusahaan lain = tidak ada (nil).
func (s *ItemService) Get(companyID, id int64, scopeUnitID *int64) (*models.Item, error) {
	it, err := s.Items.FindByID(companyID, id)
	if err != nil || it == nil {
		return it, err
	}
	if scopeUnitID != nil && it.UnitID != *scopeUnitID {
		return nil, ErrDiLuarCakupan
	}
	return s.Enrich(it), nil
}

// ErrDiLuarCakupan: pengguna mencoba mengakses data unit lain.
var ErrDiLuarCakupan = errors.New("barang berada di luar cakupan unit Anda")

// ErrValidasi: masukan tidak memenuhi aturan bisnis (pesan siap tampil ke pengguna).
type ErrValidasi struct{ Msg string }

func (e ErrValidasi) Error() string { return e.Msg }

// ErrTidakKetemu: sumber daya yang dirujuk (id/nama/kode pada URL atau
// body) tidak ada. Dipetakan handler ke 404 agar kontrak status API
// konsisten — GET /items/999999 sejak awal menjawab 404, tetapi jalur
// aksi (POST/PUT pada id yang sama) dulu menjawab 422 karena service
// membungkusnya sebagai ErrValidasi (temuan probe API menyeluruh:
// belasan endpoint aksi tidak konsisten soal sumber daya hilang).
type ErrTidakKetemu struct{ Msg string }

func (e ErrTidakKetemu) Error() string { return e.Msg }

// validateEvidence menerapkan GERBANG BUKTI registrasi barang lama:
// foto keseluruhan selalu wajib; foto nameplate wajib-bersyarat — hanya bila
// barang memang bernomor seri (keadaan_seri = "ya"). Foto label aset TIDAK
// diminta di sini karena label baru lahir setelah barang tersimpan.
func validateEvidence(in CreateItemInput) error {
	if strings.TrimSpace(in.Name) == "" {
		return ErrValidasi{"nama barang wajib diisi"}
	}
	// Nama tanpa batas panjang merusak keterbacaan tabel, label, dan
	// dokumen cetak (kolom nama adalah TEXT — string ribuan karakter
	// tersimpan apa adanya; temuan ronde review).
	if len([]rune(in.Name)) > 200 {
		return ErrValidasi{"nama barang maksimal 200 karakter"}
	}
	// Integritas data keuangan (temuan uji manual Fase B): nilai perolehan
	// negatif akan mengotori total dashboard & laporan, dan tahun perolehan
	// di luar rentang wajar merusak hitungan penyusutan. Nilai 0 tetap
	// diizinkan (barang hibah/donasi memang bisa tanpa nilai perolehan).
	if in.AcquisitionValue < 0 {
		return ErrValidasi{"nilai perolehan tidak boleh negatif"}
	}
	if in.AcquisitionYear < 1990 || in.AcquisitionYear > time.Now().Year() {
		return ErrValidasi{"tahun perolehan harus antara 1990 dan tahun berjalan"}
	}
	if !in.PhotoOverall {
		return ErrValidasi{"foto keseluruhan barang wajib ada sebelum menyimpan"}
	}
	if in.SerialState == "ya" && !in.PhotoNameplate {
		return ErrValidasi{"barang bernomor seri wajib disertai foto nomor seri pabrik (nameplate)"}
	}
	return nil
}

// Create mendaftarkan barang lama: kode inventaris dibuat otomatis mengikuti
// kategori (INV-<prefiks>-<urut 4 digit>) dan status awal SELALU
// "Menunggu Pelabelan" (tahap Pelabelan pada siklus 5 tahap prototipe).
func (s *ItemService) Create(actor *util.Claims, in CreateItemInput) (*models.Item, error) {
	return s.create(actor, in, "")
}

// CreateFromDraft adalah pendaftaran aset dari DRAF REGISTRASI penerimaan
// (M2): aturan persis sama dengan Create, ditambah nomor GR disimpan di
// aset sebagai gr_ref — benang merah penerimaan → registrasi → detail aset.
func (s *ItemService) CreateFromDraft(actor *util.Claims, in CreateItemInput, grRef string) (*models.Item, error) {
	return s.create(actor, in, grRef)
}

func (s *ItemService) create(actor *util.Claims, in CreateItemInput, grRef string) (*models.Item, error) {
	if err := validateEvidence(in); err != nil {
		return nil, err
	}
	cat, err := s.Items.CategoryByName(actor.CompanyID, in.Category)
	if err != nil {
		return nil, err
	}
	if cat == nil {
		return nil, ErrValidasi{"kategori tidak dikenal: " + in.Category}
	}
	loc, err := s.Items.LocationByCode(actor.CompanyID, in.LocationCode)
	if err != nil {
		return nil, err
	}
	if loc == nil {
		return nil, ErrValidasi{"lokasi tidak dikenal: " + in.LocationCode}
	}
	// Pengguna bercakupan unit_sendiri hanya boleh mencatat barang
	// untuk unitnya sendiri (RBAC dinamis: sifat peran, bukan nama).
	unitID := loc.UnitID
	if actorScoped(actor) {
		su := scopedUnit(actor)
		if su == nil || loc.UnitID != *su {
			return nil, ErrDiLuarCakupan
		}
		unitID = *su
	}
	// Nomor seri pabrik bersifat unik per barang fisik — dua barang
	// tidak mungkin berbagi nomor seri yang sama. Dulu duplikat
	// diterima apa adanya (temuan probe API menyeluruh); penjaga ini
	// hanya berlaku bila barang memang bernomor seri (keadaan "ya")
	// dan nomornya terisi.
	if in.SerialState == "ya" && strings.TrimSpace(in.SerialNumber) != "" {
		if sama, err := s.Items.FindBySerial(actor.CompanyID, strings.TrimSpace(in.SerialNumber)); err != nil {
			return nil, err
		} else if sama != nil {
			return nil, ErrValidasi{"nomor seri sudah dipakai barang " + sama.Code + ": " + in.SerialNumber}
		}
	}
	maxSuffix, err := s.Items.MaxCodeSuffix(actor.CompanyID, cat.CodePrefix)
	if err != nil {
		return nil, err
	}
	serialState := in.SerialState
	if serialState == "" {
		serialState = "tidak"
	}
	invoice := in.InvoiceStatus
	if invoice == "" {
		invoice = "kemudian"
	}
	condition := in.Condition
	if condition == "" {
		condition = "Baik"
	}
	source := in.Source
	if source == "" {
		source = "Pembelian"
	}
	it := &models.Item{
		CompanyID:        actor.CompanyID,
		Code:             fmt.Sprintf("INV-%s-%04d", cat.CodePrefix, maxSuffix+1),
		Name:             in.Name,
		Category:         in.Category,
		Brand:            in.Brand,
		LocationCode:     in.LocationCode,
		UnitID:           unitID,
		Custodian:        in.Custodian,
		Condition:        condition,
		Status:           "Menunggu Pelabelan",
		AcquisitionValue: in.AcquisitionValue,
		AcquisitionYear:  in.AcquisitionYear,
		Source:           source,
		SerialNumber:     in.SerialNumber,
		SerialState:      serialState,
		PhotoOverall:     in.PhotoOverall,
		PhotoNameplate:   in.PhotoNameplate,
		InvoiceStatus:    invoice,
		GRRef:            grRef,
	}
	id, err := s.Items.Insert(it, cat.ID)
	if err != nil {
		return nil, err
	}
	it.ID = id
	asalGR := ""
	if grRef != "" {
		asalGR = " dari penerimaan " + grRef
	}
	_ = s.Logs.Insert(models.ActivityLog{
		CompanyID: actor.CompanyID,
		UserID:    &actor.UserID, UserName: actor.Name, Action: "CREATE", Entity: "items",
		EntityID: it.Code, Description: "Mendaftarkan barang " + it.Code + " — " + it.Name +
			" (status awal: Menunggu Pelabelan)" + asalGR,
	})
	return s.Enrich(it), nil
}

// Update mengubah barang dengan alasan koreksi WAJIB. Setiap field yang berubah
// dicatat sebagai "field: sebelum → sesudah" di log aktivitas.
func (s *ItemService) Update(actor *util.Claims, id int64, in UpdateItemInput) (*models.Item, error) {
	if strings.TrimSpace(in.Reason) == "" {
		return nil, ErrValidasi{"alasan koreksi wajib diisi — setiap perubahan data harus berjejak"}
	}
	if err := validateEvidence(in.CreateItemInput); err != nil {
		return nil, err
	}
	old, err := s.Items.FindByID(actor.CompanyID, id)
	if err != nil {
		return nil, err
	}
	if old == nil {
		return nil, nil
	}
	if actorScoped(actor) {
		su := scopedUnit(actor)
		if su == nil || old.UnitID != *su {
			return nil, ErrDiLuarCakupan
		}
	}
	cat, err := s.Items.CategoryByName(actor.CompanyID, in.Category)
	if err != nil {
		return nil, err
	}
	if cat == nil {
		return nil, ErrValidasi{"kategori tidak dikenal: " + in.Category}
	}
	loc, err := s.Items.LocationByCode(actor.CompanyID, in.LocationCode)
	if err != nil {
		return nil, err
	}
	if loc == nil {
		return nil, ErrValidasi{"lokasi tidak dikenal: " + in.LocationCode}
	}
	// Penjaga duplikat nomor seri juga berlaku saat koreksi: nomor
	// seri hasil edit tidak boleh menabrak barang LAIN.
	if in.SerialState == "ya" && strings.TrimSpace(in.SerialNumber) != "" {
		if sama, err := s.Items.FindBySerial(actor.CompanyID, strings.TrimSpace(in.SerialNumber)); err != nil {
			return nil, err
		} else if sama != nil && sama.ID != old.ID {
			return nil, ErrValidasi{"nomor seri sudah dipakai barang " + sama.Code + ": " + in.SerialNumber}
		}
	}

	// Nilai EFEKTIF untuk field opsional: string kosong pada input berarti
	// "field tidak dikirim — pertahankan nilai lama" (guard yang sama
	// seperti saat menyusun upd di bawah). Diff WAJIB dihitung dari nilai
	// efektif ini; membandingkan input mentah menghasilkan baris hantu
	// "status: X → (kosong)" di log untuk field yang sebenarnya tidak
	// berubah (perbaikan M5 atas warisan M1).
	effCondition := old.Condition
	if in.Condition != "" {
		effCondition = in.Condition
	}
	effStatus := old.Status
	if in.Status != "" {
		effStatus = in.Status
	}

	// Susun daftar perubahan (sebelum → sesudah) untuk audit trail.
	type perubahan struct{ field, sebelum, sesudah string }
	var diffs []perubahan
	add := func(field, sebelum, sesudah string) {
		if sebelum != sesudah {
			diffs = append(diffs, perubahan{field, sebelum, sesudah})
		}
	}
	add("nama", old.Name, in.Name)
	add("kategori", old.Category, in.Category)
	add("merk", old.Brand, in.Brand)
	add("lokasi", old.LocationCode, in.LocationCode)
	add("penanggung_jawab", old.Custodian, in.Custodian)
	add("kondisi", old.Condition, effCondition)
	add("status", old.Status, effStatus)
	add("nilai_perolehan", fmt.Sprint(old.AcquisitionValue), fmt.Sprint(in.AcquisitionValue))
	add("tahun_perolehan", fmt.Sprint(old.AcquisitionYear), fmt.Sprint(in.AcquisitionYear))
	add("nomor_seri", old.SerialNumber, in.SerialNumber)

	upd := *old
	upd.Name = in.Name
	upd.Category = in.Category
	upd.Brand = in.Brand
	upd.LocationCode = in.LocationCode
	upd.UnitID = loc.UnitID
	if su := scopedUnit(actor); su != nil {
		upd.UnitID = *su
	}
	upd.Custodian = in.Custodian
	upd.Condition = effCondition
	upd.Status = effStatus
	upd.AcquisitionValue = in.AcquisitionValue
	upd.AcquisitionYear = in.AcquisitionYear
	upd.SerialNumber = in.SerialNumber
	if in.SerialState != "" {
		upd.SerialState = in.SerialState
	}
	upd.PhotoOverall = in.PhotoOverall
	upd.PhotoNameplate = in.PhotoNameplate
	if in.InvoiceStatus != "" {
		upd.InvoiceStatus = in.InvoiceStatus
	}
	if err := s.Items.Update(&upd, cat.ID); err != nil {
		return nil, err
	}
	parts := make([]string, len(diffs))
	for i, d := range diffs {
		parts[i] = fmt.Sprintf("%s: %s → %s", d.field, d.sebelum, d.sesudah)
	}
	_ = s.Logs.Insert(models.ActivityLog{
		CompanyID: actor.CompanyID,
		UserID:    &actor.UserID, UserName: actor.Name, Action: "UPDATE", Entity: "items",
		EntityID: upd.Code, Description: "Mengoreksi data barang " + upd.Code + " — " + upd.Name,
		Reason: in.Reason, Changes: strings.Join(parts, "; "),
	})
	return s.Enrich(&upd), nil
}
