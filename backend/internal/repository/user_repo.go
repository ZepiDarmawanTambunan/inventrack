// Package repository adalah satu-satunya lapisan yang berbicara ke
// database — sejak refaktor M2 lewat GORM. Service tidak pernah menulis
// query; handler tidak pernah menyentuh DB.
package repository

import (
	"errors"

	"gorm.io/gorm"

	"inventrack/backend/internal/models"
)

// UserRepo mengakses tabel users & units.
type UserRepo struct{ DB *gorm.DB }

// userQuery menyusun query pengguna + nama unitnya (LEFT JOIN units,
// dibaca sekali jalan — bukan query per baris).
func (r *UserRepo) userQuery() *gorm.DB {
	return r.DB.Table("users").
		Select("users.id, users.name, users.email, users.password_hash, users.role, users.extra_role, users.unit_id, units.name AS unit_name, users.active").
		Joins("LEFT JOIN units ON units.id = users.unit_id")
}

// FindByEmail mencari pengguna berdasarkan email (untuk login).
func (r *UserRepo) FindByEmail(email string) (*models.User, error) {
	var u models.User
	err := r.userQuery().Where("users.email = ?", email).Take(&u).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, nil
	}
	return &u, err
}

// FindByID mencari pengguna berdasarkan ID (untuk /me).
func (r *UserRepo) FindByID(id int64) (*models.User, error) {
	var u models.User
	err := r.userQuery().Where("users.id = ?", id).Take(&u).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, nil
	}
	return &u, err
}

// ListUnits mengembalikan semua unit kerja (untuk filter & form).
func (r *UserRepo) ListUnits() ([]models.Unit, error) {
	out := []models.Unit{}
	err := r.DB.Order("name").Find(&out).Error
	return out, err
}

// UnitName mengembalikan nama unit dari ID-nya.
func (r *UserRepo) UnitName(id int64) (string, error) {
	var name string
	err := r.DB.Model(&models.Unit{}).Where("id = ?", id).Pluck("name", &name).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return "", nil
	}
	return name, err
}
