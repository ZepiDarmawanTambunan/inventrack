package service

// MasterService M4: CRUD Data Master (kategori, unit kerja, vendor,
// jenis stok, gedung/lantai/ruangan, gudang + zona) dan MANAJEMEN
// PENGGUNA oleh Super Admin.
//
// Aturan bersama: HAPUS BERPENGAMAN — data master yang masih dipakai
// data lain tidak dapat dihapus; penolakan menyebut alasannya dan
// mengarahkan ke pemindahan data terlebih dulu (pola yang sama dengan
// hapus gudang berpengaman pada prototipe). Semua perubahan tercatat
// di log aktivitas.

import (
	"fmt"
	"net/mail"
	"strings"

	"golang.org/x/crypto/bcrypt"

	"inventrack/backend/internal/models"
	"inventrack/backend/internal/repository"
	"inventrack/backend/internal/util"
)

// MasterService menampung repo data master & pengguna.
type MasterService struct {
	Master  *repository.MasterRepo
	Items   *repository.ItemRepo
	Users   *repository.UserRepo
	Vendors *repository.VendorRepo
	Logs    *repository.LogRepo
	// Roles (RBAC dinamis, opsional): validasi nama peran pengguna
	// membaca tabel roles di database — peran baru buatan Super
	// Admin langsung sah untuk pengguna. Nil → daftar bawaan.
	Roles *repository.RoleRepo
}

// peranSah memeriksa nama peran ke tabel roles (jatuh ke daftar
// bawaan enam peran bila repo peran tidak terpasang / tabel kosong).
func (s *MasterService) peranSah(nama string) bool {
	if nama == "" {
		return false
	}
	if s.Roles != nil {
		if ok, err := s.Roles.Exists(nama); err == nil && ok {
			return true
		}
		// Baris belum ada di DB (database lama): daftar bawaan tetap sah.
	}
	return DaftarPeranSah[nama]
}

func (s *MasterService) log(actor *util.Claims, action, entity, entityID, desc string) {
	_ = s.Logs.Insert(models.ActivityLog{
		UserID: &actor.UserID, UserName: actor.Name, Action: action,
		Entity: entity, EntityID: entityID, Description: desc,
	})
}

func wajibIsi(nilai, pesan string) error {
	if strings.TrimSpace(nilai) == "" {
		return ErrValidasi{pesan}
	}
	return nil
}

// ---------- Kategori ----------

// SimpanKategori membuat (id=0) atau mengubah kategori.
func (s *MasterService) SimpanKategori(actor *util.Claims, c *models.Category) (*models.Category, error) {
	if err := wajibIsi(c.Name, "nama kategori wajib diisi"); err != nil {
		return nil, err
	}
	if err := wajibIsi(c.CodePrefix, "prefiks kode kategori wajib diisi"); err != nil {
		return nil, err
	}
	if c.EconomicLife <= 0 {
		return nil, ErrValidasi{"umur ekonomis harus lebih dari 0 tahun"}
	}
	// Nama kategori unik di database — periksa lebih dulu agar
	// duplikat menerima 422 yang jelas, bukan 500 berisi error SQL
	// mentah (temuan ronde review).
	if ada, err := s.Items.CategoryByName(c.Name); err != nil {
		return nil, err
	} else if ada != nil && ada.ID != c.ID {
		return nil, ErrValidasi{"nama kategori sudah dipakai: " + c.Name}
	}
	if c.ID == 0 {
		id, err := s.Items.InsertCategory(c)
		if err != nil {
			return nil, err
		}
		c.ID = id
		s.log(actor, "MASTER_CREATE", "categories", c.Name, "Menambah kategori "+c.Name+" (prefiks "+c.CodePrefix+")")
		return c, nil
	}
	if ada, err := s.Items.FindCategoryByID(c.ID); err != nil {
		return nil, err
	} else if ada == nil {
		return nil, ErrTidakKetemu{"kategori tidak ditemukan"}
	}
	if err := s.Items.UpdateCategory(c); err != nil {
		return nil, err
	}
	s.log(actor, "MASTER_UPDATE", "categories", c.Name, "Mengubah kategori "+c.Name)
	return c, nil
}

// HapusKategori menolak bila kategori masih dipakai barang.
func (s *MasterService) HapusKategori(actor *util.Claims, id int64) error {
	// Dulu id yang tidak ada ikut "berhasil" terhapus (update/delete
	// GORM tanpa baris terdampak tidak dianggap error) — handler
	// menjawab sukses palsu (temuan probe API menyeluruh).
	if ada, err := s.Items.FindCategoryByID(id); err != nil {
		return err
	} else if ada == nil {
		return ErrTidakKetemu{"kategori tidak ditemukan"}
	}
	n, err := s.Items.CountItemsInCategory(id)
	if err != nil {
		return err
	}
	if n > 0 {
		return ErrValidasi{fmt.Sprintf("kategori tidak dapat dihapus — masih dipakai %d barang; pindahkan barangnya atau biarkan kategori ini", n)}
	}
	if err := s.Items.DeleteCategory(id); err != nil {
		return err
	}
	s.log(actor, "MASTER_DELETE", "categories", fmt.Sprint(id), "Menghapus kategori yang sudah tidak dipakai")
	return nil
}

// ---------- Unit kerja ----------

// SimpanUnit membuat (id=0) atau mengubah unit kerja.
func (s *MasterService) SimpanUnit(actor *util.Claims, u *models.Unit) (*models.Unit, error) {
	if err := wajibIsi(u.Name, "nama unit kerja wajib diisi"); err != nil {
		return nil, err
	}
	// Nama unit unik secara makna (dipakai sebagai rujukan pengguna,
	// ruangan, dan cakupan data) — duplikat diperiksa seperti kategori.
	if daftar, err := s.Users.ListUnits(); err != nil {
		return nil, err
	} else {
		for _, x := range daftar {
			if x.Name == u.Name && x.ID != u.ID {
				return nil, ErrValidasi{"nama unit kerja sudah dipakai: " + u.Name}
			}
		}
	}
	if u.ID != 0 {
		if ada, err := s.Users.FindUnitByID(u.ID); err != nil {
			return nil, err
		} else if ada == nil {
			return nil, ErrTidakKetemu{"unit kerja tidak ditemukan"}
		}
	}
	if u.ID == 0 {
		id, err := s.Users.InsertUnit(u)
		if err != nil {
			return nil, err
		}
		u.ID = id
		s.log(actor, "MASTER_CREATE", "units", u.Name, "Menambah unit kerja "+u.Name)
		return u, nil
	}
	if err := s.Users.UpdateUnit(u); err != nil {
		return nil, err
	}
	s.log(actor, "MASTER_UPDATE", "units", u.Name, "Mengubah unit kerja "+u.Name)
	return u, nil
}

// HapusUnit menolak bila unit masih punya pengguna, ruangan, atau barang.
func (s *MasterService) HapusUnit(actor *util.Claims, id int64) error {
	if ada, err := s.Users.FindUnitByID(id); err != nil {
		return err
	} else if ada == nil {
		return ErrTidakKetemu{"unit kerja tidak ditemukan"}
	}
	if n, err := s.Users.CountUsersWithUnit(id); err != nil {
		return err
	} else if n > 0 {
		return ErrValidasi{fmt.Sprintf("unit tidak dapat dihapus — masih ada %d pengguna di unit ini", n)}
	}
	rooms, err := s.Master.ListRooms()
	if err != nil {
		return err
	}
	for _, rm := range rooms {
		if rm.UnitID == id {
			return ErrValidasi{"unit tidak dapat dihapus — ruangan " + rm.Name + " masih berada di unit ini"}
		}
	}
	items, err := s.Items.List(repository.ItemFilter{UnitID: &id})
	if err != nil {
		return err
	}
	if len(items) > 0 {
		return ErrValidasi{fmt.Sprintf("unit tidak dapat dihapus — masih ada %d barang tercatat di unit ini", len(items))}
	}
	if err := s.Users.DeleteUnit(id); err != nil {
		return err
	}
	s.log(actor, "MASTER_DELETE", "units", fmt.Sprint(id), "Menghapus unit kerja yang sudah tidak dipakai")
	return nil
}

// ---------- Vendor ----------

// SimpanVendor membuat (id=0) atau mengubah vendor.
func (s *MasterService) SimpanVendor(actor *util.Claims, v *models.Vendor) (*models.Vendor, error) {
	if err := wajibIsi(v.Name, "nama vendor wajib diisi"); err != nil {
		return nil, err
	}
	if daftar, err := s.Vendors.List(); err != nil {
		return nil, err
	} else {
		for _, x := range daftar {
			if x.Name == v.Name && x.ID != v.ID {
				return nil, ErrValidasi{"nama vendor sudah dipakai: " + v.Name}
			}
		}
	}
	if v.ID != 0 {
		if ada, err := s.Vendors.FindByID(v.ID); err != nil {
			return nil, err
		} else if ada == nil {
			return nil, ErrTidakKetemu{"vendor tidak ditemukan"}
		}
	}
	if v.ID == 0 {
		id, err := s.Vendors.InsertVendor(v)
		if err != nil {
			return nil, err
		}
		v.ID = id
		s.log(actor, "MASTER_CREATE", "vendors", v.Name, "Menambah vendor "+v.Name)
		return v, nil
	}
	if err := s.Vendors.UpdateVendor(v); err != nil {
		return nil, err
	}
	s.log(actor, "MASTER_UPDATE", "vendors", v.Name, "Mengubah vendor "+v.Name)
	return v, nil
}

// HapusVendor menolak bila vendor masih dirujuk tiket perawatan.
func (s *MasterService) HapusVendor(actor *util.Claims, id int64) error {
	if ada, err := s.Vendors.FindByID(id); err != nil {
		return err
	} else if ada == nil {
		return ErrTidakKetemu{"vendor tidak ditemukan"}
	}
	n, err := s.Vendors.CountTicketsWithVendor(id)
	if err != nil {
		return err
	}
	if n > 0 {
		return ErrValidasi{fmt.Sprintf("vendor tidak dapat dihapus — masih dirujuk %d tiket perawatan", n)}
	}
	if err := s.Vendors.DeleteVendor(id); err != nil {
		return err
	}
	s.log(actor, "MASTER_DELETE", "vendors", fmt.Sprint(id), "Menghapus vendor yang sudah tidak dipakai")
	return nil
}

// ---------- Jenis stok habis pakai ----------

// SimpanStok membuat (id=0) atau mengubah jenis stok. Jumlah (qty)
// hanya berubah lewat penerimaan/pemakaian — tidak dari master.
func (s *MasterService) SimpanStok(actor *util.Claims, st *models.ConsumableStock) (*models.ConsumableStock, error) {
	if err := wajibIsi(st.Code, "kode jenis stok wajib diisi"); err != nil {
		return nil, err
	}
	if err := wajibIsi(st.Name, "nama jenis stok wajib diisi"); err != nil {
		return nil, err
	}
	// Jumlah & minimum negatif tidak bermakna (temuan ronde review:
	// minimum -1 tersimpan apa adanya dan mengacaukan peringatan
	// stok menipis).
	if st.Qty < 0 {
		return nil, ErrValidasi{"jumlah stok tidak boleh negatif"}
	}
	if st.MinQty < 0 {
		return nil, ErrValidasi{"stok minimum tidak boleh negatif"}
	}
	// Kode stok unik di database — duplikat diperiksa lebih dulu
	// agar pesannya jelas (bukan 500 berisi error SQL mentah).
	if ada, err := s.Items.FindStockByCode(st.Code); err != nil {
		return nil, err
	} else if ada != nil && ada.ID != st.ID {
		return nil, ErrValidasi{"kode stok sudah dipakai: " + st.Code}
	}
	if st.WarehouseCode != "" {
		if loc, err := s.Items.LocationByCode(st.WarehouseCode); err != nil {
			return nil, err
		} else if loc == nil || loc.Type != "gudang" {
			return nil, ErrValidasi{"gudang untuk stok tidak dikenal: " + st.WarehouseCode}
		}
	}
	if st.ID == 0 {
		id, err := s.Items.InsertStock(st)
		if err != nil {
			return nil, err
		}
		st.ID = id
		s.log(actor, "MASTER_CREATE", "stocks", st.Code, "Menambah jenis stok "+st.Name)
		return st, nil
	}
	if err := s.Items.UpdateStock(st); err != nil {
		return nil, err
	}
	s.log(actor, "MASTER_UPDATE", "stocks", st.Code, "Mengubah jenis stok "+st.Name)
	return st, nil
}

// HapusStok menolak bila stok masih berisi (qty > 0).
func (s *MasterService) HapusStok(actor *util.Claims, id int64) error {
	st, err := s.Items.FindStockByID(id)
	if err != nil {
		return err
	}
	if st == nil {
		return ErrTidakKetemu{"jenis stok tidak ditemukan"}
	}
	if st.Qty > 0 {
		return ErrValidasi{fmt.Sprintf("jenis stok %s tidak dapat dihapus — masih berisi %d %s", st.Code, st.Qty, st.Unit)}
	}
	if err := s.Items.DeleteStock(id); err != nil {
		return err
	}
	s.log(actor, "MASTER_DELETE", "stocks", st.Code, "Menghapus jenis stok "+st.Name)
	return nil
}

// ---------- Gedung / Lantai / Ruangan ----------

// SimpanGedung membuat (id=0) atau mengubah gedung.
func (s *MasterService) SimpanGedung(actor *util.Claims, b *models.Building) (*models.Building, error) {
	if err := wajibIsi(b.Name, "nama gedung wajib diisi"); err != nil {
		return nil, err
	}
	if daftar, err := s.Master.ListBuildings(); err != nil {
		return nil, err
	} else {
		for _, x := range daftar {
			if x.Name == b.Name && x.ID != b.ID {
				return nil, ErrValidasi{"nama gedung sudah dipakai: " + b.Name}
			}
		}
	}
	if b.ID != 0 {
		if ada, err := s.Master.FindBuildingByID(b.ID); err != nil {
			return nil, err
		} else if ada == nil {
			return nil, ErrTidakKetemu{"gedung tidak ditemukan"}
		}
	}
	if b.ID == 0 {
		id, err := s.Master.InsertBuilding(b)
		if err != nil {
			return nil, err
		}
		b.ID = id
	} else if err := s.Master.UpdateBuilding(b); err != nil {
		return nil, err
	}
	s.log(actor, "MASTER_SAVE", "buildings", b.Name, "Menyimpan gedung "+b.Name)
	return b, nil
}

// HapusGedung menolak bila gedung masih punya lantai.
func (s *MasterService) HapusGedung(actor *util.Claims, id int64) error {
	if ada, err := s.Master.FindBuildingByID(id); err != nil {
		return err
	} else if ada == nil {
		return ErrTidakKetemu{"gedung tidak ditemukan"}
	}
	n, err := s.Master.CountFloorsOfBuilding(id)
	if err != nil {
		return err
	}
	if n > 0 {
		return ErrValidasi{fmt.Sprintf("gedung tidak dapat dihapus — masih punya %d lantai", n)}
	}
	if err := s.Master.DeleteBuilding(id); err != nil {
		return err
	}
	s.log(actor, "MASTER_DELETE", "buildings", fmt.Sprint(id), "Menghapus gedung kosong")
	return nil
}

// SimpanLantai membuat (id=0) atau mengubah lantai.
func (s *MasterService) SimpanLantai(actor *util.Claims, f *models.Floor) (*models.Floor, error) {
	if err := wajibIsi(f.Name, "nama lantai wajib diisi"); err != nil {
		return nil, err
	}
	if f.BuildingID != 0 {
		if ada, err := s.Master.FindBuildingByID(f.BuildingID); err != nil {
			return nil, err
		} else if ada == nil {
			return nil, ErrTidakKetemu{"gedung untuk lantai ini tidak ditemukan"}
		}
	}
	if f.ID != 0 {
		if ada, err := s.Master.FindFloorByID(f.ID); err != nil {
			return nil, err
		} else if ada == nil {
			return nil, ErrTidakKetemu{"lantai tidak ditemukan"}
		}
	}
	if f.ID == 0 {
		id, err := s.Master.InsertFloor(f)
		if err != nil {
			return nil, err
		}
		f.ID = id
	} else if err := s.Master.UpdateFloor(f); err != nil {
		return nil, err
	}
	s.log(actor, "MASTER_SAVE", "floors", f.Name, "Menyimpan lantai "+f.Name)
	return f, nil
}

// HapusLantai menolak bila lantai masih punya ruangan.
func (s *MasterService) HapusLantai(actor *util.Claims, id int64) error {
	if ada, err := s.Master.FindFloorByID(id); err != nil {
		return err
	} else if ada == nil {
		return ErrTidakKetemu{"lantai tidak ditemukan"}
	}
	n, err := s.Master.CountRoomsOfFloor(id)
	if err != nil {
		return err
	}
	if n > 0 {
		return ErrValidasi{fmt.Sprintf("lantai tidak dapat dihapus — masih punya %d ruangan", n)}
	}
	if err := s.Master.DeleteFloor(id); err != nil {
		return err
	}
	s.log(actor, "MASTER_DELETE", "floors", fmt.Sprint(id), "Menghapus lantai kosong")
	return nil
}

// SimpanRuangan membuat (id=0) atau mengubah ruangan.
func (s *MasterService) SimpanRuangan(actor *util.Claims, rm *models.Room) (*models.Room, error) {
	if err := wajibIsi(rm.Code, "kode ruangan wajib diisi (menjadi kode lokasi barang)"); err != nil {
		return nil, err
	}
	if err := wajibIsi(rm.Name, "nama ruangan wajib diisi"); err != nil {
		return nil, err
	}
	if rm.FloorID != 0 {
		if ada, err := s.Master.FindFloorByID(rm.FloorID); err != nil {
			return nil, err
		} else if ada == nil {
			return nil, ErrTidakKetemu{"lantai untuk ruangan ini tidak ditemukan"}
		}
	}
	if rm.ID == 0 {
		if existing, err := s.Items.LocationByCode(rm.Code); err != nil {
			return nil, err
		} else if existing != nil {
			return nil, ErrValidasi{"kode lokasi sudah dipakai: " + rm.Code}
		}
		id, err := s.Master.InsertRoom(rm)
		if err != nil {
			return nil, err
		}
		rm.ID = id
	} else {
		if ada, err := s.Master.FindRoomByID(rm.ID); err != nil {
			return nil, err
		} else if ada == nil {
			return nil, ErrTidakKetemu{"ruangan tidak ditemukan"}
		}
		if daftar, err := s.Master.ListRooms(); err != nil {
			return nil, err
		} else {
			for _, x := range daftar {
				if x.Code == rm.Code && x.ID != rm.ID {
					return nil, ErrValidasi{"kode lokasi sudah dipakai: " + rm.Code}
				}
			}
		}
		if err := s.Master.UpdateRoom(rm); err != nil {
			return nil, err
		}
	}
	s.log(actor, "MASTER_SAVE", "rooms", rm.Code, "Menyimpan ruangan "+rm.Name+" ("+rm.Code+")")
	return rm, nil
}

// HapusRuangan menolak bila ruangan masih berisi barang.
func (s *MasterService) HapusRuangan(actor *util.Claims, id int64) error {
	rm, err := s.Master.FindRoomByID(id)
	if err != nil {
		return err
	}
	if rm == nil {
		return ErrTidakKetemu{"ruangan tidak ditemukan"}
	}
	n, err := s.Master.CountItemsAtLocation(rm.Code)
	if err != nil {
		return err
	}
	if n > 0 {
		return ErrValidasi{fmt.Sprintf("ruangan %s tidak dapat dihapus — masih berisi %d barang; migrasikan dulu barangnya lewat menu Migrasi", rm.Name, n)}
	}
	if err := s.Master.DeleteRoom(id); err != nil {
		return err
	}
	s.log(actor, "MASTER_DELETE", "rooms", rm.Code, "Menghapus ruangan kosong "+rm.Name)
	return nil
}

// ---------- Gudang + zona/rak ----------

// SimpanGudang membuat (id=0) atau mengubah gudang.
func (s *MasterService) SimpanGudang(actor *util.Claims, w *models.Warehouse) (*models.Warehouse, error) {
	if err := wajibIsi(w.Code, "kode gudang wajib diisi (menjadi kode lokasi barang/stok)"); err != nil {
		return nil, err
	}
	if err := wajibIsi(w.Name, "nama gudang wajib diisi"); err != nil {
		return nil, err
	}
	// Duplikat kode diperiksa LANGSUNG ke tabel warehouses: daftar
	// lokasi gabungan (LocationByCode) melewatkan gudang ber-unit
	// kosong (JOIN units), sehingga duplikat dulu lolos pemeriksaan
	// dan menabrak indeks unik sebagai 500 (temuan probe API).
	if sama, err := s.Master.FindWarehouseByCode(w.Code); err != nil {
		return nil, err
	} else if sama != nil && sama.ID != w.ID {
		return nil, ErrValidasi{"kode gudang sudah dipakai: " + w.Code}
	}
	if w.ID == 0 {
		if existing, err := s.Items.LocationByCode(w.Code); err != nil {
			return nil, err
		} else if existing != nil {
			return nil, ErrValidasi{"kode lokasi sudah dipakai: " + w.Code}
		}
		id, err := s.Master.InsertWarehouse(w)
		if err != nil {
			return nil, err
		}
		w.ID = id
	} else {
		if ada, err := s.Master.FindWarehouseByID(w.ID); err != nil {
			return nil, err
		} else if ada == nil {
			return nil, ErrTidakKetemu{"gudang tidak ditemukan"}
		}
		if err := s.Master.UpdateWarehouse(w); err != nil {
			return nil, err
		}
	}
	s.log(actor, "MASTER_SAVE", "warehouses", w.Code, "Menyimpan gudang "+w.Name+" ("+w.Code+")")
	return w, nil
}

// HapusGudang menolak bila gudang masih berisi barang atau jenis stok.
func (s *MasterService) HapusGudang(actor *util.Claims, id int64) error {
	w, err := s.Master.FindWarehouseByID(id)
	if err != nil {
		return err
	}
	if w == nil {
		return ErrTidakKetemu{"gudang tidak ditemukan"}
	}
	if n, err := s.Master.CountItemsAtLocation(w.Code); err != nil {
		return err
	} else if n > 0 {
		return ErrValidasi{fmt.Sprintf("gudang %s tidak dapat dihapus — masih berisi %d barang; migrasikan dulu lewat menu Migrasi", w.Name, n)}
	}
	if n, err := s.Master.CountStocksAtWarehouse(w.Code); err != nil {
		return err
	} else if n > 0 {
		return ErrValidasi{fmt.Sprintf("gudang %s tidak dapat dihapus — masih menampung %d jenis stok habis pakai", w.Name, n)}
	}
	if err := s.Master.DeleteWarehouse(id); err != nil {
		return err
	}
	s.log(actor, "MASTER_DELETE", "warehouses", w.Code, "Menghapus gudang kosong "+w.Name)
	return nil
}

// SimpanZona membuat (id=0) atau mengubah zona/rak satu gudang.
func (s *MasterService) SimpanZona(actor *util.Claims, z *models.WarehouseZone) (*models.WarehouseZone, error) {
	if err := wajibIsi(z.Name, "nama zona/rak wajib diisi"); err != nil {
		return nil, err
	}
	if w, err := s.Master.FindWarehouseByID(z.WarehouseID); err != nil {
		return nil, err
	} else if w == nil {
		return nil, ErrTidakKetemu{"gudang untuk zona ini tidak ditemukan"}
	}
	if z.ID == 0 {
		id, err := s.Master.InsertZone(z)
		if err != nil {
			return nil, err
		}
		z.ID = id
	} else {
		if ada, err := s.Master.FindZoneByID(z.ID); err != nil {
			return nil, err
		} else if ada == nil {
			return nil, ErrTidakKetemu{"zona/rak tidak ditemukan"}
		}
		if err := s.Master.UpdateZone(z); err != nil {
			return nil, err
		}
	}
	s.log(actor, "MASTER_SAVE", "warehouse_zones", z.Name, "Menyimpan zona/rak "+z.Name)
	return z, nil
}

// HapusZona menghapus zona/rak (barang menunjuk kode gudang, bukan
// zona, jadi zona tidak menahan data barang secara langsung).
func (s *MasterService) HapusZona(actor *util.Claims, id int64) error {
	if ada, err := s.Master.FindZoneByID(id); err != nil {
		return err
	} else if ada == nil {
		return ErrTidakKetemu{"zona/rak tidak ditemukan"}
	}
	if err := s.Master.DeleteZone(id); err != nil {
		return err
	}
	s.log(actor, "MASTER_DELETE", "warehouse_zones", fmt.Sprint(id), "Menghapus zona/rak")
	return nil
}

// ---------- Manajemen pengguna (Super Admin) ----------

// DaftarPeranSah adalah enam peran bawaan InvenTrack — sejak RBAC
// dinamis hanya menjadi jalan pintas aman; sumber kebenaran nama
// peran adalah tabel roles (lihat peranSah).
var DaftarPeranSah = map[string]bool{
	models.RoleSuperAdmin: true, models.RoleAdminInventaris: true,
	models.RolePimpinan: true, models.RoleAdminUnit: true,
	models.RoleAuditor: true, models.RolePegawai: true,
}

// CreateUserInput adalah data pembuatan pengguna oleh Super Admin.
type CreateUserInput struct {
	Name      string `json:"nama"`
	Email     string `json:"email"`
	Password  string `json:"kata_sandi"`
	Role      string `json:"peran"`
	ExtraRole string `json:"peran_tambahan"`
	UnitID    *int64 `json:"unit_id"`
}

// UpdateUserInput adalah data perubahan pengguna (kata sandi kosong =
// tidak diganti; aktif=false = nonaktifkan akun).
type UpdateUserInput struct {
	Name      string `json:"nama"`
	Role      string `json:"peran"`
	ExtraRole string `json:"peran_tambahan"`
	UnitID    *int64 `json:"unit_id"`
	Active    *bool  `json:"aktif"`
	Password  string `json:"kata_sandi"`
}

// emailSah memeriksa format alamat email secara sintaksis (net/mail).
// Dulu "bukan-email" diterima apa adanya sebagai alamat akun —
// akun semacam itu tidak akan pernah bisa menerima notifikasi email
// dan menyesatkan admin (temuan probe API menyeluruh).
func emailSah(email string) bool {
	a, err := mail.ParseAddress(strings.TrimSpace(email))
	return err == nil && a.Address == strings.TrimSpace(email) && strings.Contains(a.Address, "@")
}

// unitSah memastikan unit rujukan pengguna benar-benar ada — dulu
// unit_id 999999 tersimpan apa adanya dan pengguna yatim itu tampil
// tanpa unit kerja yang jelas (temuan probe API menyeluruh).
func (s *MasterService) unitSah(unitID *int64) error {
	if unitID == nil {
		return nil
	}
	u, err := s.Users.FindUnitByID(*unitID)
	if err != nil {
		return err
	}
	if u == nil {
		return ErrValidasi{"unit kerja tidak ditemukan: " + fmt.Sprint(*unitID)}
	}
	return nil
}

// BuatPengguna membuat akun baru dengan kata sandi ter-hash bcrypt.
// Dipakai antara lain untuk membuat akun Super Admin KEDUA — penutup
// catatan M3 bahwa usulan milik Super Admin hanya dapat difinalkan
// Super Admin lain (pemisahan tugas per identitas, bukan peran).
func (s *MasterService) BuatPengguna(actor *util.Claims, in CreateUserInput) (*models.User, error) {
	if err := wajibIsi(in.Name, "nama pengguna wajib diisi"); err != nil {
		return nil, err
	}
	if err := wajibIsi(in.Email, "email pengguna wajib diisi"); err != nil {
		return nil, err
	}
	if !emailSah(in.Email) {
		return nil, ErrValidasi{"format email tidak sah: " + in.Email}
	}
	if len(in.Password) < 8 {
		return nil, ErrValidasi{"kata sandi minimal 8 karakter"}
	}
	if err := s.unitSah(in.UnitID); err != nil {
		return nil, err
	}
	if !s.peranSah(in.Role) {
		return nil, ErrValidasi{"peran tidak dikenal: " + in.Role}
	}
	if in.ExtraRole != "" && !s.peranSah(in.ExtraRole) {
		return nil, ErrValidasi{"peran tambahan tidak dikenal: " + in.ExtraRole}
	}
	if existing, err := s.Users.FindByEmail(in.Email); err != nil {
		return nil, err
	} else if existing != nil {
		return nil, ErrValidasi{"email sudah terdaftar: " + in.Email}
	}
	hash, err := bcrypt.GenerateFromPassword([]byte(in.Password), bcrypt.DefaultCost)
	if err != nil {
		return nil, err
	}
	u := &models.User{
		Name: in.Name, Email: in.Email, PasswordHash: string(hash),
		Role: in.Role, ExtraRole: in.ExtraRole, UnitID: in.UnitID, Active: true,
	}
	id, err := s.Users.InsertUser(u)
	if err != nil {
		return nil, err
	}
	s.log(actor, "USER_CREATE", "users", in.Email,
		fmt.Sprintf("Membuat pengguna %s (%s%s)", in.Name, in.Role,
			map[bool]string{true: " + " + in.ExtraRole, false: ""}[in.ExtraRole != ""]))
	saved, err := s.Users.FindByID(id)
	if err != nil {
		return nil, err
	}
	if saved != nil {
		saved.PasswordHash = ""
	}
	return saved, nil
}

// UbahPengguna mengubah profil/peran/peran tambahan/unit/status aktif
// pengguna. Menonaktifkan akun menghalangi login berikutnya (diperiksa
// AuthService) tanpa menghapus riwayatnya.
func (s *MasterService) UbahPengguna(actor *util.Claims, id int64, in UpdateUserInput) (*models.User, error) {
	u, err := s.Users.FindByID(id)
	if err != nil {
		return nil, err
	}
	if u == nil {
		return nil, ErrTidakKetemu{"pengguna tidak ditemukan"}
	}
	peranLama, aktifLama := u.Role, u.Active
	if in.Name != "" {
		u.Name = in.Name
	}
	if in.Role != "" {
		if !s.peranSah(in.Role) {
			return nil, ErrValidasi{"peran tidak dikenal: " + in.Role}
		}
		u.Role = in.Role
	}
	if !s.peranSah(in.ExtraRole) && in.ExtraRole != "" {
		return nil, ErrValidasi{"peran tambahan tidak dikenal: " + in.ExtraRole}
	}
	u.ExtraRole = in.ExtraRole
	if err := s.unitSah(in.UnitID); err != nil {
		return nil, err
	}
	u.UnitID = in.UnitID
	// Anti-terkunci (lanjutan invarian RBAC §17): Super Admin AKTIF
	// TERAKHIR tidak boleh dinonaktifkan atau diturunkan perannya —
	// sesudah itu tidak ada lagi yang bisa masuk untuk memulihkan
	// akses siapa pun. Dulu menonaktifkan diri sendiri sebagai
	// satu-satunya Super Admin berhasil dan mengunci seluruh sistem
	// (temuan probe API menyeluruh).
	menonaktifkan := in.Active != nil && !*in.Active
	menurunkan := in.Role != "" && in.Role != models.RoleSuperAdmin
	if peranLama == models.RoleSuperAdmin && aktifLama && (menonaktifkan || menurunkan) {
		daftar, err := s.Users.ListUsers()
		if err != nil {
			return nil, err
		}
		lain := 0
		for _, x := range daftar {
			if x.ID != u.ID && x.Role == models.RoleSuperAdmin && x.Active {
				lain++
			}
		}
		if lain == 0 {
			return nil, ErrValidasi{"tidak dapat menonaktifkan/menurunkan Super Admin aktif terakhir — buat atau aktifkan Super Admin lain terlebih dahulu"}
		}
	}
	if in.Active != nil {
		u.Active = *in.Active
	}
	if in.Password != "" {
		if len(in.Password) < 8 {
			return nil, ErrValidasi{"kata sandi minimal 8 karakter"}
		}
		hash, err := bcrypt.GenerateFromPassword([]byte(in.Password), bcrypt.DefaultCost)
		if err != nil {
			return nil, err
		}
		u.PasswordHash = string(hash)
	}
	if err := s.Users.UpdateUser(u); err != nil {
		return nil, err
	}
	s.log(actor, "USER_UPDATE", "users", u.Email,
		fmt.Sprintf("Mengubah pengguna %s — peran %s, aktif: %v", u.Name, u.Role, u.Active))
	saved, err := s.Users.FindByID(id)
	if err != nil {
		return nil, err
	}
	if saved != nil {
		saved.PasswordHash = ""
	}
	return saved, nil
}

// DaftarPengguna mengembalikan semua pengguna (tanpa hash).
func (s *MasterService) DaftarPengguna() ([]models.User, error) {
	return s.Users.ListUsers()
}
