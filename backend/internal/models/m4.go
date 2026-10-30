package models

// Model Milestone 4: sesi stock opname + daftar periksanya, outbox
// notifikasi + pengaturan pemicu, struktur lokasi untuk Denah & Data
// Master (gedung/lantai/ruangan/gudang/zona), serta DTO laporan resmi
// (KIB, DBR, semesteran, penyusutan), dokumen terbit, dan hasil scan QR.
//
// Seperti model milestone sebelumnya: struct tabel memetakan ke skema
// hasil migrasi .sql berversi (BUKAN AutoMigrate); DTO laporan adalah
// susunan hitungan service, bukan tabel.

// ---------- Stock Opname / Audit ----------

// OpnameSession adalah satu sesi stock opname. Sesi berstatus "Draf"
// tersimpan di database — pekerjaan yang terputus (istirahat, ganti
// shift) dilanjutkan petugas lain dari titik terakhir. Finalisasi
// menerbitkan Berita Acara Opname (ba_no) dan tindak lanjut selisih.
type OpnameSession struct {
	CompanyID    int64        `gorm:"column:company_id" json:"-"`
	ID           int64        `gorm:"column:id;primaryKey" json:"id"`
	OpnameNo     string       `gorm:"column:opname_no" json:"no_opname"`
	Title        string       `gorm:"column:title" json:"judul"`
	ScopeType    string       `gorm:"column:scope_type" json:"cakupan_tipe"` // lokasi | unit | semua
	ScopeLocCode string       `gorm:"column:scope_location_code" json:"cakupan_lokasi_kode,omitempty"`
	ScopeLocName string       `gorm:"-" json:"cakupan_lokasi,omitempty"`
	ScopeUnitID  *int64       `gorm:"column:scope_unit_id" json:"cakupan_unit_id,omitempty"`
	AuditDate    string       `gorm:"column:audit_date" json:"tanggal"`
	LeaderID     *int64       `gorm:"column:leader_id" json:"pemimpin_id,omitempty"`
	LeaderName   string       `gorm:"column:leader_name" json:"pemimpin"`
	Status       string       `gorm:"column:status" json:"status"` // Draf | Final
	BANo         string       `gorm:"column:ba_no" json:"no_ba_opname,omitempty"`
	FinalizedBy  string       `gorm:"column:finalized_by" json:"difinalisasi_oleh,omitempty"`
	FinalizedAt  string       `gorm:"column:finalized_at" json:"difinalisasi_pada,omitempty"`
	CreatedByID  int64        `gorm:"column:created_by_id" json:"-"`
	CreatedBy    string       `gorm:"column:created_by_name" json:"dibuat_oleh"`
	CreatedAt    string       `gorm:"column:created_at;<-:false" json:"dibuat_pada"`
	Items        []OpnameItem `gorm:"-" json:"daftar_periksa,omitempty"`
	Stats        *OpnameStats `gorm:"-" json:"ringkasan,omitempty"`
	FollowUps    []string     `gorm:"-" json:"tindak_lanjut,omitempty"` // nomor pengajuan/usulan hasil finalisasi
}

// TableName memetakan OpnameSession ke tabel opname_sessions.
func (OpnameSession) TableName() string { return "opname_sessions" }

// OpnameItem adalah satu baris daftar periksa opname (potret barang saat
// sesi dibuat + hasil pemeriksaan fisiknya).
type OpnameItem struct {
	CompanyID      int64  `gorm:"column:company_id" json:"-"`
	ID             int64  `gorm:"column:id;primaryKey" json:"id"`
	SessionID      int64  `gorm:"column:session_id" json:"sesi_id"`
	ItemID         int64  `gorm:"column:item_id" json:"item_id"`
	ItemCode       string `gorm:"column:item_code" json:"kode_barang"`
	ItemName       string `gorm:"-" json:"nama_barang"`
	LocationCode   string `gorm:"column:location_code" json:"lokasi_kode"`
	CheckStatus    string `gorm:"column:check_status" json:"hasil"` // Belum Dicek | Ditemukan | Tidak Ditemukan | Selisih Kondisi
	ConditionFound string `gorm:"column:condition_found" json:"kondisi_ditemukan,omitempty"`
	Note           string `gorm:"column:note" json:"catatan,omitempty"`
	EvidenceID     *int64 `gorm:"column:evidence_id" json:"bukti_id,omitempty"`
	CheckedBy      string `gorm:"column:checked_by_name" json:"diperiksa_oleh,omitempty"`
	CheckedAt      string `gorm:"column:checked_at" json:"diperiksa_pada,omitempty"`
}

// TableName memetakan OpnameItem ke tabel opname_items.
func (OpnameItem) TableName() string { return "opname_items" }

// OpnameStats adalah hitungan ringkas satu sesi (dihitung service).
type OpnameStats struct {
	Total         int `json:"total"`
	Checked       int `json:"sudah_dicek"`
	Found         int `json:"ditemukan"`
	NotFound      int `json:"tidak_ditemukan"`
	ConditionDiff int `json:"selisih_kondisi"`
	Discrepancy   int `json:"total_selisih"` // tidak ditemukan + selisih kondisi
}

// ---------- Notifikasi (outbox) ----------

// Notification adalah satu baris outbox notifikasi. Baris ini BUKTI
// peristiwa tercatat — bukan bukti terkirim ke WhatsApp/Email (belum
// ada kredensial pengirim; lihat status & PENJELASAN_KODE bab M4).
type Notification struct {
	CompanyID       int64  `gorm:"column:company_id" json:"-"`
	ID              int64  `gorm:"column:id;primaryKey" json:"id"`
	EventType       string `gorm:"column:event_type" json:"jenis_peristiwa"`
	Title           string `gorm:"column:title" json:"judul"`
	Body            string `gorm:"column:body" json:"isi,omitempty"`
	RecipientRole   string `gorm:"column:recipient_role" json:"penerima_peran,omitempty"`
	RecipientUserID *int64 `gorm:"column:recipient_user_id" json:"penerima_user_id,omitempty"`
	Channel         string `gorm:"column:channel" json:"kanal"` // internal | whatsapp | email
	Status          string `gorm:"column:status" json:"status"` // Tercatat | Menunggu Pengiriman | Dibaca
	RefType         string `gorm:"column:ref_type" json:"ref_tipe,omitempty"`
	RefID           string `gorm:"column:ref_id" json:"ref_id,omitempty"`
	ReadAt          string `gorm:"column:read_at" json:"dibaca_pada,omitempty"`
	CreatedAt       string `gorm:"column:created_at;<-:false" json:"dibuat_pada"`
}

// TableName memetakan Notification ke tabel notifications.
func (Notification) TableName() string { return "notifications" }

// NotificationSetting adalah toggle satu pemicu notifikasi & kanalnya.
type NotificationSetting struct {
	CompanyID int64  `gorm:"column:company_id" json:"-"`
	ID        int64  `gorm:"column:id;primaryKey" json:"id"`
	EventType string `gorm:"column:event_type" json:"jenis_peristiwa"`
	Label     string `gorm:"column:label" json:"label"`
	Channel   string `gorm:"column:channel" json:"kanal"`
	Enabled   bool   `gorm:"column:enabled" json:"aktif"`
}

// TableName memetakan NotificationSetting ke tabel notification_settings.
func (NotificationSetting) TableName() string { return "notification_settings" }

// ---------- Struktur lokasi (Denah & Data Master) ----------

// Building adalah gedung pada hierarki lokasi.
type Building struct {
	CompanyID int64  `gorm:"column:company_id" json:"-"`
	ID        int64  `gorm:"column:id;primaryKey" json:"id"`
	Name      string `gorm:"column:name" json:"nama"`
	Address   string `gorm:"column:address" json:"alamat"`
}

// TableName memetakan Building ke tabel buildings.
func (Building) TableName() string { return "buildings" }

// Floor adalah lantai di dalam gedung.
type Floor struct {
	CompanyID  int64  `gorm:"column:company_id" json:"-"`
	ID         int64  `gorm:"column:id;primaryKey" json:"id"`
	BuildingID int64  `gorm:"column:building_id" json:"gedung_id"`
	Name       string `gorm:"column:name" json:"nama"`
}

// TableName memetakan Floor ke tabel floors.
func (Floor) TableName() string { return "floors" }

// Room adalah ruangan penempatan barang (kode = location_code barang).
type Room struct {
	CompanyID int64  `gorm:"column:company_id" json:"-"`
	ID        int64  `gorm:"column:id;primaryKey" json:"id"`
	FloorID   int64  `gorm:"column:floor_id" json:"lantai_id"`
	Code      string `gorm:"column:code" json:"kode"`
	Name      string `gorm:"column:name" json:"nama"`
	UnitID    int64  `gorm:"column:unit_id" json:"unit_id"`
	Custodian string `gorm:"column:custodian" json:"penanggung_jawab,omitempty"`
	ItemCount int    `gorm:"-" json:"jumlah_barang,omitempty"`
}

// TableName memetakan Room ke tabel rooms.
func (Room) TableName() string { return "rooms" }

// Warehouse adalah gudang penyimpanan (kode = location_code barang/stok).
type Warehouse struct {
	CompanyID int64           `gorm:"column:company_id" json:"-"`
	ID        int64           `gorm:"column:id;primaryKey" json:"id"`
	Code      string          `gorm:"column:code" json:"kode"`
	Name      string          `gorm:"column:name" json:"nama"`
	Address   string          `gorm:"column:address" json:"alamat"`
	UnitID    int64           `gorm:"column:unit_id" json:"unit_id"`
	Custodian string          `gorm:"column:custodian" json:"penanggung_jawab,omitempty"`
	ItemCount int             `gorm:"-" json:"jumlah_barang,omitempty"`
	Zones     []WarehouseZone `gorm:"-" json:"zona,omitempty"`
}

// TableName memetakan Warehouse ke tabel warehouses.
func (Warehouse) TableName() string { return "warehouses" }

// WarehouseZone adalah zona/rak di dalam gudang beserta kapasitasnya.
type WarehouseZone struct {
	CompanyID   int64  `gorm:"column:company_id" json:"-"`
	ID          int64  `gorm:"column:id;primaryKey" json:"id"`
	WarehouseID int64  `gorm:"column:warehouse_id" json:"gudang_id"`
	Name        string `gorm:"column:name" json:"nama"`
	Capacity    int    `gorm:"column:capacity" json:"kapasitas"`
}

// TableName memetakan WarehouseZone ke tabel warehouse_zones.
func (WarehouseZone) TableName() string { return "warehouse_zones" }

// FloorplanFloor adalah satu lantai pada denah: ruangan + jumlah barangnya.
type FloorplanFloor struct {
	BuildingID   int64  `json:"gedung_id"`
	BuildingName string `json:"gedung"`
	FloorID      int64  `json:"lantai_id"`
	FloorName    string `json:"lantai"`
	Rooms        []Room `json:"ruangan"`
}

// ---------- Laporan resmi (DTO hitungan, bukan tabel) ----------

// KIBReport adalah Kartu Inventaris Barang: seluruh aset aktif per
// kategori beserta totalnya — dihitung dari data saat diminta.
type KIBReport struct {
	Rows             []Item `json:"baris"`
	Count            int    `json:"jumlah_barang"`
	TotalAcquisition int64  `json:"total_nilai_perolehan"`
	TotalBook        int64  `json:"total_nilai_buku"`
	Category         string `json:"kategori,omitempty"`
}

// DBRRoom adalah satu Daftar Barang Ruangan: lokasi, penanggung jawab,
// dan barang yang tercatat di dalamnya.
type DBRRoom struct {
	Location  Location `json:"lokasi"`
	Custodian string   `json:"penanggung_jawab"`
	Count     int      `json:"jumlah_barang"`
	Items     []Item   `json:"barang"`
}

// SemesterReport adalah rekap semesteran: keadaan aset per kategori &
// kondisi, ditambah mutasi masuk/keluar, penghapusan, dan total nilai buku.
type SemesterReport struct {
	Year           int                 `json:"tahun"`
	Semester       int                 `json:"semester"`
	PeriodLabel    string              `json:"periode"`
	ByCategory     []CategoryAggregate `json:"per_kategori"`
	ByCondition    map[string]int      `json:"per_kondisi"`
	TotalItems     int                 `json:"total_aset_aktif"`
	TotalBook      int64               `json:"total_nilai_buku"`
	ReceiptsCount  int                 `json:"penerimaan_jumlah"`      // GR terbit pada periode
	ReceiptsQty    int                 `json:"penerimaan_total_unit"`  // unit diterima baik pada periode
	MutationsCount int                 `json:"mutasi_batch_jumlah"`    // batch mutasi dieksekusi pada periode
	MutationsItems int                 `json:"mutasi_barang_jumlah"`   // barang berpindah pada periode
	DisposalsCount int                 `json:"penghapusan_jumlah"`     // BA Penghapusan terbit pada periode
	DisposalsValue int64               `json:"penghapusan_nilai_buku"` // total nilai buku yang dihapuskan
	LoansCount     int                 `json:"peminjaman_jumlah"`      // peminjaman dibuat pada periode
}

// DepreciationRow adalah rincian penyusutan garis lurus satu barang.
type DepreciationRow struct {
	ItemID        int64  `json:"item_id"`
	ItemCode      string `json:"kode_barang"`
	ItemName      string `json:"nama_barang"`
	Category      string `json:"kategori"`
	Year          int    `json:"tahun_perolehan"`
	Acquisition   int64  `json:"nilai_perolehan"`
	EconomicLife  int    `json:"umur_ekonomis_tahun"`
	PerYear       int64  `json:"penyusutan_per_tahun"`
	YearsUsed     int    `json:"tahun_pakai"`
	Accumulated   int64  `json:"akumulasi_penyusutan"`
	BookValue     int64  `json:"nilai_buku"`
	RemainingLife int    `json:"sisa_umur_tahun"`
}

// ---------- Dokumen terbit & Scan QR ----------

// Document adalah satu dokumen resmi yang diterbitkan sistem (BAST,
// BA Mutasi, BA Penghapusan, BA Opname, laporan) + tautan cetaknya.
// Daftar ini DISUSUN dari tabel-tabel pemilik dokumen, bukan tabel baru.
type Document struct {
	Kind     string `json:"jenis"` // BAST | BA Mutasi | BA Penghapusan | BA Opname | Laporan
	No       string `json:"nomor"`
	Title    string `json:"judul"`
	Date     string `json:"tanggal"`
	PrintURL string `json:"tautan_cetak"` // path API halaman cetak HTML
}

// ScanResult adalah hasil pemindaian/pengetikan kode aset: barangnya +
// aksi cepat yang BOLEH dilakukan peran pemanggil (dihitung di backend,
// bukan sekadar disembunyikan di UI).
type ScanResult struct {
	Item     *Item    `json:"barang"`
	Actions  []string `json:"aksi"` // detail | ajukan_pinjam | lapor_rusak | tandai_opname | verifikasi_label
	OpnameID int64    `json:"sesi_opname_aktif_id,omitempty"`
	OpnameNo string   `json:"sesi_opname_aktif_no,omitempty"`
}
