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
func (r *OpnameRepo) NextOpnameNo(companyID int64, year int) (string, error) {
	return nextNo(r.DB, companyID, "opname_sessions", "opname_no", "OPN-"+itoa(year)+"-", 3)
}

// NextBANo: nomor Berita Acara Opname BAO-<tahun>-<urut 4 digit>.
func (r *OpnameRepo) NextBANo(companyID int64, year int) (string, error) {
	return nextNo(r.DB, companyID, "opname_sessions", "ba_no", "BAO-"+itoa(year)+"-", 4)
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
			no, err := r.NextOpnameNo(s.CompanyID, tahunNomor(s.OpnameNo))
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
		Where("id = ? AND company_id = ? AND status = ?", s.ID, s.CompanyID, statusHarapan).
		Updates(map[string]any{
			"status": s.Status, "ba_no": s.BANo,
			"finalized_by": s.FinalizedBy, "finalized_at": s.FinalizedAt,
		})
	return res.RowsAffected == 1, res.Error
}

// FindByID mengambil satu sesi milik tenant (tanpa daftar periksa).
func (r *OpnameRepo) FindByID(companyID, id int64) (*models.OpnameSession, error) {
	var s models.OpnameSession
	err := r.DB.Where("company_id = ?", companyID).First(&s, id).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, nil
	}
	return &s, err
}

// List mengembalikan sesi milik tenant (terbaru lebih dulu),
// dapat disaring status.
func (r *OpnameRepo) queryList(companyID int64, status string) *gorm.DB {
	q := r.DB.Model(&models.OpnameSession{}).Where("company_id = ?", companyID)
	if status != "" {
		q = q.Where("status = ?", status)
	}
	return q
}

func (r *OpnameRepo) List(companyID int64, status string) ([]models.OpnameSession, error) {
	out := []models.OpnameSession{}
	err := r.queryList(companyID, status).Order("id DESC").Find(&out).Error
	return out, err
}

// ListHalaman: varian terpaginasi List (S36) — COUNT memakai
// filter status yang sama + LIMIT/OFFSET, urutan sama (id DESC).
func (r *OpnameRepo) ListHalaman(companyID int64, status string, limit, offset int) ([]models.OpnameSession, int64, error) {
	var total int64
	if err := r.queryList(companyID, status).Count(&total).Error; err != nil {
		return nil, 0, err
	}
	out := []models.OpnameSession{}
	err := r.queryList(companyID, status).Order("id DESC").Limit(limit).Offset(offset).Find(&out).Error
	return out, total, err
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
	return r.DB.Model(&models.OpnameItem{}).Where("id = ?", row.ID).Updates(map[string]any{
		"check_status": row.CheckStatus, "condition_found": row.ConditionFound,
		"note": row.Note, "evidence_id": row.EvidenceID,
		"checked_by_name": row.CheckedBy, "checked_at": row.CheckedAt,
	}).Error
}

// UpdateSession menyimpan perubahan keadaan satu sesi (finalisasi).
func (r *OpnameRepo) UpdateSession(s *models.OpnameSession) error {
	return r.DB.Model(&models.OpnameSession{}).Where("id = ? AND company_id = ?", s.ID, s.CompanyID).Updates(map[string]any{
		"status": s.Status, "ba_no": s.BANo,
		"finalized_by": s.FinalizedBy, "finalized_at": s.FinalizedAt,
	}).Error
}

// ActiveDraftForItem mencari sesi Draf yang daftar periksanya memuat
// barang ini (untuk aksi "tandai opname" pada hasil scan QR).
func (r *OpnameRepo) ActiveDraftForItem(companyID, itemID int64) (*models.OpnameSession, error) {
	var s models.OpnameSession
	err := r.DB.Table("opname_sessions").
		Joins("JOIN opname_items ON opname_items.session_id = opname_sessions.id").
		Where("opname_sessions.company_id = ? AND opname_items.item_id = ? AND opname_sessions.status = ?", companyID, itemID, "Draf").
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

// ListFor mengembalikan notifikasi milik tenant untuk satu
// pemanggil: ditujukan ke perannya, ke dirinya, atau semua
// (ditandai "all" dari service). Terbaru lebih dulu.
func (r *NotificationRepo) ListFor(companyID int64, role string, userID int64, all bool, limit int) ([]models.Notification, error) {
	q := r.DB.Model(&models.Notification{}).Where("company_id = ?", companyID)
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
func (r *NotificationRepo) MarkRead(companyID, id int64, at string) (bool, error) {
	res := r.DB.Model(&models.Notification{}).Where("id = ? AND company_id = ?", id, companyID).
		Updates(map[string]any{"status": "Dibaca", "read_at": at})
	return res.RowsAffected == 1, res.Error
}

// ExistsToday memeriksa apakah notifikasi peristiwa+rujukan yang sama
// sudah dibuat HARI INI (pencegahan dobel untuk pemicu berkala —
// tanggal dibuat disimpan sebagai teks "YYYY-MM-DD …").
func (r *NotificationRepo) ExistsToday(companyID int64, eventType, refType, refID, todayPrefix string) (bool, error) {
	var n int64
	err := r.DB.Model(&models.Notification{}).
		Where("company_id = ? AND event_type = ? AND ref_type = ? AND ref_id = ? AND created_at LIKE ?",
			companyID, eventType, refType, refID, todayPrefix+"%").
		Count(&n).Error
	return n > 0, err
}

// ListSettings mengembalikan pengaturan pemicu milik tenant.
func (r *NotificationRepo) ListSettings(companyID int64) ([]models.NotificationSetting, error) {
	out := []models.NotificationSetting{}
	err := r.DB.Where("company_id = ?", companyID).Order("id").Find(&out).Error
	return out, err
}

// FindSetting mengambil pengaturan satu pemicu milik tenant.
func (r *NotificationRepo) FindSetting(companyID int64, eventType string) (*models.NotificationSetting, error) {
	var s models.NotificationSetting
	err := r.DB.Where("company_id = ? AND event_type = ?", companyID, eventType).First(&s).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, nil
	}
	return &s, err
}

// UpsertSetting menyimpan (baru/ubah) satu pengaturan pemicu.
func (r *NotificationRepo) UpsertSetting(s *models.NotificationSetting) error {
	existing, err := r.FindSetting(s.CompanyID, s.EventType)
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

// ListBuildings mengembalikan gedung milik tenant.
func (r *MasterRepo) ListBuildings(companyID int64) ([]models.Building, error) {
	out := []models.Building{}
	err := r.DB.Where("company_id = ?", companyID).Order("name").Find(&out).Error
	return out, err
}

// InsertBuilding menyimpan gedung baru.
func (r *MasterRepo) InsertBuilding(b *models.Building) (int64, error) {
	if err := r.DB.Create(b).Error; err != nil {
		return 0, err
	}
	return b.ID, nil
}

// UpdateBuilding menyimpan perubahan gedung milik tenant.
func (r *MasterRepo) UpdateBuilding(b *models.Building) error {
	return r.DB.Model(&models.Building{}).Where("id = ? AND company_id = ?", b.ID, b.CompanyID).
		Updates(map[string]any{"name": b.Name, "address": b.Address}).Error
}

// DeleteBuilding menghapus gedung milik tenant (pengaman di service).
func (r *MasterRepo) DeleteBuilding(companyID, id int64) error {
	return r.DB.Where("company_id = ?", companyID).Delete(&models.Building{}, id).Error
}

// CountFloorsOfBuilding menghitung lantai milik tenant di satu
// gedung (pengaman hapus).
func (r *MasterRepo) CountFloorsOfBuilding(companyID, buildingID int64) (int64, error) {
	var n int64
	err := r.DB.Model(&models.Floor{}).Where("company_id = ? AND building_id = ?", companyID, buildingID).Count(&n).Error
	return n, err
}

// ListFloors mengembalikan lantai milik tenant + nama gedungnya
// lewat kolom bantu.
func (r *MasterRepo) ListFloors(companyID int64) ([]models.Floor, error) {
	out := []models.Floor{}
	err := r.DB.Where("company_id = ?", companyID).Order("building_id, name").Find(&out).Error
	return out, err
}

// InsertFloor menyimpan lantai baru.
func (r *MasterRepo) InsertFloor(f *models.Floor) (int64, error) {
	if err := r.DB.Create(f).Error; err != nil {
		return 0, err
	}
	return f.ID, nil
}

// UpdateFloor menyimpan perubahan lantai milik tenant.
func (r *MasterRepo) UpdateFloor(f *models.Floor) error {
	return r.DB.Model(&models.Floor{}).Where("id = ? AND company_id = ?", f.ID, f.CompanyID).
		Updates(map[string]any{"building_id": f.BuildingID, "name": f.Name}).Error
}

// DeleteFloor menghapus lantai milik tenant (pengaman di service).
func (r *MasterRepo) DeleteFloor(companyID, id int64) error {
	return r.DB.Where("company_id = ?", companyID).Delete(&models.Floor{}, id).Error
}

// CountRoomsOfFloor menghitung ruangan milik tenant di satu
// lantai (pengaman hapus).
func (r *MasterRepo) CountRoomsOfFloor(companyID, floorID int64) (int64, error) {
	var n int64
	err := r.DB.Model(&models.Room{}).Where("company_id = ? AND floor_id = ?", companyID, floorID).Count(&n).Error
	return n, err
}

// ListRooms mengembalikan ruangan milik tenant.
func (r *MasterRepo) ListRooms(companyID int64) ([]models.Room, error) {
	out := []models.Room{}
	err := r.DB.Where("company_id = ?", companyID).Order("name").Find(&out).Error
	return out, err
}

// InsertRoom menyimpan ruangan baru.
func (r *MasterRepo) InsertRoom(rm *models.Room) (int64, error) {
	if err := r.DB.Create(rm).Error; err != nil {
		return 0, err
	}
	return rm.ID, nil
}

// UpdateRoom menyimpan perubahan ruangan milik tenant.
func (r *MasterRepo) UpdateRoom(rm *models.Room) error {
	return r.DB.Model(&models.Room{}).Where("id = ? AND company_id = ?", rm.ID, rm.CompanyID).Updates(map[string]any{
		"floor_id": rm.FloorID, "code": rm.Code, "name": rm.Name,
		"unit_id": rm.UnitID, "custodian": rm.Custodian,
	}).Error
}

// DeleteRoom menghapus ruangan milik tenant (pengaman di service).
func (r *MasterRepo) DeleteRoom(companyID, id int64) error {
	return r.DB.Where("company_id = ?", companyID).Delete(&models.Room{}, id).Error
}

// FindBuildingByID mengambil satu gedung milik tenant.
func (r *MasterRepo) FindBuildingByID(companyID, id int64) (*models.Building, error) {
	var b models.Building
	err := r.DB.Where("company_id = ?", companyID).First(&b, id).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, nil
	}
	return &b, err
}

// FindFloorByID mengambil satu lantai milik tenant.
func (r *MasterRepo) FindFloorByID(companyID, id int64) (*models.Floor, error) {
	var f models.Floor
	err := r.DB.Where("company_id = ?", companyID).First(&f, id).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, nil
	}
	return &f, err
}

// FindZoneByID mengambil satu zona/rak milik tenant.
func (r *MasterRepo) FindZoneByID(companyID, id int64) (*models.WarehouseZone, error) {
	var z models.WarehouseZone
	err := r.DB.Where("company_id = ?", companyID).First(&z, id).Error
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
func (r *MasterRepo) FindWarehouseByCode(companyID int64, code string) (*models.Warehouse, error) {
	var w models.Warehouse
	err := r.DB.Where("company_id = ? AND code = ?", companyID, code).First(&w).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, nil
	}
	return &w, err
}

// FindRoomByID mengambil satu ruangan milik tenant.
func (r *MasterRepo) FindRoomByID(companyID, id int64) (*models.Room, error) {
	var rm models.Room
	err := r.DB.Where("company_id = ?", companyID).First(&rm, id).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, nil
	}
	return &rm, err
}

// ListWarehouses mengembalikan gudang milik tenant.
func (r *MasterRepo) ListWarehouses(companyID int64) ([]models.Warehouse, error) {
	out := []models.Warehouse{}
	err := r.DB.Where("company_id = ?", companyID).Order("name").Find(&out).Error
	return out, err
}

// InsertWarehouse menyimpan gudang baru.
func (r *MasterRepo) InsertWarehouse(w *models.Warehouse) (int64, error) {
	if err := r.DB.Create(w).Error; err != nil {
		return 0, err
	}
	return w.ID, nil
}

// UpdateWarehouse menyimpan perubahan gudang milik tenant.
func (r *MasterRepo) UpdateWarehouse(w *models.Warehouse) error {
	return r.DB.Model(&models.Warehouse{}).Where("id = ? AND company_id = ?", w.ID, w.CompanyID).Updates(map[string]any{
		"code": w.Code, "name": w.Name, "address": w.Address,
		"unit_id": w.UnitID, "custodian": w.Custodian,
	}).Error
}

// DeleteWarehouse menghapus gudang milik tenant (pengaman di service).
func (r *MasterRepo) DeleteWarehouse(companyID, id int64) error {
	return r.DB.Where("company_id = ?", companyID).Delete(&models.Warehouse{}, id).Error
}

// FindWarehouseByID mengambil satu gudang milik tenant.
func (r *MasterRepo) FindWarehouseByID(companyID, id int64) (*models.Warehouse, error) {
	var w models.Warehouse
	err := r.DB.Where("company_id = ?", companyID).First(&w, id).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, nil
	}
	return &w, err
}

// ListZones mengembalikan zona/rak milik tenant di satu gudang.
func (r *MasterRepo) ListZones(companyID, warehouseID int64) ([]models.WarehouseZone, error) {
	out := []models.WarehouseZone{}
	err := r.DB.Where("company_id = ? AND warehouse_id = ?", companyID, warehouseID).Order("name").Find(&out).Error
	return out, err
}

// InsertZone menyimpan zona/rak baru.
func (r *MasterRepo) InsertZone(z *models.WarehouseZone) (int64, error) {
	if err := r.DB.Create(z).Error; err != nil {
		return 0, err
	}
	return z.ID, nil
}

// UpdateZone menyimpan perubahan zona/rak milik tenant.
func (r *MasterRepo) UpdateZone(z *models.WarehouseZone) error {
	return r.DB.Model(&models.WarehouseZone{}).Where("id = ? AND company_id = ?", z.ID, z.CompanyID).
		Updates(map[string]any{"name": z.Name, "capacity": z.Capacity}).Error
}

// DeleteZone menghapus zona/rak milik tenant (zona tidak menampung
// barang secara langsung di skema — barang menunjuk kode gudang —
// jadi tanpa pengaman).
func (r *MasterRepo) DeleteZone(companyID, id int64) error {
	return r.DB.Where("company_id = ?", companyID).Delete(&models.WarehouseZone{}, id).Error
}

// CountItemsAtLocation menghitung barang pada satu kode lokasi
// (pengaman hapus ruangan/gudang: masih berisi barang → ditolak).
func (r *MasterRepo) CountItemsAtLocation(companyID int64, code string) (int64, error) {
	var n int64
	err := r.DB.Model(&models.Item{}).Where("company_id = ? AND location_code = ?", companyID, code).Count(&n).Error
	return n, err
}

// CountStocksAtWarehouse menghitung jenis stok pada satu gudang
// (pengaman hapus gudang).
func (r *MasterRepo) CountStocksAtWarehouse(companyID int64, code string) (int64, error) {
	var n int64
	err := r.DB.Model(&models.ConsumableStock{}).Where("company_id = ? AND warehouse_code = ?", companyID, code).Count(&n).Error
	return n, err
}

// ---------- Administrasi pengguna & master generik (tambahan repo lama) ----------

// ListUsers mengembalikan pengguna milik satu tenant (untuk
// manajemen pengguna oleh Owner) — kata sandi hash tidak pernah
// disertakan oleh service.
func (r *UserRepo) ListUsers(companyID int64) ([]models.User, error) {
	return r.listUsers(companyID, 0, 0)
}

// ListUsersHalaman adalah varian terpaginasi dari ListUsers
// (S36): total dihitung dari tabel users ter-scope perusahaan
// (join unit pada userQuery bersifat LEFT 1:1 sehingga hitungan
// tidak berlipat), lalu hanya irisan halaman yang dibaca.
func (r *UserRepo) ListUsersHalaman(companyID int64, limit, offset int) ([]models.User, int64, error) {
	var total int64
	if err := r.DB.Table("users").Where("company_id = ?", companyID).Count(&total).Error; err != nil {
		return nil, 0, err
	}
	out, err := r.listUsers(companyID, limit, offset)
	return out, total, err
}

// listUsers adalah inti bersama ListUsers/ListUsersHalaman;
// limit <= 0 berarti tanpa batas (perilaku lama).
func (r *UserRepo) listUsers(companyID int64, limit, offset int) ([]models.User, error) {
	out := []models.User{}
	q := r.userQuery().Where("users.company_id = ?", companyID).Order("users.name")
	if limit > 0 {
		q = q.Limit(limit).Offset(offset)
	}
	rows, err := q.Rows()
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
		"company_id": u.CompanyID, "is_master": u.IsMaster,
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
	q := r.DB.Table("users").Where("id = ?", u.ID)
	if u.CompanyID != nil { // pengguna tenant hanya diubah dalam tenantnya
		q = q.Where("company_id = ?", *u.CompanyID)
	}
	return q.Updates(upd).Error
}

// CountUsersWithUnit menghitung pengguna satu tenant pada satu unit
// (pengaman hapus unit).
func (r *UserRepo) CountUsersWithUnit(companyID, unitID int64) (int64, error) {
	var n int64
	err := r.DB.Model(&models.User{}).
		Where("company_id = ? AND unit_id = ?", companyID, unitID).Count(&n).Error
	return n, err
}

// InsertUnit menyimpan unit kerja baru milik tenant (org_id = baris
// organizations milik tenant itu, diisi service).
func (r *UserRepo) InsertUnit(u *models.Unit, orgID int64) (int64, error) {
	if err := r.DB.Table("units").Create(map[string]any{
		"name": u.Name, "parent_id": u.ParentID, "org_id": orgID,
		"company_id": u.CompanyID,
	}).Error; err != nil {
		return 0, err
	}
	var id int64
	err := r.DB.Table("units").
		Where("company_id = ? AND name = ?", u.CompanyID, u.Name).
		Order("id DESC").Pluck("id", &id).Error
	return id, err
}

// UpdateUnit menyimpan perubahan unit kerja milik tenant.
func (r *UserRepo) UpdateUnit(u *models.Unit) error {
	return r.DB.Table("units").
		Where("id = ? AND company_id = ?", u.ID, u.CompanyID).
		Updates(map[string]any{"name": u.Name, "parent_id": u.ParentID}).Error
}

// DeleteUnit menghapus unit kerja milik tenant (pengaman di service).
func (r *UserRepo) DeleteUnit(companyID, id int64) error {
	return r.DB.Table("units").
		Where("id = ? AND company_id = ?", id, companyID).
		Delete(&models.Unit{}).Error
}

// FindUnitByID mengambil satu unit kerja milik tenant.
func (r *UserRepo) FindUnitByID(companyID, id int64) (*models.Unit, error) {
	var u models.Unit
	err := r.DB.Where("company_id = ?", companyID).First(&u, id).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, nil
	}
	return &u, err
}

// ---------- Tambahan ItemRepo / Category / Vendor / Stock untuk Data Master ----------

// FindByCode mencari barang milik tenant dari kode aset persisnya
// (hasil scan QR).
func (r *ItemRepo) FindByCode(companyID int64, code string) (*models.Item, error) {
	var it models.Item
	err := r.DB.Preload("CategoryRel").Where("company_id = ? AND code = ?", companyID, code).First(&it).Error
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
func (r *ItemRepo) SetItemCondition(companyID, id int64, condition string) error {
	return r.DB.Model(&models.Item{}).Where("id = ? AND company_id = ?", id, companyID).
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

// UpdateCategory menyimpan perubahan kategori milik tenant.
func (r *ItemRepo) UpdateCategory(c *models.Category) error {
	return r.DB.Model(&models.Category{}).Where("id = ? AND company_id = ?", c.ID, c.CompanyID).Updates(map[string]any{
		"name": c.Name, "code_prefix": c.CodePrefix, "economic_life": c.EconomicLife,
	}).Error
}

// DeleteCategory menghapus kategori milik tenant (pengaman di service).
func (r *ItemRepo) DeleteCategory(companyID, id int64) error {
	return r.DB.Where("company_id = ?", companyID).Delete(&models.Category{}, id).Error
}

// CountItemsInCategory menghitung barang milik tenant dalam satu
// kategori (pengaman hapus).
func (r *ItemRepo) CountItemsInCategory(companyID, categoryID int64) (int64, error) {
	var n int64
	err := r.DB.Model(&models.Item{}).Where("company_id = ? AND category_id = ?", companyID, categoryID).Count(&n).Error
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
	return r.DB.Model(&models.ConsumableStock{}).Where("id = ? AND company_id = ?", s.ID, s.CompanyID).Updates(map[string]any{
		"name": s.Name, "unit_measure": s.Unit, "min_qty": s.MinQty,
		"warehouse_code": s.WarehouseCode,
	}).Error
}

// DeleteStock menghapus jenis stok milik tenant (pengaman di
// service: qty harus 0).
func (r *ItemRepo) DeleteStock(companyID, id int64) error {
	return r.DB.Where("company_id = ?", companyID).Delete(&models.ConsumableStock{}, id).Error
}

// FindStockByID mengambil satu jenis stok milik tenant.
func (r *ItemRepo) FindStockByID(companyID, id int64) (*models.ConsumableStock, error) {
	var s models.ConsumableStock
	err := r.DB.Where("company_id = ?", companyID).First(&s, id).Error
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

// UpdateVendor menyimpan perubahan vendor milik tenant.
func (r *VendorRepo) UpdateVendor(v *models.Vendor) error {
	return r.DB.Model(&models.Vendor{}).Where("id = ? AND company_id = ?", v.ID, v.CompanyID).Updates(map[string]any{
		"name": v.Name, "service": v.Service, "contact": v.Contact,
	}).Error
}

// DeleteVendor menghapus vendor milik tenant (pengaman di service).
func (r *VendorRepo) DeleteVendor(companyID, id int64) error {
	return r.DB.Where("company_id = ?", companyID).Delete(&models.Vendor{}, id).Error
}

// CountTicketsWithVendor menghitung tiket perawatan yang memakai vendor
// (pengaman hapus vendor).
func (r *VendorRepo) CountTicketsWithVendor(companyID, vendorID int64) (int64, error) {
	var n int64
	err := r.DB.Model(&models.MaintenanceTicket{}).Where("company_id = ? AND vendor_id = ?", companyID, vendorID).Count(&n).Error
	return n, err
}
