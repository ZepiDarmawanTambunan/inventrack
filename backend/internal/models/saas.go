package models

// Model SaaS (Fase 1, migrasi 000007): perusahaan penyewa (tenant),
// paket langganan, langganan berjalan, pembayaran, dan pengaturan
// platform. Tabel-tabel ini TIDAK memiliki company_id sebagai filter
// tenant — companies adalah akarnya, dan tabel platform (plans,
// platform_settings) memang lintas perusahaan (hanya Master).

// Company adalah satu perusahaan penyewa InvenTrack.
type Company struct {
	ID         int64  `gorm:"column:id;primaryKey" json:"id"`
	Nama       string `gorm:"column:nama" json:"nama"`
	Status     string `gorm:"column:status" json:"status"` // aktif | suspend
	DibuatPada string `gorm:"column:dibuat_pada;<-:false" json:"dibuat_pada"`
}

// TableName memetakan Company ke tabel companies.
func (Company) TableName() string { return "companies" }

// Plan adalah satu paket langganan yang dijual platform (dikelola
// Master di fase berikutnya; fase ini dibaca halaman Langganan).
type Plan struct {
	ID          int64  `gorm:"column:id;primaryKey" json:"id"`
	Nama        string `gorm:"column:nama" json:"nama"`
	DurasiBulan int    `gorm:"column:durasi_bulan" json:"durasi_bulan"`
	Harga       int64  `gorm:"column:harga" json:"harga"`
	Keterangan  string `gorm:"column:keterangan" json:"keterangan,omitempty"`
	Aktif       bool   `gorm:"column:aktif" json:"aktif"`
	Urutan      int    `gorm:"column:urutan" json:"urutan"`
	DibuatPada  string `gorm:"column:dibuat_pada;<-:false" json:"dibuat_pada,omitempty"`
}

// TableName memetakan Plan ke tabel plans.
func (Plan) TableName() string { return "plans" }

// Subscription adalah satu periode langganan sebuah perusahaan.
// Jenis: trial | berbayar | manual. Status baris: aktif (sedang
// menjadi acuan) | selesai (sudah digantikan/berakhir masa acuan).
// Status EFEKTIF (trial/aktif/kedaluwarsa/suspend) dihitung service
// dari baris acuan terakhir + companies.status — lihat SaasService.
type Subscription struct {
	ID        int64  `gorm:"column:id;primaryKey" json:"id"`
	CompanyID int64  `gorm:"column:company_id" json:"company_id"`
	PlanID    *int64 `gorm:"column:plan_id" json:"plan_id,omitempty"`
	// PaymentID menunjuk payments yang membiayai periode ini
	// (Fase 2, migrasi 000008) — kosong untuk trial & manual.
	PaymentID *int64 `gorm:"column:payment_id" json:"payment_id,omitempty"`
	Jenis     string `gorm:"column:jenis" json:"jenis"`
	Status    string `gorm:"column:status" json:"status"`
	Mulai     string `gorm:"column:mulai" json:"mulai"`
	Berakhir  string `gorm:"column:berakhir" json:"berakhir"`
	Dibuat    string `gorm:"column:dibuat_pada;<-:false" json:"dibuat_pada,omitempty"`
}

// TableName memetakan Subscription ke tabel subscriptions.
func (Subscription) TableName() string { return "subscriptions" }

// Payment adalah satu transaksi pembayaran langganan Midtrans
// (Fase 2): dibuat saat checkout (status menunggu), dilunasi oleh
// webhook bertanda tangan. Status: menunggu | lunas | gagal |
// kedaluwarsa. SnapToken & Payload tidak dipaparkan ke klien
// (token Snap hanya dibalas sekali pada respons checkout).
type Payment struct {
	ID          int64  `gorm:"column:id;primaryKey" json:"id"`
	CompanyID   int64  `gorm:"column:company_id" json:"company_id"`
	PlanID      *int64 `gorm:"column:plan_id" json:"plan_id,omitempty"`
	OrderID     string `gorm:"column:order_id" json:"order_id"`
	Jumlah      int64  `gorm:"column:jumlah" json:"jumlah"`
	Status      string `gorm:"column:status" json:"status"` // menunggu | lunas | gagal | kedaluwarsa
	SnapToken   string `gorm:"column:snap_token" json:"-"`
	RedirectURL string `gorm:"column:redirect_url" json:"-"` // URL halaman bayar Snap (migrasi 000008)
	Payload     string `gorm:"column:payload" json:"-"`
	PaidAt      string `gorm:"column:paid_at" json:"paid_at,omitempty"`
	Dibuat      string `gorm:"column:dibuat_pada;<-:false" json:"dibuat_pada,omitempty"`
}

// TableName memetakan Payment ke tabel payments.
func (Payment) TableName() string { return "payments" }

// PlatformSetting adalah pengaturan level platform (hanya Master):
// nilai sensitif (token Midtrans, kredensial Google) disimpan
// TERENKRIPSI — pengisian & pembacaannya di fase panel Master.
type PlatformSetting struct {
	Kunci            string `gorm:"column:kunci;primaryKey" json:"kunci"`
	NilaiTerenkripsi string `gorm:"column:nilai_terenkripsi" json:"-"`
	Diperbarui       string `gorm:"column:diperbarui;<-:false" json:"diperbarui,omitempty"`
}

// TableName memetakan PlatformSetting ke tabel platform_settings.
func (PlatformSetting) TableName() string { return "platform_settings" }

// PerusahaanRingkas adalah ringkasan perusahaan pemilik akun untuk
// disematkan pada respons login & /auth/me.
type PerusahaanRingkas struct {
	ID   int64  `json:"id"`
	Nama string `json:"nama"`
}

// LanggananRingkas adalah status langganan efektif sebuah perusahaan
// untuk frontend: lencana di sidebar & gerbang layar kunci.
type LanggananRingkas struct {
	StatusEfektif string `json:"status_efektif"`  // trial | aktif | kedaluwarsa | suspend
	Jenis         string `json:"jenis,omitempty"` // trial | berbayar | manual
	Berakhir      string `json:"berakhir,omitempty"`
	SisaHari      int    `json:"sisa_hari"`
}

// BrandingEfektif adalah branding UI yang berlaku efektif untuk
// konteks pemanggil — hasil resolusi tiga lapis (perusahaan →
// global Master → bawaan kode) oleh BrandingService. Disematkan
// pada /auth/me (semua akun perusahaan melihat branding
// perusahaannya; Master melihat branding global) dan pada
// public-config (konteks pra-login: lapisan global saja).
// LogoURL/FaviconURL hanya terisi bila berkas efektif ada.
type BrandingEfektif struct {
	Judul         string `json:"judul"`
	WarnaPrimer   string `json:"warna_primer"`
	WarnaSekunder string `json:"warna_sekunder"`
	LogoAda       bool   `json:"logo_ada"`
	FaviconAda    bool   `json:"favicon_ada"`
	LogoURL       string `json:"logo_url,omitempty"`
	FaviconURL    string `json:"favicon_url,omitempty"`
}

// CompanyIDValue mengembalikan company_id pengguna sebagai nilai
// (0 untuk akun Master / tanpa perusahaan).
func (u *User) CompanyIDValue() int64 {
	if u == nil || u.CompanyID == nil {
		return 0
	}
	return *u.CompanyID
}
