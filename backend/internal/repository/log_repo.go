package repository

import (
	"gorm.io/gorm"

	"inventrack/backend/internal/models"
)

// LogRepo mengakses tabel activity_logs — fondasi audit trail InvenTrack.
// Baris log hanya ditambah (append-only); tidak ada operasi ubah/hapus.
type LogRepo struct{ DB *gorm.DB }

// Insert menambahkan satu baris log aktivitas.
func (r *LogRepo) Insert(l models.ActivityLog) error {
	return r.DB.Create(&l).Error
}

// List mengembalikan log milik satu tenant, terbaru lebih dulu
// (maks. limit baris).
func (r *LogRepo) List(companyID int64, limit int) ([]models.ActivityLog, error) {
	if limit <= 0 || limit > 500 {
		limit = 100
	}
	out := []models.ActivityLog{}
	err := r.DB.Where("company_id = ?", companyID).Order("id DESC").Limit(limit).Find(&out).Error
	return out, err
}

// ListHalaman adalah varian terpaginasi dari List (S36): COUNT
// ter-scope perusahaan + LIMIT/OFFSET, urutan sama (id DESC).
func (r *LogRepo) ListHalaman(companyID int64, limit, offset int) ([]models.ActivityLog, int64, error) {
	var total int64
	if err := r.DB.Model(&models.ActivityLog{}).Where("company_id = ?", companyID).Count(&total).Error; err != nil {
		return nil, 0, err
	}
	out := []models.ActivityLog{}
	err := r.DB.Where("company_id = ?", companyID).Order("id DESC").Limit(limit).Offset(offset).Find(&out).Error
	return out, total, err
}
