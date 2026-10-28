package repository

// Repository M4 (GORM): sesi & daftar periksa stock opname, outbox
// notifikasi + pengaturan pemicu, data master lokasi (gedung/lantai/
// ruangan/gudang/zona), dan administrasi pengguna. Seperti lapisan
// repository milestone sebelumnya: hanya query — aturan di service.

import (
	"errors"

	"gorm.io/gorm"

	"inventrack/backend/internal/models"
)

// ---------- Stock Opname ----------

// OpnameRepo mengakses tabel opname_sessions & opname_items.
type OpnameRepo struct{ DB *gorm.DB }

// NextOpnameNo: OPN-<tahun>-<urut 3 digit>.
func (r *OpnameRepo) NextOpnameNo(year int) (string, error) {
	return nextNo(r.DB, "opname_sessions", "opname_no", "OPN-"+itoa(year)+"-", 3)
}

// NextBANo: nomor Berita Acara Opname BAO-<tahun>-<urut 4 digit>.
func (r *OpnameRepo) NextBANo(year int) (string, error) {
	return nextNo(r.DB, "opname_sessions", "ba_no", "BAO-"+itoa(year)+"-", 4)
}

// Insert menyimpan sesi + seluruh baris daftar periksanya (satu
// transaksi; nomor sesi dicoba ulang bila bertabrakan).
func (r *OpnameRepo) Insert(s *models.OpnameSession, rows []models.OpnameItem) (int64, error) {
	err := buatBernomor(
		func() error {
			return r.DB.Transaction(func(tx *gorm.DB) error {
				if err := tx.Create(s).Error; err != nil {
					return err
				}
				for i := range rows {
					rows[i].SessionID = s.ID
					if err := tx.Create(&rows[i]).Error; err != nil {
						return err
					}
				}
				return nil
			})
		},
		func() error {
			no, err := r.NextOpnameNo(tahunNomor(s.OpnameNo))
			if err == nil {
				s.OpnameNo = no
			}
			return err
		})
	return s.ID, err
}

// UpdateSessionBilaStatus adalah klaim atomik finalisasi sesi: update
// hanya berlaku bila status baris masih statusHarapan ("Draf") —
// finalisasi ganda bersamaan hanya dimenangkan satu permintaan.
func (r *OpnameRepo) UpdateSessionBilaStatus(s *models.OpnameSession, statusHarapan string) (bool, error) {
	res := r.DB.Model(&models.OpnameSession{}).
		Where("id = ? AND status = ?", s.ID, statusHarapan).
		Updates(map[string]any{
			"status": s.Status, "ba_no": s.BANo,
			"finalized_by": s.FinalizedBy, "finalized_at": s.FinalizedAt,
		})
	return res.RowsAffected == 1, res.Error
}

// FindByID mengambil satu sesi (tanpa daftar periksa).
func (r *OpnameRepo) FindByID(id int64) (*models.OpnameSession, error) {
	var s models.OpnameSession
	err := r.DB.First(&s, id).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, nil
	}
	return &s, err
}

// List mengembalikan semua sesi (terbaru lebih dulu), dapat disaring status.
func (r *OpnameRepo) List(status string) ([]models.OpnameSession, error) {
	q := r.DB.Model(&models.OpnameSession{})
	if status != "" {
		q = q.Where("status = ?", status)
	}
	out := []models.OpnameSession{}
	err := q.Order("id DESC").Find(&out).Error
	return out, err
}

// Items mengambil daftar periksa satu sesi (berurutan per kode barang).
func (r *OpnameRepo) Items(sessionID int64) ([]models.OpnameItem, error) {
	out := []models.OpnameItem{}
	err := r.DB.Where("session_id = ?", sessionID).Order("item_code").Find(&out).Error
	return out, err
}

// FindItem mengambil satu baris periksa (sesi + barang).
func (r *OpnameRepo) FindItem(sessionID, itemID int64) (*models.OpnameItem, error) {
	var row models.OpnameItem
	err := r.DB.Where("session_id = ? AND item_id = ?", sessionID, itemID).First(&row).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, nil
	}
	return &row, err
}

// UpdateItem menyimpan hasil pemeriksaan satu baris.
func (r *OpnameRepo) UpdateItem(row *models.OpnameItem) error {
	return r.DB.Model(row).Updates(map[string]any{
		"check_status": row.CheckStatus, "condition_found": row.ConditionFound,
		"note": row.Note, "evidence_id": row.EvidenceID,
		"checked_by_name": row.CheckedBy, "checked_at": row.CheckedAt,
	}).Error
}

// UpdateSession menyimpan perubahan keadaan satu sesi (finalisasi).
func (r *OpnameRepo) UpdateSession(s *models.OpnameSession) error {
	return r.DB.Model(s).Updates(map[string]any{
		"status": s.Status, "ba_no": s.BANo,
		"finalized_by": s.FinalizedBy, "finalized_at": s.FinalizedAt,
	}).Error
}

// ActiveDraftForItem mencari sesi Draf yang daftar periksanya memuat
// barang ini (untuk aksi "tandai opname" pada hasil scan QR).
func (r *OpnameRepo) ActiveDraftForItem(itemID int64) (*models.OpnameSession, error) {
	var s models.OpnameSession
	err := r.DB.Table("opname_sessions").
		Joins("JOIN opname_items ON opname_items.session_id = opname_sessions.id").
		Where("opname_items.item_id = ? AND opname_sessions.status = ?", itemID, "Draf").
		Order("opname_sessions.id DESC").Take(&s).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, nil
	}
	return &s, err
}

// ---------- Notifikasi (outbox) ----------

// NotificationRepo mengakses tabel notifications & notification_settings.
type NotificationRepo struct{ DB *gorm.DB }

// Insert menyimpan satu baris outbox notifikasi.
func (r *NotificationRepo) Insert(n *models.Notification) (int64, error) {
	if err := r.DB.Create(n).Error; err != nil {
		return 0, err
	}
	return n.ID, nil
}

// ListFor mengembalikan notifikasi untuk satu pemanggil: ditujukan ke
// perannya, ke dirinya, atau semua (Super Admin — ditandai peran kosong
// dari pemanggil khusus di service). Terbaru lebih dulu.
func (r *NotificationRepo) ListFor(role string, userID int64, all bool, limit int) ([]models.Notification, error) {
	q := r.DB.Model(&models.Notification{})
	if !all {
		q = q.Where("recipient_role = ? OR recipient_user_id = ?", role, userID)
	}
	if limit <= 0 || limit > 200 {
		limit = 100
	}
	out := []models.Notification{}
	err := q.Order("id DESC").Limit(limit).Find(&out).Error
	return out, err
}

// MarkRead menandai satu notifikasi dibaca (status + waktu).
// Mengembalikan false bila barisnya tidak ada — dulu update pada id
// yang hilang berlalu diam-diam dan handler tetap menjawab sukses
// "Dibaca" untuk notifikasi yang tidak pernah ada (temuan probe API).
func (r *NotificationRepo) MarkRead(id int64, at string) (bool, error) {
	res := r.DB.Model(&models.Notification{}).Where("id = ?", id).
		Updates(map[string]any{"status": "Dibaca", "read_at": at})
	return res.RowsAffected == 1, res.Error
}

// ExistsToday memeriksa apakah notifikasi peristiwa+rujukan yang sama
// sudah dibuat HARI INI (pencegahan dobel untuk pemicu berkala —
// tanggal dibuat disimpan sebagai teks "YYYY-MM-DD …").
func (r *NotificationRepo) ExistsToday(eventType, refType, refID, todayPrefix string) (bool, error) {
	var n int64
	err := r.DB.Model(&models.Notification{}).
		Where("event_type = ? AND ref_type = ? AND ref_id = ? AND created_at LIKE ?",
			eventType, refType, refID, todayPrefix+"%").
		Count(&n).Error
	return n > 0, err
}

// ListSettings mengembalikan semua pengaturan pemicu.
func (r *NotificationRepo) ListSettings() ([]models.NotificationSetting, error) {
	out := []models.NotificationSetting{}
	err := r.DB.Order("id").Find(&out).Error
	return out, err
}

// FindSetting mengambil pengaturan satu pemicu.
func (r *NotificationRepo) FindSetting(eventType string) (*models.NotificationSetting, error) {
	var s models.NotificationSetting
	err := r.DB.Where("event_type = ?", eventType).First(&s).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, nil
	}
	return &s, err
}

// UpsertSetting menyimpan (baru/ubah) satu pengaturan pemicu.
func (r *NotificationRepo) UpsertSetting(s *models.NotificationSetting) error {
	existing, err := r.FindSetting(s.EventType)
	if err != nil {
		return err
	}
	if existing == nil {
		return r.DB.Create(s).Error
	}
	return r.DB.Model(existing).Updates(map[string]any{
		"label": s.Label, "channel": s.Channel, "enabled": s.Enabled,
	}).Error
}

// ---------- Data Master lokasi ----------

// MasterRepo mengakses tabel buildings, floors, rooms, warehouses,
// warehouse_zones — plus hitungan pemakaian untuk hapus berpengaman.
type MasterRepo struct{ DB *gorm.DB }

// ListBuildings mengembalikan semua gedung.
func (r *MasterRepo) ListBuildings() ([]models.Building, error) {
	out := []models.Building{}
	err := r.DB.Order("name").Find(&out).Error
	return out, err
}

// InsertBuilding menyimpan gedung baru.
func (r *MasterRepo) InsertBuilding(b *models.Building) (int64, error) {
	if err := r.DB.Create(b).Error; err != nil {
		return 0, err
	}
	return b.ID, nil
}

// UpdateBuilding menyimpan perubahan gedung.
func (r *MasterRepo) UpdateBuilding(b *models.Building) error {
	return r.DB.Model(b).Updates(map[string]any{"name": b.Name, "address": b.Address}).Error
}

// DeleteBuilding menghapus gedung (pengaman di service).
func (r *MasterRepo) DeleteBuilding(id int64) error {
	return r.DB.Delete(&models.Building{}, id).Error
}

// CountFloorsOfBuilding menghitung lantai di satu gedung (pengaman hapus).
func (r *MasterRepo) CountFloorsOfBuilding(buildingID int64) (int64, error) {
	var n int64
	err := r.DB.Model(&models.Floor{}).Where("building_id = ?", buildingID).Count(&n).Error
	return n, err
}

// ListFloors mengembalikan semua lantai + nama gedungnya lewat kolom bantu.
func (r *MasterRepo) ListFloors() ([]models.Floor, error) {
	out := []models.Floor{}
	err := r.DB.Order("building_id, name").Find(&out).Error
	return out, err
}

// InsertFloor menyimpan lantai baru.
func (r *MasterRepo) InsertFloor(f *models.Floor) (int64, error) {
	if err := r.DB.Create(f).Error; err != nil {
		return 0, err
	}
	return f.ID, nil
}

// UpdateFloor menyimpan perubahan lantai.
func (r *MasterRepo) UpdateFloor(f *models.Floor) error {
	return r.DB.Model(f).Updates(map[string]any{"building_id": f.BuildingID, "name": f.Name}).Error
}

// DeleteFloor menghapus lantai (pengaman di service).
func (r *MasterRepo) DeleteFloor(id int64) error {
	return r.DB.Delete(&models.Floor{}, id).Error
}

// CountRoomsOfFloor menghitung ruangan di satu lantai (pengaman hapus).
func (r *MasterRepo) CountRoomsOfFloor(floorID int64) (int64, error) {
	var n int64
	err := r.DB.Model(&models.Room{}).Where("floor_id = ?", floorID).Count(&n).Error
	return n, err
}

// ListRooms mengembalikan semua ruangan.
func (r *MasterRepo) ListRooms() ([]models.Room, error) {
	out := []models.Room{}
	err := r.DB.Order("name").Find(&out).Error
	return out, err
}

// InsertRoom menyimpan ruangan baru.
func (r *MasterRepo) InsertRoom(rm *models.Room) (int64, error) {
	if err := r.DB.Create(rm).Error; err != nil {
		return 0, err
	}
	return rm.ID, nil
}

// UpdateRoom menyimpan perubahan ruangan.
func (r *MasterRepo) UpdateRoom(rm *models.Room) error {
	return r.DB.Model(rm).Updates(map[string]any{
		"floor_id": rm.FloorID, "code": rm.Code, "name": rm.Name,
		"unit_id": rm.UnitID, "custodian": rm.Custodian,
	}).Error
}

// DeleteRoom menghapus ruangan (pengaman di service).
func (r *MasterRepo) DeleteRoom(id int64) error {
	return r.DB.Delete(&models.Room{}, id).Error
}

// FindBuildingByID mengambil satu gedung.
func (r *MasterRepo) FindBuildingByID(id int64) (*models.Building, error) {
	var b models.Building
	err := r.DB.First(&b, id).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, nil
	}
	return &b, err
}

// FindFloorByID mengambil satu lantai.
func (r *MasterRepo) FindFloorByID(id int64) (*models.Floor, error) {
	var f models.Floor
	err := r.DB.First(&f, id).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, nil
	}
	return &f, err
}

// FindZoneByID mengambil satu zona/rak.
func (r *MasterRepo) FindZoneByID(id int64) (*models.WarehouseZone, error) {
	var z models.WarehouseZone
	err := r.DB.First(&z, id).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, nil
	}
	return &z, err
}

// FindWarehouseByCode mencari gudang dari kodenya LANGSUNG di tabel
// warehouses — bukan lewat daftar lokasi gabungan, karena gudang
// ber-unit kosong tidak muncul di daftar itu (JOIN units) sehingga
// pemeriksaan duplikat kode gudang dulu terlewat dan menabrak indeks
// unik sebagai 500 (temuan probe API).
func (r *MasterRepo) FindWarehouseByCode(code string) (*models.Warehouse, error) {
	var w models.Warehouse
	err := r.DB.Where("code = ?", code).First(&w).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, nil
	}
	return &w, err
}

// FindRoomByID mengambil satu ruangan.
func (r *MasterRepo) FindRoomByID(id int64) (*models.Room, error) {
	var rm models.Room
	err := r.DB.First(&rm, id).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, nil
	}
	return &rm, err
}

// ListWarehouses mengembalikan semua gudang.
func (r *MasterRepo) ListWarehouses() ([]models.Warehouse, error) {
	out := []models.Warehouse{}
	err := r.DB.Order("name").Find(&out).Error
	return out, err
}

// InsertWarehouse menyimpan gudang baru.
func (r *MasterRepo) InsertWarehouse(w *models.Warehouse) (int64, error) {
	if err := r.DB.Create(w).Error; err != nil {
		return 0, err
	}
	return w.ID, nil
}

// UpdateWarehouse menyimpan perubahan gudang.
func (r *MasterRepo) UpdateWarehouse(w *models.Warehouse) error {
	return r.DB.Model(w).Updates(map[string]any{
		"code": w.Code, "name": w.Name, "address": w.Address,
		"unit_id": w.UnitID, "custodian": w.Custodian,
	}).Error
}

// DeleteWarehouse menghapus gudang (pengaman di service).
func (r *MasterRepo) DeleteWarehouse(id int64) error {
	return r.DB.Delete(&models.Warehouse{}, id).Error
}

// FindWarehouseByID mengambil satu gudang.
func (r *MasterRepo) FindWarehouseByID(id int64) (*models.Warehouse, error) {
	var w models.Warehouse
	err := r.DB.First(&w, id).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, nil
	}
	return &w, err
}

// ListZones mengembalikan zona/rak satu gudang.
func (r *MasterRepo) ListZones(warehouseID int64) ([]models.WarehouseZone, error) {
	out := []models.WarehouseZone{}
	err := r.DB.Where("warehouse_id = ?", warehouseID).Order("name").Find(&out).Error
	return out, err
}

// InsertZone menyimpan zona/rak baru.
func (r *MasterRepo) InsertZone(z *models.WarehouseZone) (int64, error) {
	if err := r.DB.Create(z).Error; err != nil {
		return 0, err
	}
	return z.ID, nil
}

// UpdateZone menyimpan perubahan zona/rak.
func (r *MasterRepo) UpdateZone(z *models.WarehouseZone) error {
	return r.DB.Model(z).Updates(map[string]any{"name": z.Name, "capacity": z.Capacity}).Error
}

// DeleteZone menghapus zona/rak (zona tidak menampung barang secara
// langsung di skema — barang menunjuk kode gudang — jadi tanpa pengaman).
func (r *MasterRepo) DeleteZone(id int64) error {
	return r.DB.Delete(&models.WarehouseZone{}, id).Error
}

// CountItemsAtLocation menghitung barang pada satu kode lokasi
// (pengaman hapus ruangan/gudang: masih berisi barang → ditolak).
func (r *MasterRepo) CountItemsAtLocation(code string) (int64, error) {
	var n int64
	err := r.DB.Model(&models.Item{}).Where("location_code = ?", code).Count(&n).Error
	return n, err
}

// CountStocksAtWarehouse menghitung jenis stok pada satu gudang
// (pengaman hapus gudang).
func (r *MasterRepo) CountStocksAtWarehouse(code string) (int64, error) {
	var n int64
	err := r.DB.Model(&models.ConsumableStock{}).Where("warehouse_code = ?", code).Count(&n).Error
	return n, err
}

// ---------- Administrasi pengguna & master generik (tambahan repo lama) ----------

// ListUsers mengembalikan semua pengguna (untuk manajemen pengguna
// Super Admin) — kata sandi hash tidak pernah disertakan oleh service.
func (r *UserRepo) ListUsers() ([]models.User, error) {
	out := []models.User{}
	rows, err := r.userQuery().Order("users.name").Rows()
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var u models.User
		if err := r.DB.ScanRows(rows, &u); err != nil {
			return nil, err
		}
		u.PasswordHash = ""
		out = append(out, u)
	}
	return out, rows.Err()
}

// InsertUser menyimpan pengguna baru (hash dibuat service).
func (r *UserRepo) InsertUser(u *models.User) (int64, error) {
	err := r.DB.Table("users").Create(map[string]any{
		"name": u.Name, "email": u.Email, "password_hash": u.PasswordHash,
		"role": u.Role, "extra_role": u.ExtraRole, "unit_id": u.UnitID, "active": u.Active,
	}).Error
	if err != nil {
		return 0, err
	}
	// Ambil ID dari email unik yang baru disimpan.
	saved, err := r.FindByEmail(u.Email)
	if err != nil || saved == nil {
		return 0, err
	}
	return saved.ID, nil
}

// UpdateUser menyimpan perubahan profil/peran/status pengguna.
func (r *UserRepo) UpdateUser(u *models.User) error {
	upd := map[string]any{
		"name": u.Name, "role": u.Role, "extra_role": u.ExtraRole,
		"unit_id": u.UnitID, "active": u.Active,
	}
	if u.PasswordHash != "" { // ganti kata sandi hanya bila diisi
		upd["password_hash"] = u.PasswordHash
	}
	return r.DB.Table("users").Where("id = ?", u.ID).Updates(upd).Error
}

// CountUsersWithUnit menghitung pengguna pada satu unit (pengaman hapus unit).
func (r *UserRepo) CountUsersWithUnit(unitID int64) (int64, error) {
	var n int64
	err := r.DB.Model(&models.User{}).Where("unit_id = ?", unitID).Count(&n).Error
	return n, err
}

// InsertUnit menyimpan unit kerja baru.
func (r *UserRepo) InsertUnit(u *models.Unit) (int64, error) {
	if err := r.DB.Table("units").Create(map[string]any{
		"name": u.Name, "parent_id": u.ParentID, "org_id": 1,
	}).Error; err != nil {
		return 0, err
	}
	var id int64
	err := r.DB.Table("units").Where("name = ?", u.Name).Order("id DESC").Pluck("id", &id).Error
	return id, err
}

// UpdateUnit menyimpan perubahan unit kerja.
func (r *UserRepo) UpdateUnit(u *models.Unit) error {
	return r.DB.Table("units").Where("id = ?", u.ID).
		Updates(map[string]any{"name": u.Name, "parent_id": u.ParentID}).Error
}

// DeleteUnit menghapus unit kerja (pengaman di service).
func (r *UserRepo) DeleteUnit(id int64) error {
	return r.DB.Delete(&models.Unit{}, id).Error
}

// FindUnitByID mengambil satu unit kerja.
func (r *UserRepo) FindUnitByID(id int64) (*models.Unit, error) {
	var u models.Unit
	err := r.DB.First(&u, id).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, nil
	}
	return &u, err
}

// ---------- Tambahan ItemRepo / Category / Vendor / Stock untuk Data Master ----------

// FindByCode mencari barang dari kode aset persisnya (hasil scan QR).
func (r *ItemRepo) FindByCode(code string) (*models.Item, error) {
	var it models.Item
	err := r.DB.Preload("CategoryRel").Where("code = ?", code).First(&it).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	fillCategory(&it)
	return &it, nil
}

// SetItemCondition mengubah kondisi fisik satu barang (temuan opname
// "Selisih Kondisi" — selalu lewat service yang mencatatnya ke log).
func (r *ItemRepo) SetItemCondition(id int64, condition string) error {
	return r.DB.Model(&models.Item{}).Where("id = ?", id).
		Updates(map[string]any{
			"condition_state": condition,
			"updated_at":      gorm.Expr("CURRENT_TIMESTAMP"),
		}).Error
}

// InsertCategory menyimpan kategori baru.
func (r *ItemRepo) InsertCategory(c *models.Category) (int64, error) {
	if err := r.DB.Create(c).Error; err != nil {
		return 0, err
	}
	return c.ID, nil
}

// UpdateCategory menyimpan perubahan kategori.
func (r *ItemRepo) UpdateCategory(c *models.Category) error {
	return r.DB.Model(c).Updates(map[string]any{
		"name": c.Name, "code_prefix": c.CodePrefix, "economic_life": c.EconomicLife,
	}).Error
}

// DeleteCategory menghapus kategori (pengaman di service).
func (r *ItemRepo) DeleteCategory(id int64) error {
	return r.DB.Delete(&models.Category{}, id).Error
}

// CountItemsInCategory menghitung barang dalam satu kategori (pengaman hapus).
func (r *ItemRepo) CountItemsInCategory(categoryID int64) (int64, error) {
	var n int64
	err := r.DB.Model(&models.Item{}).Where("category_id = ?", categoryID).Count(&n).Error
	return n, err
}

// InsertStock menyimpan jenis stok habis pakai baru.
func (r *ItemRepo) InsertStock(s *models.ConsumableStock) (int64, error) {
	if err := r.DB.Create(s).Error; err != nil {
		return 0, err
	}
	return s.ID, nil
}

// UpdateStock menyimpan perubahan jenis stok (nama/satuan/minimum/gudang).
// Jumlah stok TIDAK diubah dari sini — jumlah hanya bergerak lewat
// penerimaan & pemakaian agar tetap berjejak.
func (r *ItemRepo) UpdateStock(s *models.ConsumableStock) error {
	return r.DB.Model(s).Updates(map[string]any{
		"name": s.Name, "unit_measure": s.Unit, "min_qty": s.MinQty,
		"warehouse_code": s.WarehouseCode,
	}).Error
}

// DeleteStock menghapus jenis stok (pengaman di service: qty harus 0).
func (r *ItemRepo) DeleteStock(id int64) error {
	return r.DB.Delete(&models.ConsumableStock{}, id).Error
}

// FindStockByID mengambil satu jenis stok.
func (r *ItemRepo) FindStockByID(id int64) (*models.ConsumableStock, error) {
	var s models.ConsumableStock
	err := r.DB.First(&s, id).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, nil
	}
	return &s, err
}

// InsertVendor menyimpan vendor baru.
func (r *VendorRepo) InsertVendor(v *models.Vendor) (int64, error) {
	if err := r.DB.Create(v).Error; err != nil {
		return 0, err
	}
	return v.ID, nil
}

// UpdateVendor menyimpan perubahan vendor.
func (r *VendorRepo) UpdateVendor(v *models.Vendor) error {
	return r.DB.Model(v).Updates(map[string]any{
		"name": v.Name, "service": v.Service, "contact": v.Contact,
	}).Error
}

// DeleteVendor menghapus vendor (pengaman di service).
func (r *VendorRepo) DeleteVendor(id int64) error {
	return r.DB.Delete(&models.Vendor{}, id).Error
}

// CountTicketsWithVendor menghitung tiket perawatan yang memakai vendor
// (pengaman hapus vendor).
func (r *VendorRepo) CountTicketsWithVendor(vendorID int64) (int64, error) {
	var n int64
	err := r.DB.Model(&models.MaintenanceTicket{}).Where("vendor_id = ?", vendorID).Count(&n).Error
	return n, err
}
