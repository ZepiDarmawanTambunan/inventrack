package models

// Setting adalah satu baris pengaturan dinamis (Paket Dinamis, M5+).
//
// Tabel settings hanya menyimpan nilai yang SUDAH diubah Super Admin
// lewat aplikasi. Nilai bawaan (default) hidup di registri kode
// SettingsService — service menggabungkan keduanya saat membaca, jadi
// database yang baru dimigrasi tetap berperilaku persis seperti
// perilaku hardcoded sebelumnya tanpa perlu baris awal apa pun.
type Setting struct {
	CompanyID   int64  `gorm:"column:company_id" json:"-"`
	ID          int64  `gorm:"column:id;primaryKey" json:"id"`
	Key         string `gorm:"column:setting_key" json:"kunci"`
	Value       string `gorm:"column:setting_value" json:"nilai"`
	Type        string `gorm:"column:value_type" json:"tipe"`
	Description string `gorm:"column:description" json:"keterangan"`
	UpdatedBy   string `gorm:"column:updated_by" json:"diubah_oleh,omitempty"`
	UpdatedAt   string `gorm:"column:updated_at;<-:false" json:"diubah_pada,omitempty"`
}

// TableName memetakan Setting ke tabel settings.
func (Setting) TableName() string { return "settings" }
