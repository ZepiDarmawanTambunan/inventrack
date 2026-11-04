package repository

import (
	"errors"
	"fmt"
	"strings"

	"gorm.io/gorm"

	"inventrack/backend/internal/models"
)

// ItemRepo mengakses tabel items, categories, rooms, warehouses, consumable_stocks.
//
// Catatan kinerja: relasi Item→Category dibaca dengan Preload (satu query
// tambahan untuk semua baris, bukan satu query per baris / N+1). Filter
// kategori memakai JOIN yang disengaja karena filternya atas nama kategori.
type ItemRepo struct{ DB *gorm.DB }

// ItemFilter adalah parameter pencarian daftar inventaris.
// CompanyID membatasi hasil ke satu perusahaan (SaaS — penegakan
// isolasi tenant di tingkat data). ScopeUnitID (bila tidak nil)
// membatasi hasil ke satu unit kerja — penegakan "cakupan unit".
type ItemFilter struct {
	CompanyID   int64
	Category    string
	Status      string
	Location    string
	UnitID      *int64 // dari filter eksplisit pengguna
	Search      string
	ScopeUnitID *int64 // dari peran pengguna (tidak bisa dilewati dari query string)
}

// fillCategory menyalin nama kategori dari relasi yang di-Preload.
func fillCategory(it *models.Item) {
	if it.CategoryRel != nil {
		it.Category = it.CategoryRel.Name
	}
}

// queryList menyusun rantai query daftar barang (filter +
// perusahaan + cakupan unit) TANPA urutan/limit — dipakai bersama
// oleh List (utuh) dan ListHalaman (COUNT + LIMIT/OFFSET).
func (r *ItemRepo) queryList(f ItemFilter) *gorm.DB {
	q := r.DB.Model(&models.Item{}).Preload("CategoryRel").
		Where("items.company_id = ?", f.CompanyID)
	if f.Category != "" {
		q = q.Joins("JOIN categories ON categories.id = items.category_id").
			Where("categories.name = ?", f.Category)
	}
	if f.ScopeUnitID != nil {
		q = q.Where("items.unit_id = ?", *f.ScopeUnitID)
	}
	if f.UnitID != nil {
		q = q.Where("items.unit_id = ?", *f.UnitID)
	}
	if f.Status != "" {
		q = q.Where("items.status = ?", f.Status)
	}
	if f.Location != "" {
		q = q.Where("items.location_code = ?", f.Location)
	}
	if f.Search != "" {
		// Karakter % dan _ pada kata kunci adalah WILDCARD LIKE —
		// tanpa pelolosan, mencari "%" mengembalikan SEMUA baris
		// (temuan ronde review). Lolapkan agar pencarian selalu
		// literal; MySQL memakai backslash sebagai escape bawaan LIKE.
		aman := strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`).Replace(f.Search)
		like := "%" + aman + "%"
		q = q.Where("items.name LIKE ? OR items.code LIKE ? OR items.brand LIKE ? OR items.custodian LIKE ?",
			like, like, like, like)
	}
	return q
}

// List mengembalikan daftar barang sesuai filter + perusahaan +
// cakupan unit.
func (r *ItemRepo) List(f ItemFilter) ([]models.Item, error) {
	out := []models.Item{}
	if err := r.queryList(f).Order("items.code").Find(&out).Error; err != nil {
		return nil, err
	}
	for i := range out {
		fillCategory(&out[i])
	}
	return out, nil
}

// ListHalaman adalah varian terpaginasi dari List (S36): total
// dihitung dengan filter & cakupan yang SAMA persis, lalu hanya
// irisan halaman yang diambil dari SQL (LIMIT/OFFSET). Urutan
// identik dengan List (items.code) agar halaman stabil.
func (r *ItemRepo) ListHalaman(f ItemFilter, limit, offset int) ([]models.Item, int64, error) {
	var total int64
	if err := r.queryList(f).Count(&total).Error; err != nil {
		return nil, 0, err
	}
	out := []models.Item{}
	if err := r.queryList(f).Order("items.code").Limit(limit).Offset(offset).Find(&out).Error; err != nil {
		return nil, 0, err
	}
	for i := range out {
		fillCategory(&out[i])
	}
	return out, total, nil
}

// FindByID mengambil satu barang milik tenant (tanpa cakupan unit —
// cakupan diperiksa service). Barang milik perusahaan lain dianggap
// tidak ada (nil), bukan bocor.
// FindCategoryByID mengambil satu kategori milik tenant dari id-nya.
func (r *ItemRepo) FindCategoryByID(companyID, id int64) (*models.Category, error) {
	var c models.Category
	err := r.DB.Where("company_id = ?", companyID).First(&c, id).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, nil
	}
	return &c, err
}

// FindBySerial mencari barang bernomor seri tertentu dalam tenant
// (untuk penjaga duplikat nomor seri — nomor seri pabrik bersifat
// unik per barang dalam satu perusahaan).
func (r *ItemRepo) FindBySerial(companyID int64, serial string) (*models.Item, error) {
	var it models.Item
	err := r.DB.Where("company_id = ? AND serial_number = ?", companyID, serial).First(&it).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, nil
	}
	return &it, err
}

func (r *ItemRepo) FindByID(companyID, id int64) (*models.Item, error) {
	var it models.Item
	err := r.DB.Where("company_id = ?", companyID).Preload("CategoryRel").First(&it, id).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	fillCategory(&it)
	return &it, nil
}

// CategoryByName mencari kategori milik tenant dari namanya.
func (r *ItemRepo) CategoryByName(companyID int64, name string) (*models.Category, error) {
	var c models.Category
	err := r.DB.Where("company_id = ? AND name = ?", companyID, name).First(&c).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, nil
	}
	return &c, err
}

// ListCategories mengembalikan kategori milik tenant.
func (r *ItemRepo) ListCategories(companyID int64) ([]models.Category, error) {
	out := []models.Category{}
	err := r.DB.Where("company_id = ?", companyID).Order("name").Find(&out).Error
	return out, err
}

// MaxCodeSuffix mengembalikan nomor urut terbesar untuk prefiks kode
// tertentu dalam tenant (mis. prefiks "ELK" → kode INV-ELK-0016 → 16),
// untuk membuat kode otomatis per perusahaan.
func (r *ItemRepo) MaxCodeSuffix(companyID int64, prefix string) (int, error) {
	var codes []string
	if err := r.DB.Model(&models.Item{}).
		Where("company_id = ? AND code LIKE ?", companyID, "INV-"+prefix+"-%").
		Pluck("code", &codes).Error; err != nil {
		return 0, err
	}
	max := 0
	for _, code := range codes {
		var n int
		if _, err := fmt.Sscanf(code[strings.LastIndex(code, "-")+1:], "%d", &n); err == nil && n > max {
			max = n
		}
	}
	return max, nil
}

// Insert menyimpan barang baru dan mengembalikan ID-nya. Kode aset
// dibuat dari MAX urut + 1 sehingga dua pembuatan bersamaan dapat
// berebut kode yang sama — tabrakan indeks unik kode dicoba ulang
// dengan urut terbaru (lihat nomor.go).
func (r *ItemRepo) Insert(it *models.Item, categoryID int64) (int64, error) {
	it.CategoryID = categoryID
	err := buatBernomor(
		func() error { return r.DB.Create(it).Error },
		func() error {
			bagian := strings.Split(it.Code, "-")
			if len(bagian) != 3 {
				return fmt.Errorf("format kode aset tidak dikenal: %s", it.Code)
			}
			maks, err := r.MaxCodeSuffix(it.CompanyID, bagian[1])
			if err != nil {
				return err
			}
			it.Code = fmt.Sprintf("INV-%s-%04d", bagian[1], maks+1)
			return nil
		})
	if err != nil {
		return 0, err
	}
	return it.ID, nil
}

// Update menyimpan perubahan barang yang sudah ada (dijaga
// company_id pemiliknya pada klausa Where).
func (r *ItemRepo) Update(it *models.Item, categoryID int64) error {
	it.CategoryID = categoryID
	err := r.DB.Model(&models.Item{}).
		Where("id = ? AND company_id = ?", it.ID, it.CompanyID).
		Updates(map[string]any{
			"name": it.Name, "category_id": categoryID, "brand": it.Brand,
			"location_code": it.LocationCode, "unit_id": it.UnitID,
			"custodian": it.Custodian, "condition_state": it.Condition,
			"status": it.Status, "acquisition_value": it.AcquisitionValue,
			"acquisition_year": it.AcquisitionYear, "serial_number": it.SerialNumber,
			"serial_state": it.SerialState, "photo_overall": it.PhotoOverall,
			"photo_nameplate": it.PhotoNameplate, "invoice_status": it.InvoiceStatus,
			"updated_at": gorm.Expr("CURRENT_TIMESTAMP"),
		}).Error
	return err
}

// ListLocations menggabungkan ruangan & gudang milik tenant menjadi
// daftar lokasi seragam, lengkap dengan nama unit pemiliknya
// (dua query join, bukan per baris).
func (r *ItemRepo) ListLocations(companyID int64) ([]models.Location, error) {
	out := []models.Location{}
	type roomRow struct {
		Code      string
		Name      string
		Gedung    string
		Lantai    string
		UnitID    int64
		Unit      string
		Custodian string
	}
	var rooms []roomRow
	err := r.DB.Table("rooms").
		Select("rooms.code, rooms.name, buildings.name AS gedung, floors.name AS lantai, rooms.unit_id, units.name AS unit, COALESCE(rooms.custodian, '') AS custodian").
		Joins("JOIN floors ON floors.id = rooms.floor_id").
		Joins("JOIN buildings ON buildings.id = floors.building_id").
		Joins("JOIN units ON units.id = rooms.unit_id").
		Where("rooms.company_id = ?", companyID).
		Order("rooms.name").Scan(&rooms).Error
	if err != nil {
		return nil, err
	}
	for _, rm := range rooms {
		out = append(out, models.Location{
			Code: rm.Code, Name: rm.Name, Type: "ruangan",
			Detail: rm.Gedung + " · " + rm.Lantai, UnitID: rm.UnitID, Unit: rm.Unit,
			Custodian: rm.Custodian,
		})
	}
	type whRow struct {
		Code      string
		Name      string
		Address   string
		UnitID    int64
		Unit      string
		Custodian string
	}
	var whs []whRow
	err = r.DB.Table("warehouses").
		Select("warehouses.code, warehouses.name, warehouses.address, warehouses.unit_id, units.name AS unit, COALESCE(warehouses.custodian, '') AS custodian").
		Joins("JOIN units ON units.id = warehouses.unit_id").
		Where("warehouses.company_id = ?", companyID).
		Order("warehouses.name").Scan(&whs).Error
	if err != nil {
		return nil, err
	}
	for _, w := range whs {
		out = append(out, models.Location{
			Code: w.Code, Name: w.Name, Type: "gudang",
			Detail: w.Address, UnitID: w.UnitID, Unit: w.Unit,
			Custodian: w.Custodian,
		})
	}
	return out, nil
}

// LocationByCode mencari satu lokasi milik tenant dari kodenya.
func (r *ItemRepo) LocationByCode(companyID int64, code string) (*models.Location, error) {
	locs, err := r.ListLocations(companyID)
	if err != nil {
		return nil, err
	}
	for i := range locs {
		if locs[i].Code == code {
			return &locs[i], nil
		}
	}
	return nil, nil
}

// ListStocks mengembalikan stok habis pakai milik tenant
// (untuk agregat dashboard & gudang).
func (r *ItemRepo) ListStocks(companyID int64) ([]models.ConsumableStock, error) {
	type stockRow struct {
		models.ConsumableStock
		GudangNama string
	}
	var rows []stockRow
	err := r.DB.Table("consumable_stocks").
		Select("consumable_stocks.*, COALESCE(warehouses.name, consumable_stocks.warehouse_code) AS gudang_nama").
		Joins("LEFT JOIN warehouses ON warehouses.code = consumable_stocks.warehouse_code AND warehouses.company_id = consumable_stocks.company_id").
		Where("consumable_stocks.company_id = ?", companyID).
		Order("consumable_stocks.code").Scan(&rows).Error
	if err != nil {
		return nil, err
	}
	out := []models.ConsumableStock{}
	for _, row := range rows {
		s := row.ConsumableStock
		s.Warehouse = row.GudangNama
		out = append(out, s)
	}
	return out, nil
}
