package service

// Helper cakupan & izin bersama lapisan service (RBAC dinamis).
//
// Cakupan unit adalah WILAYAH, izin adalah AKSI — keduanya harus
// lulus dan tidak saling menggantikan. Cakupan mengikuti peran UTAMA
// pengguna sebagaimana tersimpan di database (claims.Scope, dimuat
// AuthChecked per request); peran tambahan tidak pernah memperluas
// wilayah. Bila klaim tidak membawa Scope (konstruksi lama/tes),
// cakupan bawaan menurut nama peran dipakai.

import (
	"inventrack/backend/internal/rbac"
	"inventrack/backend/internal/util"
)

// scopedUnit mengembalikan unit pembatas pemanggil (nil = semua unit).
func scopedUnit(actor *util.Claims) *int64 {
	if actor == nil {
		return nil
	}
	scope := actor.Scope
	if scope == "" {
		scope = rbac.BuiltinScope[actor.Role]
	}
	if scope == "unit_sendiri" {
		return actor.UnitID
	}
	return nil
}

// actorScoped melaporkan apakah pemanggil bercakupan unit_sendiri.
func actorScoped(actor *util.Claims) bool {
	if actor == nil {
		return false
	}
	scope := actor.Scope
	if scope == "" {
		scope = rbac.BuiltinScope[actor.Role]
	}
	return scope == "unit_sendiri"
}

// actorHas memeriksa izin efektif pemanggil (database via klaim;
// jatuh ke matriks bawaan — lihat rbac.Has).
func actorHas(actor *util.Claims, key string) bool {
	if actor == nil {
		return false
	}
	return rbac.Has(actor.Permissions, actor.Role, actor.ExtraRole, key)
}
