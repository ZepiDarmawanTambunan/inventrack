package models

// Model tiket pengaduan (SaaS Fase 4, migrasi 000010): saluran resmi
// perusahaan (tenant) mengadu ke Master platform, dengan utas pesan
// dua arah dan kemajuan yang terlihat (status + progres persen).
//
// Berbeda dari tabel tenant biasa, tickets dibaca DARI DUA SISI:
// tenant hanya baris perusahaannya sendiri (company_id pada baris
// adalah penegaknya), Master membaca semuanya. ticket_messages anak
// tickets — selalu diakses lewat tiket induknya, mengikuti pola
// anak-via-induk Fase 1.

// Status tiket pengaduan (nilai tersimpan; label tampilan di
// service/frontend): baru | diproses | menunggu | selesai | ditutup.
const (
	TiketBaru     = "baru"
	TiketDiproses = "diproses"
	TiketMenunggu = "menunggu"
	TiketSelesai  = "selesai"
	TiketDitutup  = "ditutup"
)

// Sisi pengirim pesan tiket: owner (perusahaan), master (platform),
// sistem (catatan otomatis perubahan kemajuan — pengirim_id NULL).
const (
	SisiOwner  = "owner"
	SisiMaster = "master"
	SisiSistem = "sistem"
)

// Ticket adalah satu tiket pengaduan perusahaan ke Master.
type Ticket struct {
	ID             int64  `gorm:"column:id;primaryKey" json:"id"`
	CompanyID      int64  `gorm:"column:company_id" json:"company_id"`
	DibuatOleh     int64  `gorm:"column:dibuat_oleh" json:"dibuat_oleh"`
	Kategori       string `gorm:"column:kategori" json:"kategori"`
	Prioritas      string `gorm:"column:prioritas" json:"prioritas"` // Rendah | Sedang | Tinggi
	Judul          string `gorm:"column:judul" json:"judul"`
	Status         string `gorm:"column:status" json:"status"`   // baru | diproses | menunggu | selesai | ditutup
	Progres        int    `gorm:"column:progres" json:"progres"` // 0..100
	DibuatPada     string `gorm:"column:dibuat_pada;<-:false" json:"dibuat_pada"`
	DiperbaruiPada string `gorm:"column:diperbarui_pada;<-:false" json:"diperbarui_pada"`
	DitutupPada    string `gorm:"column:ditutup_pada" json:"ditutup_pada,omitempty"`
	// Kolom tampilan dari JOIN (bukan kolom tickets): nama pembuat
	// & nama perusahaan — diisi query daftar/detail.
	NamaPembuat    string `gorm:"column:nama_pembuat;->" json:"nama_pembuat,omitempty"`
	NamaPerusahaan string `gorm:"column:nama_perusahaan;->" json:"nama_perusahaan,omitempty"`
}

// TableName memetakan Ticket ke tabel tickets.
func (Ticket) TableName() string { return "tickets" }

// TicketMessage adalah satu pesan dalam utas tiket. PengirimID
// NULL khusus pesan sistem (catatan kemajuan otomatis).
type TicketMessage struct {
	ID           int64  `gorm:"column:id;primaryKey" json:"id"`
	TicketID     int64  `gorm:"column:ticket_id" json:"ticket_id"`
	PengirimID   *int64 `gorm:"column:pengirim_id" json:"pengirim_id,omitempty"`
	Sisi         string `gorm:"column:sisi" json:"sisi"` // owner | master | sistem
	Isi          string `gorm:"column:isi" json:"isi"`
	DibuatPada   string `gorm:"column:dibuat_pada;<-:false" json:"dibuat_pada"`
	NamaPengirim string `gorm:"column:nama_pengirim;->" json:"nama_pengirim,omitempty"`
}

// TableName memetakan TicketMessage ke tabel ticket_messages.
func (TicketMessage) TableName() string { return "ticket_messages" }
