package service

// RoleService mengelola peran & pembagian izin (RBAC dinamis)
// milik SATU TENANT — sejak SaaS Fase 1 roles adalah data
// perusahaan, jadi semua operasi terikat actor.CompanyID.
// Hanya pemegang izin roles.manage (bawaan: Owner) yang boleh
// memanggilnya — ditegakkan middleware route; service ini menegakkan
// pengaman anti-terkunci & berpengaman data:
//
//   - Peran Owner adalah peran SISTEM: izin intinya
//     (rbac.CoreOwner) tidak boleh dicabut, cakupannya tidak
//     boleh diubah, perannya tidak boleh dihapus. Tanpa ini satu
//     kesalahan centang dapat mengunci semua orang dari sistem.
//   - Peran sistem lain tidak boleh dihapus (namanya dirujuk aturan
//     bawaan & data berjalan), tetapi izinnya BOLEH diubah.
//   - Peran yang sedang dipakai pengguna (utama/tambahan) tidak
//     boleh dihapus.
//   - Setiap perubahan tercatat di log aktivitas.

import (
	"fmt"
	"sort"
	"strings"

	"inventrack/backend/internal/models"
	"inventrack/backend/internal/rbac"
	"inventrack/backend/internal/repository"
	"inventrack/backend/internal/util"
)

// RoleService mengelola tabel roles + role_permissions.
type RoleService struct {
	Roles *repository.RoleRepo
	Logs  *repository.LogRepo
}

// Katalog mengembalikan katalog izin berkode untuk editor matriks.
func (s *RoleService) Katalog() []rbac.Permission { return rbac.Catalog }

// Daftar mengembalikan peran milik tenant pemanggil + izin +
// jumlah pengguna.
func (s *RoleService) Daftar(actor *util.Claims) ([]models.Role, error) {
	return s.Roles.ListRoles(actor.CompanyID)
}

func (s *RoleService) log(actor *util.Claims, action, name, desc string) {
	_ = s.Logs.Insert(models.ActivityLog{
		CompanyID: actor.CompanyID,
		UserID:    &actor.UserID, UserName: actor.Name, Action: action,
		Entity: "roles", EntityID: name, Description: desc,
	})
}

// validasiIzin memastikan semua kunci termasuk katalog sistem.
func validasiIzin(perms []string) ([]string, error) {
	set := map[string]bool{}
	out := []string{}
	for _, p := range perms {
		if !rbac.Known(p) {
			return nil, ErrValidasi{"izin tidak dikenal sistem: " + p}
		}
		if !set[p] {
			set[p] = true
			out = append(out, p)
		}
	}
	sort.Strings(out)
	return out, nil
}

func validasiCakupan(scope string) error {
	if scope != "semua_unit" && scope != "unit_sendiri" {
		return ErrValidasi{"cakupan harus 'semua_unit' atau 'unit_sendiri'"}
	}
	return nil
}

// CreateRoleInput adalah data peran baru dari Owner.
type CreateRoleInput struct {
	Name  string   `json:"nama"`
	Label string   `json:"label"`
	Scope string   `json:"cakupan"`
	Perms []string `json:"izin"`
}

// BuatPeran membuat peran non-sistem baru.
func (s *RoleService) BuatPeran(actor *util.Claims, in CreateRoleInput) (*models.Role, error) {
	name := strings.TrimSpace(in.Name)
	if name == "" {
		return nil, ErrValidasi{"nama peran wajib diisi"}
	}
	if err := validasiCakupan(in.Scope); err != nil {
		return nil, err
	}
	perms, err := validasiIzin(in.Perms)
	if err != nil {
		return nil, err
	}
	if exists, err := s.Roles.Exists(actor.CompanyID, name); err != nil {
		return nil, err
	} else if exists {
		return nil, ErrValidasi{"peran bernama itu sudah ada: " + name}
	}
	label := strings.TrimSpace(in.Label)
	if label == "" {
		label = name
	}
	role := &models.Role{CompanyID: actor.CompanyID, Name: name, Label: label, Scope: in.Scope, IsSystem: false, SortOrder: 100}
	if _, err := s.Roles.Create(role, perms); err != nil {
		return nil, err
	}
	s.log(actor, "ROLE_CREATE", name,
		fmt.Sprintf("Membuat peran baru %q (cakupan %s) dengan %d izin", name, in.Scope, len(perms)))
	return s.Roles.FindByName(actor.CompanyID, name)
}

// UpdateRoleInput adalah perubahan label/cakupan peran.
type UpdateRoleInput struct {
	Label string `json:"label"`
	Scope string `json:"cakupan"`
}

// UbahPeran mengubah label & cakupan peran. Cakupan peran Owner
// terkunci (anti-terkunci & invarian wilayah persetujuan akhir).
func (s *RoleService) UbahPeran(actor *util.Claims, name string, in UpdateRoleInput) (*models.Role, error) {
	role, err := s.Roles.FindByName(actor.CompanyID, name)
	if err != nil {
		return nil, err
	}
	if role == nil {
		return nil, ErrTidakKetemu{"peran tidak ditemukan: " + name}
	}
	if err := validasiCakupan(in.Scope); err != nil {
		return nil, err
	}
	if name == rbac.Owner && in.Scope != role.Scope {
		return nil, ErrValidasi{"cakupan peran Owner tidak dapat diubah (pengaman anti-terkunci)"}
	}
	label := strings.TrimSpace(in.Label)
	if label == "" {
		label = role.Label
	}
	if err := s.Roles.UpdateMeta(actor.CompanyID, name, label, in.Scope); err != nil {
		return nil, err
	}
	s.log(actor, "ROLE_UPDATE", name,
		fmt.Sprintf("Mengubah peran %q: label %q, cakupan %s", name, label, in.Scope))
	return s.Roles.FindByName(actor.CompanyID, name)
}

// GantiIzin mengganti seluruh pembagian izin satu peran, dengan
// pengaman anti-terkunci untuk peran Owner.
func (s *RoleService) GantiIzin(actor *util.Claims, name string, perms []string) (*models.Role, error) {
	role, err := s.Roles.FindByName(actor.CompanyID, name)
	if err != nil {
		return nil, err
	}
	if role == nil {
		return nil, ErrTidakKetemu{"peran tidak ditemukan: " + name}
	}
	perms, err = validasiIzin(perms)
	if err != nil {
		return nil, err
	}
	if name == rbac.Owner {
		set := map[string]bool{}
		for _, p := range perms {
			set[p] = true
		}
		for _, core := range rbac.CoreOwner {
			if !set[core] {
				return nil, ErrValidasi{"izin inti Owner (" + core + ") tidak dapat dicabut — pengaman anti-terkunci agar sistem selalu dapat dipulihkan"}
			}
		}
	}
	lama := len(role.Permissions)
	if err := s.Roles.ReplacePermissions(actor.CompanyID, name, perms); err != nil {
		return nil, err
	}
	s.log(actor, "ROLE_PERMISSIONS", name,
		fmt.Sprintf("Mengubah matriks izin peran %q: %d izin → %d izin", name, lama, len(perms)))
	return s.Roles.FindByName(actor.CompanyID, name)
}

// HapusPeran menghapus peran non-sistem yang tidak sedang dipakai.
func (s *RoleService) HapusPeran(actor *util.Claims, name string) error {
	role, err := s.Roles.FindByName(actor.CompanyID, name)
	if err != nil {
		return err
	}
	if role == nil {
		return ErrTidakKetemu{"peran tidak ditemukan: " + name}
	}
	if role.IsSystem {
		return ErrValidasi{"peran bawaan sistem tidak dapat dihapus: " + name}
	}
	n, err := s.Roles.CountUsersOfRole(actor.CompanyID, name)
	if err != nil {
		return err
	}
	if n > 0 {
		return ErrValidasi{fmt.Sprintf("peran %q sedang dipakai %d pengguna — pindahkan dulu penggunanya", name, n)}
	}
	if err := s.Roles.Delete(actor.CompanyID, name); err != nil {
		return err
	}
	s.log(actor, "ROLE_DELETE", name, fmt.Sprintf("Menghapus peran %q", name))
	return nil
}
