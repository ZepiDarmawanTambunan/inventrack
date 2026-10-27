package repository

// RoleRepo mengakses tabel roles + role_permissions (RBAC dinamis,
// migrasi 000006). Pembagian izin hidup di sini; katalog & nilai
// bawaannya di paket rbac. Semua query GORM — satu-satunya lapisan
// yang berbicara ke database.

import (
	"errors"

	"gorm.io/gorm"

	"inventrack/backend/internal/models"
	"inventrack/backend/internal/rbac"
)

type RoleRepo struct{ DB *gorm.DB }

// ListRoles mengembalikan semua peran berurutan tampil, masing-masing
// lengkap dengan izin & jumlah pengguna yang memakainya.
func (r *RoleRepo) ListRoles() ([]models.Role, error) {
	var roles []models.Role
	if err := r.DB.Order("sort_order, id").Find(&roles).Error; err != nil {
		return nil, err
	}
	for i := range roles {
		perms, err := r.PermissionsOf(roles[i].Name)
		if err != nil {
			return nil, err
		}
		roles[i].Permissions = perms
		var n int64
		if err := r.DB.Table("users").
			Where("role = ? OR extra_role = ?", roles[i].Name, roles[i].Name).
			Count(&n).Error; err != nil {
			return nil, err
		}
		roles[i].UserCount = int(n)
	}
	return roles, nil
}

// FindByName mencari satu peran (nil bila tidak ada).
func (r *RoleRepo) FindByName(name string) (*models.Role, error) {
	var role models.Role
	err := r.DB.Where("name = ?", name).Take(&role).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	perms, err := r.PermissionsOf(name)
	if err != nil {
		return nil, err
	}
	role.Permissions = perms
	return &role, nil
}

// Exists memeriksa nama peran terdaftar.
func (r *RoleRepo) Exists(name string) (bool, error) {
	var n int64
	err := r.DB.Table("roles").Where("name = ?", name).Count(&n).Error
	return n > 0, err
}

// PermissionsOf mengembalikan izin satu peran dari database;
// peran yang belum terdaftar jatuh ke matriks bawaan kode
// (jalan pintas aman untuk database lama & peran bawaan).
func (r *RoleRepo) PermissionsOf(name string) ([]string, error) {
	var keys []string
	err := r.DB.Table("role_permissions").
		Select("role_permissions.permission_key").
		Joins("JOIN roles ON roles.id = role_permissions.role_id").
		Where("roles.name = ?", name).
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
// tambahan). Hasil tidak pernah nil: slice kosong berarti tanpa izin.
func (r *RoleRepo) PermissionsFor(names ...string) ([]string, error) {
	set := map[string]bool{}
	out := []string{}
	for _, n := range names {
		if n == "" {
			continue
		}
		perms, err := r.PermissionsOf(n)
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

// ScopeOf mengembalikan cakupan data satu peran dari database,
// jatuh ke cakupan bawaan kode bila barisnya belum ada.
func (r *RoleRepo) ScopeOf(name string) (string, error) {
	var scope string
	err := r.DB.Table("roles").Where("name = ?", name).Pluck("scope", &scope).Error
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
func (r *RoleRepo) Create(role *models.Role, perms []string) (int64, error) {
	err := r.DB.Transaction(func(tx *gorm.DB) error {
		if err := tx.Create(role).Error; err != nil {
			return err
		}
		return insertPerms(tx, role.ID, perms)
	})
	return role.ID, err
}

// UpdateMeta mengubah label & cakupan peran.
func (r *RoleRepo) UpdateMeta(name, label, scope string) error {
	return r.DB.Table("roles").Where("name = ?", name).
		Updates(map[string]any{"label": label, "scope": scope}).Error
}

// ReplacePermissions mengganti seluruh izin satu peran (transaksi:
// hapus lama, sisipkan baru) — dipakai editor matriks.
func (r *RoleRepo) ReplacePermissions(name string, perms []string) error {
	role, err := r.FindByName(name)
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
func (r *RoleRepo) Delete(name string) error {
	role, err := r.FindByName(name)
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

// CountUsersOfRole menghitung pengguna yang memakai peran ini
// sebagai peran utama ATAU peran tambahan.
func (r *RoleRepo) CountUsersOfRole(name string) (int, error) {
	var n int64
	err := r.DB.Table("users").Where("role = ? OR extra_role = ?", name, name).Count(&n).Error
	return int(n), err
}

// EnsureDefaults mengisi peran bawaan yang BELUM ada di database
// (backfill untuk database lama pra-000006) tanpa menimpa pembagian
// yang sudah diubah Super Admin. Idempoten.
func (r *RoleRepo) EnsureDefaults() error {
	for i, name := range rbac.BuiltinRoles {
		exists, err := r.Exists(name)
		if err != nil {
			return err
		}
		if exists {
			continue
		}
		role := &models.Role{
			Name: name, Label: name, Scope: rbac.BuiltinScope[name],
			IsSystem: true, SortOrder: i + 1,
		}
		if _, err := r.Create(role, rbac.DefaultsFor(name)); err != nil {
			return err
		}
	}
	return nil
}
