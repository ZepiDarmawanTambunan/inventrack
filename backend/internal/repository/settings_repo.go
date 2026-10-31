package repository

import (
	"inventrack/backend/internal/models"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// SettingRepo adalah SATU-SATUNYA akses GORM ke tabel settings.
// Baris hanya lahir/berubah saat Owner menyimpan pengaturan —
// pembacaan nilai efektif (baris vs bawaan registri) adalah urusan
// SettingsService, bukan repository.
//
// SaaS Fase 1: settings adalah milik TENANT — kunci uniknya adalah
// (company_id, setting_key) dan semua akses disaring company_id.
type SettingRepo struct{ DB *gorm.DB }

// All mengembalikan semua baris pengaturan tersimpan milik tenant.
func (r *SettingRepo) All(companyID int64) ([]models.Setting, error) {
	out := []models.Setting{}
	err := r.DB.Where("company_id = ?", companyID).Order("setting_key ASC").Find(&out).Error
	return out, err
}

// Find mencari satu baris milik tenant berdasarkan kunci
// (nil bila belum pernah diubah).
func (r *SettingRepo) Find(companyID int64, key string) (*models.Setting, error) {
	var s models.Setting
	err := r.DB.Where("company_id = ? AND setting_key = ?", companyID, key).First(&s).Error
	if err == gorm.ErrRecordNotFound {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &s, nil
}

// Delete membuang satu baris pengaturan milik tenant (kunci yang
// tidak ada diabaikan) — dipakai branding untuk "kembalikan ke
// warisan": tanpa baris, nilai efektif turun ke lapis berikutnya.
func (r *SettingRepo) Delete(companyID int64, key string) error {
	return r.DB.Delete(&models.Setting{}, "company_id = ? AND setting_key = ?", companyID, key).Error
}

// Upsert menyimpan nilai satu kunci milik tenant (insert atau update
// pada konflik (company_id, setting_key)), sekaligus mencatat tipe,
// keterangan, dan pengubahnya.
func (r *SettingRepo) Upsert(s *models.Setting) error {
	return r.DB.Clauses(clause.OnConflict{
		Columns:   []clause.Column{{Name: "company_id"}, {Name: "setting_key"}},
		DoUpdates: clause.AssignmentColumns([]string{"setting_value", "value_type", "description", "updated_by"}),
	}).Create(s).Error
}
