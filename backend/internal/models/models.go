// Package models mendefinisikan struktur data yang dipertukarkan
// antar lapisan (repository → service → handler) dan ke frontend.
//
// Sejak refaktor M2, struct di sini juga menjadi model GORM di lapisan
// repository: tag `gorm:"column:..."` memetakan field ke kolom tabel hasil
// migrasi .sql (BUKAN AutoMigrate). Field tampilan yang bukan kolom
// (mis. nama lokasi, nilai buku) ditandai `gorm:"-"` dan diisi service/
// repository dari relasi — kontrak JSON ke frontend tidak berubah.
package models

// Peran pengguna InvenTrack di dalam satu perusahaan (tenant).
// Sejak SaaS Fase 1 (migrasi 000007) peran puncak tenant bernama
// "Owner" — sebelumnya "Super Admin" (baris peran yang sama, diganti
// nama oleh migrasi); akun Master platform adalah lapis terpisah
// (users.is_master), bukan peran tenant.
const (
	RoleOwner           = "Owner"
	RoleAdminInventaris = "Admin Inventaris"
	RolePimpinan        = "Pimpinan / Kepala Unit"
	RoleAdminUnit       = "Admin Unit"
	RoleAuditor         = "Auditor"
	RolePegawai         = "Pegawai"
)

// HakAkses adalah ringkasan izin efektif pengguna untuk frontend
// (RBAC dinamis): menu yang boleh ditampilkan + aksi yang boleh
// dilakukan. Dihitung server dari tabel roles/role_permissions —
// frontend hanya menyaring tampilan, penegakan tetap di server.
type HakAkses struct {
	Menu []string `json:"menu"`
	Aksi []string `json:"aksi"`
}

// Role adalah satu peran dalam tabel roles (RBAC dinamis, migrasi
// 000006). Name adalah nilai yang disimpan di users.role (teks).
type Role struct {
	CompanyID   int64    `gorm:"column:company_id" json:"-"`
	ID          int64    `gorm:"column:id;primaryKey" json:"id"`
	Name        string   `gorm:"column:name" json:"nama"`
	Label       string   `gorm:"column:label" json:"label"`
	Scope       string   `gorm:"column:scope" json:"cakupan"` // semua_unit | unit_sendiri
	IsSystem    bool     `gorm:"column:is_system" json:"sistem"`
	SortOrder   int      `gorm:"column:sort_order" json:"urutan"`
	Permissions []string `gorm:"-" json:"izin,omitempty"`            // diisi dari role_permissions
	UserCount   int      `gorm:"-" json:"jumlah_pengguna,omitempty"` // pengisi ringkasan API peran
}

// TableName memetakan Role ke tabel roles.
func (Role) TableName() string { return "roles" }

// User adalah pengguna aplikasi. PasswordHash tidak pernah dikirim ke frontend.
//
// SaaS Fase 1: pengguna tenant memiliki CompanyID; akun Master
// platform memiliki IsMaster=true dan CompanyID nil (tidak terikat
// perusahaan mana pun).
type User struct {
	ID           int64  `gorm:"column:id;primaryKey" json:"id"`
	CompanyID    *int64 `gorm:"column:company_id" json:"company_id,omitempty"`
	IsMaster     bool   `gorm:"column:is_master" json:"-"`
	Name         string `gorm:"column:name" json:"nama"`
	Email        string `gorm:"column:email" json:"email"`
	PasswordHash string `gorm:"column:password_hash" json:"-"`
	// GoogleSub (SaaS Fase 4, migrasi 000010): pengenal subjek akun
	// Google yang tertaut — diisi saat pertama masuk lewat Google;
	// kosong untuk akun yang belum menautkan. Tidak dipaparkan.
	GoogleSub string `gorm:"column:google_sub" json:"-"`
	Role      string `gorm:"column:role" json:"peran"`
	ExtraRole string `gorm:"column:extra_role" json:"peran_tambahan,omitempty"` // peran gabungan unit kecil (M4)
	UnitID    *int64 `gorm:"column:unit_id" json:"unit_id,omitempty"`           // nil = semua unit
	UnitName  string `gorm:"column:unit_name;->" json:"unit_kerja,omitempty"`
	Active    bool   `gorm:"column:active" json:"aktif"`
	// DibuatPada: waktu pembuatan akun (migrasi 000009, SaaS Fase 3 —
	// untuk monitoring akun di panel Master). Hanya-baca dari sisi
	// GORM: sisipan tidak menulisnya, database mengisinya dari
	// nilai bawaan CURRENT_TIMESTAMP.
	DibuatPada string `gorm:"column:created_at;<-:false" json:"dibuat_pada,omitempty"`
	// RBAC dinamis (bukan kolom users — diisi UserRepo dari tabel
	// roles/role_permissions pada setiap pemuatan pengguna):
	Permissions []string  `gorm:"-" json:"-"` // izin efektif gabungan peran utama + tambahan
	RoleScope   string    `gorm:"-" json:"-"` // cakupan data peran UTAMA (semua_unit | unit_sendiri)
	HakAkses    *HakAkses `gorm:"-" json:"hak_akses,omitempty"`
	// Konteks SaaS untuk frontend (diisi AuthService saat login & /me,
	// bukan kolom users): jenis akun ("master" | "tenant"), ringkasan
	// perusahaan pemilik akun, dan status langganan efektifnya.
	JenisAkun  string             `gorm:"-" json:"jenis_akun,omitempty"`
	Perusahaan *PerusahaanRingkas `gorm:"-" json:"perusahaan,omitempty"`
	Langganan  *LanggananRingkas  `gorm:"-" json:"langganan,omitempty"`
	// Branding efektif konteks akun ini (BrandingService): tenant →
	// branding perusahaannya, Master → branding global platform.
	Branding *BrandingEfektif `gorm:"-" json:"branding,omitempty"`
}

// TableName memetakan User ke tabel users.
func (User) TableName() string { return "users" }

// Unit adalah unit kerja dalam organisasi.
type Unit struct {
	CompanyID int64  `gorm:"column:company_id" json:"-"`
	ID        int64  `gorm:"column:id;primaryKey" json:"id"`
	Name      string `gorm:"column:name" json:"nama"`
	ParentID  *int64 `gorm:"column:parent_id" json:"parent_id,omitempty"`
}

// TableName memetakan Unit ke tabel units.
func (Unit) TableName() string { return "units" }

// Category adalah kategori barang beserta kode prefiks & umur ekonomisnya.
type Category struct {
	CompanyID    int64  `gorm:"column:company_id" json:"-"`
	ID           int64  `gorm:"column:id;primaryKey" json:"id"`
	Name         string `gorm:"column:name" json:"nama"`
	CodePrefix   string `gorm:"column:code_prefix" json:"prefiks_kode"`
	EconomicLife int    `gorm:"column:economic_life" json:"umur_ekonomis_tahun"`
}

// TableName memetakan Category ke tabel categories.
func (Category) TableName() string { return "categories" }

// Location adalah lokasi penempatan: ruangan atau gudang (DTO gabungan
// untuk dropdown — bukan tabel tersendiri, disusun repository dari join).
type Location struct {
	Code   string `json:"kode"` // slug, mis. "r-keuangan" / "gudang-pusat"
	Name   string `json:"nama"`
	Type   string `json:"jenis"` // "ruangan" | "gudang"
	Detail string `json:"detail"`
	UnitID int64  `json:"unit_id"`
	Unit   string `json:"unit_kerja"`
	// Custodian adalah penanggung jawab lokasi (M4) — dari kolom
	// custodian rooms/warehouses; kosong berarti laporan mengambilnya
	// dari barang yang tercatat di lokasi itu.
	Custodian string `json:"penanggung_jawab,omitempty"`
}

// Item adalah satu aset/barang inventaris.
type Item struct {
	CompanyID        int64     `gorm:"column:company_id" json:"-"`
	ID               int64     `gorm:"column:id;primaryKey" json:"id"`
	Code             string    `gorm:"column:code" json:"kode"`
	Name             string    `gorm:"column:name" json:"nama"`
	CategoryID       int64     `gorm:"column:category_id" json:"-"`
	CategoryRel      *Category `gorm:"foreignKey:CategoryID" json:"-"` // relasi untuk Preload
	Category         string    `gorm:"-" json:"kategori"`              // diisi dari CategoryRel
	Brand            string    `gorm:"column:brand" json:"merk"`
	LocationCode     string    `gorm:"column:location_code" json:"lokasi_kode"`
	LocationName     string    `gorm:"-" json:"lokasi"`
	LocationDetail   string    `gorm:"-" json:"lokasi_detail"`
	UnitID           int64     `gorm:"column:unit_id" json:"unit_id"`
	UnitName         string    `gorm:"-" json:"unit_kerja"`
	Custodian        string    `gorm:"column:custodian" json:"penanggung_jawab"`
	Condition        string    `gorm:"column:condition_state" json:"kondisi"`
	Status           string    `gorm:"column:status" json:"status"`
	AcquisitionValue int64     `gorm:"column:acquisition_value" json:"nilai_perolehan"`
	BookValue        int64     `gorm:"-" json:"nilai_buku"`
	AcquisitionYear  int       `gorm:"column:acquisition_year" json:"tahun_perolehan"`
	Source           string    `gorm:"column:source" json:"sumber_perolehan"`
	SerialNumber     string    `gorm:"column:serial_number" json:"nomor_seri,omitempty"`
	SerialState      string    `gorm:"column:serial_state" json:"keadaan_seri"` // "ya" | "rusak" | "tidak"
	PhotoOverall     bool      `gorm:"column:photo_overall" json:"foto_keseluruhan"`
	PhotoNameplate   bool      `gorm:"column:photo_nameplate" json:"foto_nameplate"`
	InvoiceStatus    string    `gorm:"column:invoice_status" json:"status_faktur"`            // "diunggah" | "kemudian"
	WarrantyUntil    string    `gorm:"column:warranty_until" json:"garansi_sampai,omitempty"` // tanggal akhir garansi (M3)
	GRRef            string    `gorm:"column:gr_ref" json:"gr_ref,omitempty"`                 // no GR asal barang (benang merah M2)
	LabelTemp        bool      `gorm:"column:label_temp" json:"label_sementara"`
	LabelTempNote    string    `gorm:"column:label_temp_note" json:"catatan_label_sementara,omitempty"`
	CreatedAt        string    `gorm:"column:created_at;<-:false" json:"dibuat_pada"`
	UpdatedAt        string    `gorm:"column:updated_at;<-:false" json:"diubah_pada"`
}

// TableName memetakan Item ke tabel items.
func (Item) TableName() string { return "items" }

// ActivityLog adalah satu baris jejak audit (siapa, apa, kapan, kenapa).
type ActivityLog struct {
	CompanyID   int64  `gorm:"column:company_id" json:"-"`
	ID          int64  `gorm:"column:id;primaryKey" json:"id"`
	UserID      *int64 `gorm:"column:user_id" json:"user_id,omitempty"`
	UserName    string `gorm:"column:user_name" json:"pengguna"`
	Action      string `gorm:"column:action" json:"aksi"`
	Entity      string `gorm:"column:entity" json:"entitas"`
	EntityID    string `gorm:"column:entity_id" json:"entitas_id"`
	Description string `gorm:"column:description" json:"keterangan"`
	Reason      string `gorm:"column:reason" json:"alasan,omitempty"`
	Changes     string `gorm:"column:changes" json:"perubahan,omitempty"` // "field: sebelum → sesudah; ..."
	CreatedAt   string `gorm:"column:created_at;<-:false" json:"waktu"`
}

// TableName memetakan ActivityLog ke tabel activity_logs.
func (ActivityLog) TableName() string { return "activity_logs" }

// ConsumableStock adalah stok barang habis pakai di gudang (dihitung per jumlah).
type ConsumableStock struct {
	CompanyID     int64  `gorm:"column:company_id" json:"-"`
	ID            int64  `gorm:"column:id;primaryKey" json:"id"`
	Code          string `gorm:"column:code" json:"kode"`
	Name          string `gorm:"column:name" json:"nama"`
	Unit          string `gorm:"column:unit_measure" json:"satuan"`
	Qty           int    `gorm:"column:qty" json:"jumlah"`
	MinQty        int    `gorm:"column:min_qty" json:"minimum"`
	WarehouseCode string `gorm:"column:warehouse_code" json:"-"`
	Warehouse     string `gorm:"-" json:"gudang"` // nama gudang (join), fallback kode
}

// TableName memetakan ConsumableStock ke tabel consumable_stocks.
func (ConsumableStock) TableName() string { return "consumable_stocks" }

// Evidence adalah metadata satu berkas bukti yang diunggah (M2).
// Berkasnya sendiri disimpan di folder uploads/ di luar database; tabel ini
// hanya menyimpan metadata: jenis bukti, berkas, petugas, waktu, dan kode
// aset (dipakai sebagai label watermark metadata).
type Evidence struct {
	CompanyID    int64  `gorm:"column:company_id" json:"-"`
	ID           int64  `gorm:"column:id;primaryKey" json:"id"`
	RefType      string `gorm:"column:ref_type" json:"ref_tipe"` // items | goods_receipts | basts | loans
	RefID        string `gorm:"column:ref_id" json:"ref_id"`     // kode aset / no GR / no PO / no BAST
	Kind         string `gorm:"column:kind" json:"jenis"`        // foto_penerimaan, surat_jalan, foto_label, ...
	FileName     string `gorm:"column:file_name" json:"nama_berkas"`
	FilePath     string `gorm:"column:file_path" json:"path_berkas"`
	ContentType  string `gorm:"column:content_type" json:"tipe_konten"`
	SizeBytes    int64  `gorm:"column:size_bytes" json:"ukuran_byte"`
	AssetCode    string `gorm:"column:asset_code" json:"kode_aset,omitempty"`
	Note         string `gorm:"column:note" json:"catatan,omitempty"`
	UploadedByID int64  `gorm:"column:uploaded_by_id" json:"-"`
	UploadedBy   string `gorm:"column:uploaded_by_name" json:"petugas"`
	UploadedAt   string `gorm:"column:created_at;<-:false" json:"diunggah_pada"`
	WatermarkLbl string `gorm:"-" json:"watermark"` // label: KODE ASET • PETUGAS • WAKTU
}

// TableName memetakan Evidence ke tabel evidence_files.
func (Evidence) TableName() string { return "evidence_files" }

// GoodsReceipt adalah satu penerimaan barang masuk (GR) dari pembelian.
type GoodsReceipt struct {
	CompanyID       int64  `gorm:"column:company_id" json:"-"`
	ID              int64  `gorm:"column:id;primaryKey" json:"id"`
	GRNo            string `gorm:"column:gr_no" json:"no_gr"`
	PONo            string `gorm:"column:po_no" json:"no_po"`
	Sender          string `gorm:"column:sender" json:"pengirim"`
	ItemName        string `gorm:"column:item_name" json:"nama_barang"`
	Category        string `gorm:"column:category" json:"kategori"`
	Kind            string `gorm:"column:kind" json:"jenis"` // habis_pakai | aset_baru
	StockCode       string `gorm:"column:stock_code" json:"kode_stok,omitempty"`
	WarehouseCode   string `gorm:"column:warehouse_code" json:"gudang_kode"`
	QtyOrdered      int    `gorm:"column:qty_ordered" json:"jumlah_dipesan"`
	QtyReceived     int    `gorm:"column:qty_received" json:"jumlah_diterima"`
	QtyRejected     int    `gorm:"column:qty_rejected" json:"jumlah_ditolak"`
	QtyRemaining    int    `gorm:"column:qty_remaining" json:"jumlah_sisa"`
	POStatus        string `gorm:"column:po_status" json:"status_po"` // Tuntas | Belum Tuntas
	RegisteredItem  *int64 `gorm:"column:registered_item_id" json:"item_terdaftar_id,omitempty"`
	RegisteredCount int    `gorm:"column:registered_count" json:"jumlah_terdaftar"`
	Note            string `gorm:"column:note" json:"catatan,omitempty"`
	CreatedByID     int64  `gorm:"column:created_by_id" json:"-"`
	CreatedBy       string `gorm:"column:created_by_name" json:"petugas"`
	CreatedAt       string `gorm:"column:created_at;<-:false" json:"dibuat_pada"`
}

// TableName memetakan GoodsReceipt ke tabel goods_receipts.
func (GoodsReceipt) TableName() string { return "goods_receipts" }

// Bast adalah dokumen Berita Acara Serah Terima (penyerahan / mutasi /
// terbitan peminjaman). BAST peminjaman diterbitkan sistem dari modul
// Peminjaman, bukan dibuat manual dari menu BAST.
type Bast struct {
	CompanyID         int64  `gorm:"column:company_id" json:"-"`
	ID                int64  `gorm:"column:id;primaryKey" json:"id"`
	BastNo            string `gorm:"column:bast_no" json:"no_bast"`
	ItemID            int64  `gorm:"column:item_id" json:"item_id"`
	ItemCode          string `gorm:"column:item_code" json:"kode_barang"`
	Kind              string `gorm:"column:kind" json:"jenis"` // penyerahan | mutasi | peminjaman
	FromParty         string `gorm:"column:from_party" json:"dari"`
	ToParty           string `gorm:"column:to_party" json:"kepada"`
	ToLocationCode    string `gorm:"column:to_location_code" json:"lokasi_tujuan,omitempty"`
	BastDate          string `gorm:"column:bast_date" json:"tanggal"`
	Note              string `gorm:"column:note" json:"catatan,omitempty"`
	Status            string `gorm:"column:status" json:"status"`
	EvidenceCondition *int64 `gorm:"column:evidence_condition_id" json:"bukti_kondisi_id,omitempty"`
	EvidenceSerial    *int64 `gorm:"column:evidence_serial_id" json:"bukti_seri_id,omitempty"`
	CreatedByID       int64  `gorm:"column:created_by_id" json:"-"`
	CreatedBy         string `gorm:"column:created_by_name" json:"petugas"`
	CreatedAt         string `gorm:"column:created_at;<-:false" json:"dibuat_pada"`
}

// TableName memetakan Bast ke tabel basts.
func (Bast) TableName() string { return "basts" }

// Loan adalah satu pengajuan & transaksi peminjaman barang.
type Loan struct {
	CompanyID        int64  `gorm:"column:company_id" json:"-"`
	ID               int64  `gorm:"column:id;primaryKey" json:"id"`
	LoanNo           string `gorm:"column:loan_no" json:"no_peminjaman"`
	ItemID           int64  `gorm:"column:item_id" json:"item_id"`
	ItemCode         string `gorm:"column:item_code" json:"kode_barang"`
	Borrower         string `gorm:"column:borrower" json:"peminjam"`
	BorrowerUnit     string `gorm:"column:borrower_unit" json:"unit_peminjam"`
	DueDate          string `gorm:"column:due_date" json:"tanggal_kembali"`
	Purpose          string `gorm:"column:purpose" json:"keperluan,omitempty"`
	Status           string `gorm:"column:status" json:"status"`                      // Menunggu Persetujuan | Disetujui | Ditolak | Dipinjam | Kembali
	ApprovalID       *int64 `gorm:"column:approval_id" json:"pengajuan_id,omitempty"` // pengajuan generik M3
	ApprovedBy       string `gorm:"column:approved_by" json:"disetujui_oleh,omitempty"`
	BastNo           string `gorm:"column:bast_no" json:"no_bast,omitempty"`
	CheckoutEvidence *int64 `gorm:"column:checkout_evidence_id" json:"bukti_keluar_id,omitempty"`
	ReturnEvidence   *int64 `gorm:"column:return_evidence_id" json:"bukti_masuk_id,omitempty"`
	CheckoutAt       string `gorm:"column:checkout_at" json:"keluar_pada,omitempty"`
	ReturnedAt       string `gorm:"column:returned_at" json:"kembali_pada,omitempty"`
	LateDays         int    `gorm:"column:late_days" json:"hari_terlambat"`
	CreatedByID      int64  `gorm:"column:created_by_id" json:"-"`
	CreatedBy        string `gorm:"column:created_by_name" json:"diajukan_oleh"`
	CreatedAt        string `gorm:"column:created_at;<-:false" json:"dibuat_pada"`
}

// TableName memetakan Loan ke tabel loans.
func (Loan) TableName() string { return "loans" }

// Vendor adalah penyedia jasa perawatan/servis dari Data Master.
type Vendor struct {
	CompanyID int64  `gorm:"column:company_id" json:"-"`
	ID        int64  `gorm:"column:id;primaryKey" json:"id"`
	Name      string `gorm:"column:name" json:"nama"`
	Service   string `gorm:"column:service" json:"layanan"`
	Contact   string `gorm:"column:contact" json:"kontak"`
}

// TableName memetakan Vendor ke tabel vendors.
func (Vendor) TableName() string { return "vendors" }

// ---------- Milestone 3: persetujuan, mutasi, penghapusan, perawatan ----------

// Approval adalah satu pengajuan persetujuan GENERIK (dipakai peminjaman,
// mutasi/migrasi, penghapusan, dan serah terima). Mesin jenjangnya hidup
// di service (ApprovalEngine); tabel ini hanya menyimpan keadaan.
type Approval struct {
	CompanyID     int64            `gorm:"column:company_id" json:"-"`
	ID            int64            `gorm:"column:id;primaryKey" json:"id"`
	ApprovalNo    string           `gorm:"column:approval_no" json:"no_pengajuan"`
	Kind          string           `gorm:"column:kind" json:"jenis"` // Peminjaman | Mutasi | Penghapusan | Serah Terima
	RefType       string           `gorm:"column:ref_type" json:"ref_tipe"`
	RefID         int64            `gorm:"column:ref_id" json:"ref_id"`
	Title         string           `gorm:"column:title" json:"judul"`
	ApplicantID   int64            `gorm:"column:applicant_id" json:"-"`
	Applicant     string           `gorm:"column:applicant_name" json:"pemohon"`
	ApplicantUnit *int64           `gorm:"column:applicant_unit_id" json:"unit_pemohon,omitempty"`
	TotalValue    int64            `gorm:"column:total_value" json:"nilai_total"`
	Stage         int              `gorm:"column:stage" json:"jenjang"`
	StagesTotal   int              `gorm:"column:stages_total" json:"jenjang_total"`
	CurrentRole   string           `gorm:"column:current_role" json:"jenjang_peran"`
	Status        string           `gorm:"column:status" json:"status"` // Menunggu | Disetujui | Ditolak
	RejectReason  string           `gorm:"column:reject_reason" json:"alasan_penolakan,omitempty"`
	LastDecidedBy string           `gorm:"column:last_decided_by" json:"keputusan_terakhir_oleh,omitempty"`
	LastDecidedAt string           `gorm:"column:last_decided_at" json:"keputusan_terakhir_pada,omitempty"`
	CreatedAt     string           `gorm:"column:created_at;<-:false" json:"dibuat_pada"`
	Actions       []ApprovalAction `gorm:"-" json:"riwayat_keputusan,omitempty"`
}

// TableName memetakan Approval ke tabel approvals.
func (Approval) TableName() string { return "approvals" }

// ApprovalAction adalah satu keputusan pada satu jenjang (jejak per langkah).
type ApprovalAction struct {
	CompanyID  int64  `gorm:"column:company_id" json:"-"`
	ID         int64  `gorm:"column:id;primaryKey" json:"id"`
	ApprovalID int64  `gorm:"column:approval_id" json:"pengajuan_id"`
	Stage      int    `gorm:"column:stage" json:"jenjang"`
	ActorID    int64  `gorm:"column:actor_id" json:"-"`
	Actor      string `gorm:"column:actor_name" json:"oleh"`
	ActorRole  string `gorm:"column:actor_role" json:"peran"`
	Decision   string `gorm:"column:decision" json:"keputusan"` // Disetujui | Ditolak
	Note       string `gorm:"column:note" json:"catatan,omitempty"`
	CreatedAt  string `gorm:"column:created_at;<-:false" json:"dibuat_pada"`
}

// TableName memetakan ApprovalAction ke tabel approval_actions.
func (ApprovalAction) TableName() string { return "approval_actions" }

// Mutation adalah satu batch mutasi/migrasi massal (banyak barang,
// satu lokasi tujuan) yang wajib disetujui sebelum dieksekusi.
type Mutation struct {
	CompanyID    int64          `gorm:"column:company_id" json:"-"`
	ID           int64          `gorm:"column:id;primaryKey" json:"id"`
	MutationNo   string         `gorm:"column:mutation_no" json:"no_mutasi"`
	Title        string         `gorm:"column:title" json:"judul"`
	ToLocation   string         `gorm:"column:to_location_code" json:"lokasi_tujuan_kode"`
	ToLocName    string         `gorm:"-" json:"lokasi_tujuan"`
	ScheduleDate string         `gorm:"column:schedule_date" json:"jadwal"`
	Note         string         `gorm:"column:note" json:"catatan,omitempty"`
	Status       string         `gorm:"column:status" json:"status"` // Menunggu Persetujuan | Disetujui | Ditolak | Dieksekusi
	ApprovalID   *int64         `gorm:"column:approval_id" json:"pengajuan_id,omitempty"`
	BastNo       string         `gorm:"column:bast_no" json:"no_ba_mutasi,omitempty"`
	ExecutedAt   string         `gorm:"column:executed_at" json:"dieksekusi_pada,omitempty"`
	TotalValue   int64          `gorm:"column:total_value" json:"nilai_total"`
	CreatedByID  int64          `gorm:"column:created_by_id" json:"-"`
	CreatedBy    string         `gorm:"column:created_by_name" json:"petugas"`
	CreatedAt    string         `gorm:"column:created_at;<-:false" json:"dibuat_pada"`
	Items        []MutationItem `gorm:"-" json:"barang,omitempty"`
}

// TableName memetakan Mutation ke tabel mutations.
func (Mutation) TableName() string { return "mutations" }

// MutationItem adalah satu baris barang di dalam batch mutasi.
type MutationItem struct {
	CompanyID    int64  `gorm:"column:company_id" json:"-"`
	ID           int64  `gorm:"column:id;primaryKey" json:"id"`
	MutationID   int64  `gorm:"column:mutation_id" json:"mutasi_id"`
	ItemID       int64  `gorm:"column:item_id" json:"item_id"`
	ItemCode     string `gorm:"column:item_code" json:"kode_barang"`
	ItemName     string `gorm:"-" json:"nama_barang"`
	FromLocation string `gorm:"column:from_location_code" json:"lokasi_asal_kode"`
	ToLocation   string `gorm:"column:to_location_code" json:"lokasi_tujuan_kode"`
	EvidenceID   *int64 `gorm:"column:evidence_id" json:"bukti_verifikasi_id,omitempty"`
}

// TableName memetakan MutationItem ke tabel mutation_items.
func (MutationItem) TableName() string { return "mutation_items" }

// Disposal adalah satu usulan penghapusan aset beserta BA-nya.
type Disposal struct {
	CompanyID       int64  `gorm:"column:company_id" json:"-"`
	ID              int64  `gorm:"column:id;primaryKey" json:"id"`
	DisposalNo      string `gorm:"column:disposal_no" json:"no_usulan"`
	ItemID          int64  `gorm:"column:item_id" json:"item_id"`
	ItemCode        string `gorm:"column:item_code" json:"kode_barang"`
	ItemName        string `gorm:"-" json:"nama_barang,omitempty"`
	Reason          string `gorm:"column:reason" json:"alasan"`
	Note            string `gorm:"column:note" json:"keterangan,omitempty"`
	BookValue       int64  `gorm:"column:book_value" json:"nilai_buku"`
	Status          string `gorm:"column:status" json:"status"` // Menunggu Persetujuan | Ditolak | BA Terbit
	ApprovalID      *int64 `gorm:"column:approval_id" json:"pengajuan_id,omitempty"`
	BANo            string `gorm:"column:ba_no" json:"no_ba_penghapusan,omitempty"`
	EvidenceLast    *int64 `gorm:"column:evidence_last_id" json:"bukti_kondisi_terakhir_id,omitempty"`
	EvidenceDestroy *int64 `gorm:"column:evidence_destruction_id" json:"bukti_pemusnahan_id,omitempty"`
	CreatedByID     int64  `gorm:"column:created_by_id" json:"-"`
	CreatedBy       string `gorm:"column:created_by_name" json:"petugas"`
	CreatedAt       string `gorm:"column:created_at;<-:false" json:"dibuat_pada"`
}

// TableName memetakan Disposal ke tabel disposals.
func (Disposal) TableName() string { return "disposals" }

// MaintenanceTicket adalah satu tiket perawatan/servis sebuah aset.
type MaintenanceTicket struct {
	CompanyID       int64  `gorm:"column:company_id" json:"-"`
	ID              int64  `gorm:"column:id;primaryKey" json:"id"`
	TicketNo        string `gorm:"column:ticket_no" json:"no_tiket"`
	ItemID          int64  `gorm:"column:item_id" json:"item_id"`
	ItemCode        string `gorm:"column:item_code" json:"kode_barang"`
	ItemName        string `gorm:"-" json:"nama_barang,omitempty"`
	Kind            string `gorm:"column:kind" json:"jenis"` // servis_berkala | kalibrasi | perbaikan
	VendorID        *int64 `gorm:"column:vendor_id" json:"vendor_id,omitempty"`
	VendorName      string `gorm:"column:vendor_name" json:"vendor"`
	Description     string `gorm:"column:description" json:"deskripsi,omitempty"`
	ScheduleDate    string `gorm:"column:schedule_date" json:"jadwal"`
	Status          string `gorm:"column:status" json:"status"` // Dalam Perbaikan | Selesai
	Cost            int64  `gorm:"column:cost" json:"biaya"`
	StatusBefore    string `gorm:"column:item_status_before" json:"-"`
	EvidenceBefore  *int64 `gorm:"column:evidence_before_id" json:"bukti_sebelum_id,omitempty"`
	EvidenceAfter   *int64 `gorm:"column:evidence_after_id" json:"bukti_sesudah_id,omitempty"`
	InvoiceEvidence *int64 `gorm:"column:invoice_evidence_id" json:"bukti_invoice_id,omitempty"`
	CertEvidence    *int64 `gorm:"column:cert_evidence_id" json:"bukti_sertifikat_id,omitempty"`
	StartedAt       string `gorm:"column:started_at" json:"dimulai_pada,omitempty"`
	ClosedAt        string `gorm:"column:closed_at" json:"ditutup_pada,omitempty"`
	CreatedByID     int64  `gorm:"column:created_by_id" json:"-"`
	CreatedBy       string `gorm:"column:created_by_name" json:"petugas"`
	CreatedAt       string `gorm:"column:created_at;<-:false" json:"dibuat_pada"`
}

// TableName memetakan MaintenanceTicket ke tabel maintenance_tickets.
func (MaintenanceTicket) TableName() string { return "maintenance_tickets" }

// WarrantyAlert adalah satu aset yang garansinya habis / mendekati habis.
type WarrantyAlert struct {
	ItemID   int64  `json:"item_id"`
	ItemCode string `json:"kode_barang"`
	ItemName string `json:"nama_barang"`
	Until    string `json:"garansi_sampai"`
	DaysLeft int    `json:"sisa_hari"`
	Bucket   string `json:"kelompok"` // Habis | "<ambang> hari" dari pengaturan garansi.ambang_hari
}

// MaintenanceCost adalah ringkasan biaya perawatan per barang.
type MaintenanceCost struct {
	ItemID    int64  `json:"item_id"`
	ItemCode  string `json:"kode_barang"`
	ItemName  string `json:"nama_barang"`
	TicketCnt int    `json:"jumlah_tiket"`
	TotalCost int64  `json:"total_biaya"`
}

// CategoryAggregate adalah agregat dashboard per kategori.
type CategoryAggregate struct {
	Category         string `json:"kategori"`
	Count            int    `json:"jumlah"`
	AcquisitionValue int64  `json:"nilai_perolehan"`
	BookValue        int64  `json:"nilai_buku"`
}

// Dashboard adalah agregat yang dihitung dari data inventaris (bukan angka statis).
type Dashboard struct {
	TotalItems        int                 `json:"total_aset"`
	TotalAcquisition  int64               `json:"total_nilai_perolehan"`
	TotalBook         int64               `json:"total_nilai_buku"`
	TotalDepreciation int64               `json:"akumulasi_penyusutan"`
	TotalLocations    int                 `json:"total_lokasi"`
	ByCategory        []CategoryAggregate `json:"per_kategori"`
	ByCondition       map[string]int      `json:"per_kondisi"`
	ByStatus          map[string]int      `json:"per_status"`
	AttentionCount    int                 `json:"perlu_perhatian_jumlah"`
	AttentionItems    []Item              `json:"perlu_perhatian"`
	LowStocks         []ConsumableStock   `json:"stok_menipis"`
}
