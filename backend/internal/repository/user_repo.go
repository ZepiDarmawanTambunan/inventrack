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
// tabel roles TENANT-nya (peran utama + tambahan digabung). Kesalahan
// di sini tidak menggagalkan pemuatan pengguna: izin jatuh ke matriks
// bawaan. Akun Master tidak memiliki izin tenant sama sekali (daftar
// kosong tegas — bukan matriks bawaan peran mana pun).
func (r *UserRepo) enrich(u *models.User) {
	if u == nil {
		return
	}
	if u.IsMaster {
		u.Permissions = []string{}
		u.RoleScope = ""
		menu, aksi := rbac.HakAkses(u.Permissions)
		u.HakAkses = &models.HakAkses{Menu: menu, Aksi: aksi}
		return
	}
	companyID := int64(0)
	if u.CompanyID != nil {
		companyID = *u.CompanyID
	}
	if r.Roles != nil {
		if perms, err := r.Roles.PermissionsFor(companyID, u.Role, u.ExtraRole); err == nil {
			u.Permissions = perms
		}
		if scope, err := r.Roles.ScopeOf(companyID, u.Role); err == nil {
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
		Select("users.id, users.company_id, users.is_master, users.name, users.email, users.password_hash, users.google_sub, users.role, users.extra_role, users.unit_id, units.name AS unit_name, users.active, users.created_at").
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

// SetGoogleSub menautkan pengenal subjek Google ke akun (SaaS
// Fase 4): dipanggil saat pengguna pertama kali masuk lewat Google
// — pencocokan berikutnya cukup lewat email unik global, sub ini
// menjadi bukti tautan & jangkar identitas Google-nya.
func (r *UserRepo) SetGoogleSub(userID int64, sub string) error {
	return r.DB.Table("users").Where("id = ?", userID).
		Update("google_sub", sub).Error
}

// UpdatePasswordHash mengganti hash kata sandi pengguna. Dipakai
// ganti sandi Master dari panel platform (lanjutan SaaS): verifikasi
// sandi saat ini & aturan sandi baru ditegakkan service pemanggil.
func (r *UserRepo) UpdatePasswordHash(userID int64, hash string) error {
	return r.DB.Table("users").Where("id = ?", userID).
		Update("password_hash", hash).Error
}

// ListUnits mengembalikan unit kerja milik satu tenant
// (untuk filter & form).
func (r *UserRepo) ListUnits(companyID int64) ([]models.Unit, error) {
	out := []models.Unit{}
	err := r.DB.Where("company_id = ?", companyID).Order("name").Find(&out).Error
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

// OrgIDOf mengembalikan ID baris organizations milik tenant
// (setiap tenant punya tepat satu baris organisasi induk unit).
func (r *UserRepo) OrgIDOf(companyID int64) (int64, error) {
	var id int64
	err := r.DB.Table("organizations").
		Where("company_id = ?", companyID).
		Order("id").Pluck("id", &id).Error
	return id, err
}
