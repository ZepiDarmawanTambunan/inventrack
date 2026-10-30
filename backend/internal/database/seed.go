package database

import (
	"database/sql"
	"fmt"

	"golang.org/x/crypto/bcrypt"

	"inventrack/backend/internal/models"
	"inventrack/backend/internal/rbac"
)

// SeedPassword adalah kata sandi default semua akun contoh.
// DIDOKUMENTASIKAN di README_DEV.md — wajib diganti sebelum production.
const SeedPassword = "inventrack123"

// Seed mengisi data contoh kanonik prototipe InvenTrack bila database masih
// kosong — SEMUA barisnya milik perusahaan contoh pertama (company_id=1,
// "PT Nusantara Karya", dibuat SeedPlatform): organisasi & unit,
// gedung/lantai/ruangan, gudang + zona, kategori, vendor, 6 pengguna
// (satu per peran; superadmin@ menjadi Owner perusahaan itu),
// 16 aset contoh, dan stok habis pakai.
// Total nilai perolehan 16 aset = Rp258.950.000; nilai bukunya (rumus garis
// lurus util.NilaiBuku) = Rp115.343.750.
func Seed(db *sql.DB) error {
	var n int
	// Penjaga idempotensi menghitung pengguna TENANT saja: akun
	// Master platform dibuat SeedPlatform SEBELUM seeder ini dan
	// tidak boleh memblokir pengisian data contoh perusahaan 1.
	if err := db.QueryRow("SELECT COUNT(*) FROM users WHERE is_master = 0").Scan(&n); err != nil {
		return err
	}
	if n > 0 {
		return nil // sudah pernah di-seed; jangan dobel
	}

	exec := func(q string, args ...any) (int64, error) {
		res, err := db.Exec(q, args...)
		if err != nil {
			return 0, fmt.Errorf("seed %q: %w", q, err)
		}
		id, _ := res.LastInsertId()
		return id, nil
	}

	// Peran & pembagian izin (RBAC dinamis, migrasi 000006; per-tenant
	// sejak SaaS Fase 1): enam peran bawaan dengan matriks bawaan
	// kode (rbac.DefaultMatrix) untuk tenant 1 — sesudah seed,
	// pembagian hidup di tabel ini dan dapat diubah Owner dari
	// aplikasi.
	labels := map[string]string{
		models.RoleOwner: "Owner", models.RoleAdminInventaris: "Admin Inventaris",
		models.RolePimpinan: "Pimpinan / Kepala Unit", models.RoleAdminUnit: "Admin Unit",
		models.RoleAuditor: "Auditor", models.RolePegawai: "Pegawai",
	}
	for i, nama := range rbac.BuiltinRoles {
		rid, err := exec("INSERT INTO roles (company_id, name, label, scope, is_system, sort_order) VALUES (1, ?, ?, ?, 1, ?)",
			nama, labels[nama], rbac.BuiltinScope[nama], (i+1)*10)
		if err != nil {
			return err
		}
		for _, p := range rbac.DefaultMatrix[nama] {
			if _, err := exec("INSERT INTO role_permissions (role_id, permission_key) VALUES (?, ?)", rid, p); err != nil {
				return err
			}
		}
	}

	orgID, err := exec("INSERT INTO organizations (name, company_id) VALUES (?, 1)", "PT Nusantara Karya")
	if err != nil {
		return err
	}

	// Unit kerja — nama mengikuti pemetaan unit per lokasi di prototipe.
	unitIDs := map[string]int64{}
	for _, u := range []string{"Direksi", "Fasilitas Bersama", "Keuangan & Umum", "Teknologi Informasi", "Operasional"} {
		id, err := exec("INSERT INTO units (org_id, name, company_id) VALUES (?, ?, 1)", orgID, u)
		if err != nil {
			return err
		}
		unitIDs[u] = id
	}

	// Gedung, lantai, ruangan.
	gedungA, err := exec("INSERT INTO buildings (name, address, company_id) VALUES (?, ?, 1)", "Gedung A", "Kantor Pusat")
	if err != nil {
		return err
	}
	floorIDs := map[string]int64{}
	for _, f := range []string{"Lantai 1", "Lantai 2", "Basement"} {
		id, err := exec("INSERT INTO floors (building_id, name, company_id) VALUES (?, ?, 1)", gedungA, f)
		if err != nil {
			return err
		}
		floorIDs[f] = id
	}
	rooms := []struct{ code, name, lantai, unit string }{
		{"r-direktur", "R. Direktur", "Lantai 2", "Direksi"},
		{"r-rapat", "R. Rapat Utama", "Lantai 2", "Fasilitas Bersama"},
		{"r-keuangan", "R. Keuangan", "Lantai 2", "Keuangan & Umum"},
		{"r-hrd", "R. HRD", "Lantai 2", "Keuangan & Umum"},
		{"r-it", "R. IT & Server", "Lantai 2", "Teknologi Informasi"},
		{"r-operasional", "R. Operasional", "Lantai 2", "Operasional"},
		{"r-arsip", "Ruang Arsip", "Lantai 1", "Keuangan & Umum"},
	}
	for _, r := range rooms {
		if _, err := exec("INSERT INTO rooms (floor_id, code, name, unit_id, company_id) VALUES (?, ?, ?, ?, 1)",
			floorIDs[r.lantai], r.code, r.name, unitIDs[r.unit]); err != nil {
			return err
		}
	}

	// Gudang + zona/rak.
	gudang := []struct {
		code, name, alamat, unit string
		zones                    [][2]any
	}{
		{"gudang-pusat", "Gudang Pusat", "Area Gudang · Belakang Gedung A", "Keuangan & Umum",
			[][2]any{{"Zona A · Elektronik", 40}, {"Zona B · Furnitur", 60}, {"Zona C · Arsip", 80}, {"Zona D · ATK", 60}}},
		{"gudang-it", "Gudang IT", "Gedung A · Basement", "Teknologi Informasi",
			[][2]any{{"Rak IT-1 · Laptop", 30}, {"Rak IT-2 · Monitor", 30}, {"Rak IT-3 · Kabel & Aksesori", 45}}},
	}
	for _, g := range gudang {
		gid, err := exec("INSERT INTO warehouses (code, name, address, unit_id, company_id) VALUES (?, ?, ?, ?, 1)",
			g.code, g.name, g.alamat, unitIDs[g.unit])
		if err != nil {
			return err
		}
		for _, z := range g.zones {
			if _, err := exec("INSERT INTO warehouse_zones (warehouse_id, name, capacity, company_id) VALUES (?, ?, ?, 1)",
				gid, z[0], z[1]); err != nil {
				return err
			}
		}
	}

	// Kategori (prefiks kode & umur ekonomis mengikuti prototipe).
	catIDs := map[string]int64{}
	for _, c := range []struct {
		name, prefix string
		life         int
	}{
		{"Elektronik & IT", "ELK", 4}, {"Furnitur", "FUR", 8}, {"Kendaraan", "KEN", 5},
		{"Mesin & Perkakas", "MES", 6}, {"ATK & Habis Pakai", "ATK", 2},
	} {
		id, err := exec("INSERT INTO categories (name, code_prefix, economic_life, company_id) VALUES (?, ?, ?, 1)", c.name, c.prefix, c.life)
		if err != nil {
			return err
		}
		catIDs[c.name] = id
	}

	// Vendor contoh dari Data Master prototipe.
	for _, v := range [][3]string{
		{"PT Dingin Sejahtera", "Servis AC & pendingin", "(021) 555-0182"},
		{"Epson Service Center", "Servis proyektor & printer Epson", "1500-766"},
		{"Dell ProSupport", "Maintenance server & garansi Dell", "(021) 555-0147"},
		{"HP Service Center", "Servis printer & laptop HP", "1500-862"},
		{"Internal — Divisi IT", "Kalibrasi & perawatan internal", "Ekstensi 214"},
	} {
		if _, err := exec("INSERT INTO vendors (name, service, contact, company_id) VALUES (?, ?, ?, 1)", v[0], v[1], v[2]); err != nil {
			return err
		}
	}

	// Pengguna: satu contoh per peran (6 peran). Unit nil = cakupan semua unit.
	hash, err := bcrypt.GenerateFromPassword([]byte(SeedPassword), bcrypt.DefaultCost)
	if err != nil {
		return err
	}
	users := []struct {
		name, email, role string
		unit              *int64
	}{
		{"Administrator Sistem", "superadmin@inventrack.local", models.RoleOwner, nil},
		{"Bagas Saputra", "bagas@inventrack.local", "Admin Inventaris", nil},
		{"Dewi Lestari", "dewi@inventrack.local", "Pimpinan / Kepala Unit", nil},
		{"Andi Wijaya", "andi@inventrack.local", "Auditor", nil},
		{"Sari Wulandari", "sari@inventrack.local", "Admin Unit", ptr(unitIDs["Keuangan & Umum"])},
		{"Rizky Pratama", "rizky@inventrack.local", "Pegawai", ptr(unitIDs["Operasional"])},
	}
	for _, u := range users {
		if _, err := exec("INSERT INTO users (company_id, name, email, password_hash, role, unit_id, active) VALUES (1, ?, ?, ?, ?, ?, 1)",
			u.name, u.email, string(hash), u.role, u.unit); err != nil {
			return err
		}
	}

	// 16 aset contoh kanonik prototipe.
	type seedItem struct {
		code, name, kat, brand, loc, unit, pj, kondisi, status string
		nilai                                                  int64
		tahun                                                  int
	}
	items := []seedItem{
		{"INV-ELK-0001", "Laptop ThinkPad T14 Gen 3", "Elektronik & IT", "Lenovo ThinkPad", "r-operasional", "Operasional", "Rizky Pratama", "Baik", "Digunakan", 18500000, 2023},
		{"INV-ELK-0002", "Monitor LED 24\" P2422H", "Elektronik & IT", "Dell", "r-keuangan", "Keuangan & Umum", "Sari Wulandari", "Baik", "Digunakan", 2750000, 2022},
		{"INV-ELK-0003", "Proyektor EB-X51 3800 Lumens", "Elektronik & IT", "Epson", "r-rapat", "Fasilitas Bersama", "Unit Umum", "Baik", "Digunakan", 8900000, 2024},
		{"INV-ELK-0004", "Printer LaserJet Pro M404dn", "Elektronik & IT", "HP", "r-keuangan", "Keuangan & Umum", "Unit Keuangan", "Perlu Perbaikan", "Perbaikan", 4600000, 2021},
		{"INV-FUR-0005", "Kursi Direktur Kulit Premium", "Furnitur", "—", "r-direktur", "Direksi", "Direktur Utama", "Baik", "Digunakan", 5200000, 2022},
		{"INV-ELK-0006", "AC Split 2 PK Inverter", "Elektronik & IT", "Daikin", "r-rapat", "Fasilitas Bersama", "Unit Umum", "Baik", "Digunakan", 9800000, 2023},
		{"INV-ELK-0007", "Server PowerEdge R750 + Rack 42U", "Elektronik & IT", "Dell", "r-it", "Teknologi Informasi", "Divisi IT", "Baik", "Digunakan", 128000000, 2024},
		{"INV-FUR-0008", "Lemari Arsip Besi 4 Laci", "Furnitur", "Brother", "r-arsip", "Keuangan & Umum", "Unit Kearsipan", "Baik", "Digunakan", 3100000, 2020},
		{"INV-FUR-0009", "Meja Rapat Oval 10 Kursi (Set)", "Furnitur", "—", "r-rapat", "Fasilitas Bersama", "Unit Umum", "Baik", "Digunakan", 15750000, 2022},
		{"INV-ELK-0010", "Laptop EliteBook 840 G9 (Cadangan)", "Elektronik & IT", "HP", "gudang-it", "Teknologi Informasi", "Divisi IT", "Baik", "Tersedia", 16900000, 2024},
		{"INV-ELK-0011", "Monitor UltraGear 27\" (Cadangan)", "Elektronik & IT", "LG", "gudang-it", "Teknologi Informasi", "Divisi IT", "Baik", "Tersedia", 3400000, 2024},
		{"INV-FUR-0012", "Kursi Kantor Ergonomis", "Furnitur", "—", "gudang-pusat", "Keuangan & Umum", "Unit Umum", "Rusak Ringan", "Disimpan", 1850000, 2021},
		{"INV-ELK-0013", "Printer imageCLASS MF445dw", "Elektronik & IT", "Canon", "gudang-pusat", "Keuangan & Umum", "Unit Umum", "Baik", "Menunggu Pelabelan", 5900000, 2023},
		{"INV-ELK-0014", "Proyektor MX550 (Pinjaman Cabang)", "Elektronik & IT", "BenQ", "r-rapat", "Fasilitas Bersama", "Cabang Bandung", "Baik", "Dipinjam", 6700000, 2023},
		{"INV-ELK-0015", "Laptop ThinkPad X1 Carbon (Unit Direksi)", "Elektronik & IT", "Lenovo ThinkPad", "r-direktur", "Direksi", "Sekretariat Direksi", "Baik", "Dipinjam", 24500000, 2024},
		{"INV-ELK-0016", "Monitor Portable 15,6\" (Presentasi)", "Elektronik & IT", "Asus ZenScreen", "gudang-it", "Teknologi Informasi", "Divisi IT", "Baik", "Dipinjam", 3100000, 2025},
	}
	for _, it := range items {
		serialState, photoNameplate := "tidak", 0
		serial := ""
		if it.kat == "Elektronik & IT" {
			serialState, photoNameplate = "ya", 1
			serial = "SN-" + it.code[4:]
		}
		if _, err := exec(`INSERT INTO items (company_id, code, name, category_id, brand, location_code, unit_id,
			custodian, condition_state, status, acquisition_value, acquisition_year, source,
			serial_number, serial_state, photo_overall, photo_nameplate, invoice_status)
			VALUES (1, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, 'Pembelian', ?, ?, 1, ?, 'diunggah')`,
			it.code, it.name, catIDs[it.kat], it.brand, it.loc, unitIDs[it.unit], it.pj,
			it.kondisi, it.status, it.nilai, it.tahun, serial, serialState, photoNameplate); err != nil {
			return err
		}
	}

	// Tanggal akhir garansi contoh (M3) — dipilih agar daftar pengingat
	// garansi langsung memperlihatkan kelompok 7/30/90 hari terhadap
	// tanggal-tanggal di sekitar masa pengembangan (akhir 2026).
	for code, until := range map[string]string{
		"INV-ELK-0001": "2026-10-30", // ±7 hari
		"INV-ELK-0015": "2026-11-20", // ±30 hari
		"INV-ELK-0007": "2027-01-15", // ±90 hari
		"INV-ELK-0010": "2028-06-30", // masih lama — tidak masuk daftar
	} {
		if _, err := exec("UPDATE items SET warranty_until = ? WHERE code = ?", until, code); err != nil {
			return err
		}
	}

	// Stok habis pakai contoh (dari prototipe).
	for _, s := range []struct {
		code, name, satuan, loc string
		qty, min                int
	}{
		{"HP-ATK-001", "Kertas A4 80 gsm", "rim", "gudang-pusat", 42, 20},
		{"HP-ATK-002", "Toner HP CF259A", "unit", "gudang-pusat", 3, 5},
		{"HP-ATK-003", "Tinta Epson 003", "botol", "gudang-pusat", 8, 10},
		{"HP-ATK-004", "Baterai AA (pak isi 4)", "pak", "gudang-pusat", 0, 6},
		{"HP-ELK-005", "Kabel HDMI 1,5 m", "pcs", "gudang-it", 40, 10},
		{"HP-ELK-006", "Mouse Wireless", "pcs", "gudang-it", 25, 8},
		{"HP-UMM-007", "Sarung Tangan Kerja", "pasang", "gudang-pusat", 60, 24},
	} {
		if _, err := exec("INSERT INTO consumable_stocks (code, name, unit_measure, qty, min_qty, warehouse_code, company_id) VALUES (?, ?, ?, ?, ?, ?, 1)",
			s.code, s.name, s.satuan, s.qty, s.min, s.loc); err != nil {
			return err
		}
	}

	// Baris log awal agar fondasi audit trail langsung terlihat.
	if _, err := exec(`INSERT INTO activity_logs (company_id, user_name, action, entity, description)
		VALUES (1, 'Sistem', 'SEED', 'database', 'Data contoh awal InvenTrack dimuat (16 aset prototipe)')`); err != nil {
		return err
	}
	return nil
}

func ptr(v int64) *int64 { return &v }
