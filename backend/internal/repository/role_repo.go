package repository

// RoleRepo mengakses tabel roles + role_permissions (RBAC dinamis,
// migrasi 000006). Pembagian izin hidup di sini; katalog & nilai
// bawaannya di paket rbac. Semua query GORM — satu-satunya lapisan
// yang berbicara ke database.
//
// SaaS Fase 1: peran adalah milik TENANT — setiap query disaring
// company_id pemiliknya. Dua perusahaan boleh memiliki peran bernama
// sama ("Owner", dsb.) dengan pembagian izin yang sama sekali berbeda.

import (
	"errors"

	"gorm.io/gorm"

	"inventrack/backend/internal/models"
	"inventrack/backend/internal/rbac"
)

type RoleRepo struct{ DB *gorm.DB }

// ListRoles mengembalikan semua peran MILIK satu tenant berurutan
// tampil, masing-masing lengkap dengan izin & jumlah pengguna
// tenant itu yang memakainya.
func (r *RoleRepo) ListRoles(companyID int64) ([]models.Role, error) {
	var roles []models.Role
	if err := r.DB.Where("company_id = ?", companyID).Order("sort_order, id").Find(&roles).Error; err != nil {
		return nil, err
	}
	for i := range roles {
		perms, err := r.PermissionsOf(companyID, roles[i].Name)
		if err != nil {
			return nil, err
		}
		roles[i].Permissions = perms
		var n int64
		if err := r.DB.Table("users").
			Where("company_id = ? AND (role = ? OR extra_role = ?)", companyID, roles[i].Name, roles[i].Name).
			Count(&n).Error; err != nil {
			return nil, err
		}
		roles[i].UserCount = int(n)
	}
	return roles, nil
}

// FindByName mencari satu peran milik tenant (nil bila tidak ada).
func (r *RoleRepo) FindByName(companyID int64, name string) (*models.Role, error) {
	var role models.Role
	err := r.DB.Where("company_id = ? AND name = ?", companyID, name).Take(&role).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	perms, err := r.PermissionsOf(companyID, name)
	if err != nil {
		return nil, err
	}
	role.Permissions = perms
	return &role, nil
}

// Exists memeriksa nama peran terdaftar pada tenant tertentu.
func (r *RoleRepo) Exists(companyID int64, name string) (bool, error) {
	var n int64
	err := r.DB.Table("roles").Where("company_id = ? AND name = ?", companyID, name).Count(&n).Error
	return n > 0, err
}

// PermissionsOf mengembalikan izin satu peran milik tenant dari
// database; peran yang belum terdaftar jatuh ke matriks bawaan kode
// (jalan pintas aman untuk database lama & peran bawaan).
func (r *RoleRepo) PermissionsOf(companyID int64, name string) ([]string, error) {
	var keys []string
	err := r.DB.Table("role_permissions").
		Select("role_permissions.permission_key").
		Joins("JOIN roles ON roles.id = role_permissions.role_id").
		Where("roles.company_id = ? AND roles.name = ?", companyID, name).
		Order("role_permissions.permission_key").
		Pluck("role_permissions.permission_key", &keys).Error
	if err != nil {
		return nil, err
	}
	if keys == nil {
		// Belum ada baris di DB (peran bawaan di DB lama / belum
		// di-backfill): pakai default kode agar tidak terkunci.
		if d := rbac.DefaultsFor(name); d != nil {
			return d, nil
		}
		return []string{}, nil
	}
	return keys, nil
}

// PermissionsFor menggabungkan izin beberapa nama peran (utama +
// tambahan) dalam satu tenant. Hasil tidak pernah nil: slice kosong
// berarti tanpa izin.
func (r *RoleRepo) PermissionsFor(companyID int64, names ...string) ([]string, error) {
	set := map[string]bool{}
	out := []string{}
	for _, n := range names {
		if n == "" {
			continue
		}
		perms, err := r.PermissionsOf(companyID, n)
		if err != nil {
			return nil, err
		}
		for _, p := range perms {
			if !set[p] {
				set[p] = true
				out = append(out, p)
			}
		}
	}
	return out, nil
}

// ScopeOf mengembalikan cakupan data satu peran milik tenant dari
// database, jatuh ke cakupan bawaan kode bila barisnya belum ada.
func (r *RoleRepo) ScopeOf(companyID int64, name string) (string, error) {
	var scope string
	err := r.DB.Table("roles").
		Where("company_id = ? AND name = ?", companyID, name).
		Pluck("scope", &scope).Error
	if err != nil {
		return "", err
	}
	if scope == "" {
		if s, ok := rbac.BuiltinScope[name]; ok {
			return s, nil
		}
		return "semua_unit", nil
	}
	return scope, nil
}

// Create menambah peran baru beserta izin awalnya (satu transaksi).
// role.CompanyID harus sudah diisi pemanggil.
func (r *RoleRepo) Create(role *models.Role, perms []string) (int64, error) {
	err := r.DB.Transaction(func(tx *gorm.DB) error {
		if err := tx.Create(role).Error; err != nil {
			return err
		}
		return insertPerms(tx, role.ID, perms)
	})
	return role.ID, err
}

// UpdateMeta mengubah label & cakupan peran milik tenant.
func (r *RoleRepo) UpdateMeta(companyID int64, name, label, scope string) error {
	return r.DB.Table("roles").
		Where("company_id = ? AND name = ?", companyID, name).
		Updates(map[string]any{"label": label, "scope": scope}).Error
}

// ReplacePermissions mengganti seluruh izin satu peran milik tenant
// (transaksi: hapus lama, sisipkan baru) — dipakai editor matriks.
func (r *RoleRepo) ReplacePermissions(companyID int64, name string, perms []string) error {
	role, err := r.FindByName(companyID, name)
	if err != nil {
		return err
	}
	if role == nil {
		return gorm.ErrRecordNotFound
	}
	return r.DB.Transaction(func(tx *gorm.DB) error {
		if err := tx.Exec("DELETE FROM role_permissions WHERE role_id = ?", role.ID).Error; err != nil {
			return err
		}
		return insertPerms(tx, role.ID, perms)
	})
}

func insertPerms(tx *gorm.DB, roleID int64, perms []string) error {
	for _, p := range perms {
		if err := tx.Exec("INSERT INTO role_permissions (role_id, permission_key) VALUES (?, ?)", roleID, p).Error; err != nil {
			return err
		}
	}
	return nil
}

// Delete menghapus peran + izinnya (pengaman "sedang dipakai"
// ditegakkan di service sebelum memanggil ini).
func (r *RoleRepo) Delete(companyID int64, name string) error {
	role, err := r.FindByName(companyID, name)
	if err != nil {
		return err
	}
	if role == nil {
		return gorm.ErrRecordNotFound
	}
	return r.DB.Transaction(func(tx *gorm.DB) error {
		if err := tx.Exec("DELETE FROM role_permissions WHERE role_id = ?", role.ID).Error; err != nil {
			return err
		}
		return tx.Exec("DELETE FROM roles WHERE id = ?", role.ID).Error
	})
}

// CountUsersOfRole menghitung pengguna TENANT yang memakai peran ini
// sebagai peran utama ATAU peran tambahan.
func (r *RoleRepo) CountUsersOfRole(companyID int64, name string) (int, error) {
	var n int64
	err := r.DB.Table("users").
		Where("company_id = ? AND (role = ? OR extra_role = ?)", companyID, name, name).
		Count(&n).Error
	return int(n), err
}

// EnsureDefaultsFor mengisi peran bawaan yang BELUM dimiliki satu
// tenant (backfill untuk tenant lama & fondasi SeedTenantDefaults)
// tanpa menimpa pembagian yang sudah diubah Owner. Idempoten.
func (r *RoleRepo) EnsureDefaultsFor(companyID int64) error {
	for i, name := range rbac.BuiltinRoles {
		exists, err := r.Exists(companyID, name)
		if err != nil {
			return err
		}
		if exists {
			continue
		}
		role := &models.Role{
			CompanyID: companyID,
			Name:      name, Label: name, Scope: rbac.BuiltinScope[name],
			IsSystem: true, SortOrder: (i + 1) * 10,
		}
		if _, err := r.Create(role, rbac.DefaultsFor(name)); err != nil {
			return err
		}
	}
	return nil
}
