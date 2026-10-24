package repository

import (
	"inventrack/backend/internal/models"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// SettingRepo adalah SATU-SATUNYA akses GORM ke tabel settings.
// Baris hanya lahir/berubah saat Super Admin menyimpan pengaturan —
// pembacaan nilai efektif (baris vs bawaan registri) adalah urusan
// SettingsService, bukan repository.
type SettingRepo struct{ DB *gorm.DB }

// All mengembalikan semua baris pengaturan yang tersimpan.
func (r *SettingRepo) All() ([]models.Setting, error) {
	out := []models.Setting{}
	err := r.DB.Order("setting_key ASC").Find(&out).Error
	return out, err
}

// Find mencari satu baris berdasarkan kunci (nil bila belum pernah diubah).
func (r *SettingRepo) Find(key string) (*models.Setting, error) {
	var s models.Setting
	err := r.DB.Where("setting_key = ?", key).First(&s).Error
	if err == gorm.ErrRecordNotFound {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &s, nil
}

// Upsert menyimpan nilai satu kunci (insert atau update pada konflik
// kunci unik), sekaligus mencatat tipe, keterangan, dan pengubahnya.
func (r *SettingRepo) Upsert(s *models.Setting) error {
	return r.DB.Clauses(clause.OnConflict{
		Columns:   []clause.Column{{Name: "setting_key"}},
		DoUpdates: clause.AssignmentColumns([]string{"setting_value", "value_type", "description", "updated_by"}),
	}).Create(s).Error
}
