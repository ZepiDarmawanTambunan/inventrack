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

// List mengembalikan log terbaru lebih dulu (maks. limit baris).
func (r *LogRepo) List(limit int) ([]models.ActivityLog, error) {
	if limit <= 0 || limit > 500 {
		limit = 100
	}
	out := []models.ActivityLog{}
	err := r.DB.Order("id DESC").Limit(limit).Find(&out).Error
	return out, err
}
