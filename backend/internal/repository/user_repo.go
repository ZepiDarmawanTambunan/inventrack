// Package repository adalah satu-satunya lapisan yang berbicara ke
// database — sejak refaktor M2 lewat GORM. Service tidak pernah menulis
// query; handler tidak pernah menyentuh DB.
package repository

import (
	"errors"

	"gorm.io/gorm"

	"inventrack/backend/internal/models"
	"inventrack/backend/internal/rbac"
)

// rbacUnion & rbacScope adalah jembatan ke matriks bawaan paket rbac
// (jalan pintas aman bila tabel roles belum terisi).
func rbacUnion(roles ...string) []string { return rbac.Union(roles...) }
func rbacScope(role string) (string, bool) {
	s, ok := rbac.BuiltinScope[role]
	return s, ok
}

// UserRepo mengakses tabel users & units.
type UserRepo struct {
	DB *gorm.DB
	// Roles (RBAC dinamis, opsional): bila terisi, setiap pengguna yang
	// dimuat diperkaya izin efektif + cakupan dari tabel roles —
	// AuthChecked memuat ulang pengguna di SETIAP request, jadi
	// perubahan matriks peran langsung berlaku tanpa login ulang.
	Roles *RoleRepo
}

// enrich mengisi Permissions, RoleScope, dan HakAkses pengguna dari
// tabel roles (peran utama + tambahan digabung). Kesalahan di sini
// tidak menggagalkan pemuatan pengguna: izin jatuh ke matriks bawaan.
func (r *UserRepo) enrich(u *models.User) {
	if u == nil {
		return
	}
	if r.Roles != nil {
		if perms, err := r.Roles.PermissionsFor(u.Role, u.ExtraRole); err == nil {
			u.Permissions = perms
		}
		if scope, err := r.Roles.ScopeOf(u.Role); err == nil {
			u.RoleScope = scope
		}
	}
	if u.Permissions == nil {
		u.Permissions = rbacUnion(u.Role, u.ExtraRole)
	}
	if u.RoleScope == "" {
		u.RoleScope = "semua_unit"
		if s, ok := rbacScope(u.Role); ok {
			u.RoleScope = s
		}
	}
	menu, aksi := rbac.HakAkses(u.Permissions)
	u.HakAkses = &models.HakAkses{Menu: menu, Aksi: aksi}
}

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
	if err == nil {
		r.enrich(&u)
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
	if err == nil {
		r.enrich(&u)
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
