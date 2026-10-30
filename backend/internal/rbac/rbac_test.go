package rbac_test

// Uji unit katalog & matriks bawaan RBAC dinamis: matriks bawaan
// harus PERSIS meniru penegakan era peran hardcoded (regresi perilaku),
// dan helper gabungan peran & hak_akses bekerja benar.

import (
	"testing"

	"inventrack/backend/internal/models"
	"inventrack/backend/internal/rbac"
)

func TestMatriksBawaanMeniruPenegakanLama(t *testing.T) {
	kasus := []struct {
		peran string
		izin  string
		ingin bool
	}{
		{models.RoleOwner, "settings.update", true},
		{models.RoleOwner, "users.manage", true},
		{models.RoleOwner, "roles.manage", true},
		{models.RoleAdminInventaris, "settings.update", false},
		{models.RoleAdminInventaris, "users.manage", false},
		{models.RoleAdminInventaris, "master.manage", true},
		{models.RoleAdminInventaris, "items.create", true},
		{models.RoleAdminInventaris, "approvals.decide", false},
		{models.RolePimpinan, "approvals.decide", true},
		{models.RolePimpinan, "approvals.decide_final", false},
		{models.RolePimpinan, "items.create", false},
		{models.RolePimpinan, "master.manage", false},
		{models.RoleAdminUnit, "items.create", true},
		{models.RoleAdminUnit, "users.manage", false},
		{models.RoleAuditor, "items.create", false},
		{models.RoleAuditor, "opname.finalize", true},
		{models.RoleAuditor, "evidence.upload", false},
		{models.RoleAuditor, "evidence.upload_opname", true},
		{models.RolePegawai, "loans.create", true},
		{models.RolePegawai, "scan.report", true},
		{models.RolePegawai, "items.create", false},
		{models.RolePegawai, "menu.persetujuan", false},
		{models.RolePegawai, "menu.laporan", false},
	}
	for _, k := range kasus {
		if got := rbac.Has(nil, k.peran, "", k.izin); got != k.ingin {
			t.Errorf("Has(bawaan, %q, %q) = %v, ingin %v", k.peran, k.izin, got, k.ingin)
		}
	}
}

func TestGabunganPeranTambahan(t *testing.T) {
	// Admin Unit + Pimpinan: mendapat decide dari peran tambahan.
	if !rbac.Has(nil, models.RoleAdminUnit, models.RolePimpinan, "approvals.decide") {
		t.Error("gabungan Admin Unit + Pimpinan harus memegang approvals.decide")
	}
	// Pegawai saja tidak.
	if rbac.Has(nil, models.RolePegawai, "", "approvals.decide") {
		t.Error("Pegawai saja tidak boleh memegang approvals.decide")
	}
}

func TestIzinDatabaseMengalahkanBawaan(t *testing.T) {
	// Bila klaim membawa daftar dari DB (bahkan kosong untuk bawaan),
	// daftar itu yang berlaku — perubahan matriks Owner menang.
	if rbac.Has([]string{}, models.RolePegawai, "", "loans.create") {
		t.Error("daftar izin DB kosong harus berarti tanpa izin")
	}
	if !rbac.Has([]string{"menu.laporan"}, models.RolePegawai, "", "menu.laporan") {
		t.Error("izin dari DB harus diakui walau bawaan tidak memberinya")
	}
}

func TestHakAksesTerstruktur(t *testing.T) {
	menu, aksi := rbac.HakAkses(rbac.DefaultsFor(models.RolePegawai))
	ha := struct{ Menu, Aksi []string }{menu, aksi}
	if len(ha.Menu) != 6 {
		t.Errorf("menu Pegawai harus 6, dapat %d (%v)", len(ha.Menu), ha.Menu)
	}
	for _, m := range ha.Menu {
		if m == "persetujuan" || m == "pengaturan" || m == "master" {
			t.Errorf("menu %q tidak boleh muncul untuk Pegawai", m)
		}
	}
	_, aksiAud := rbac.HakAkses(rbac.DefaultsFor(models.RoleAuditor))
	haAud := struct{ Aksi []string }{aksiAud}
	for _, a := range haAud.Aksi {
		if a == "items.create" || a == "loans.create" || a == "maintenance.create" {
			t.Errorf("Auditor tidak boleh punya aksi tulis %q", a)
		}
	}
}

func TestKatalogKonsisten(t *testing.T) {
	for peran, perms := range rbac.DefaultMatrix {
		for _, p := range perms {
			if !rbac.Known(p) {
				t.Errorf("matriks %q memuat izin tak dikenal %q", peran, p)
			}
		}
	}
	// 21 menu sejak SaaS Fase 1: 19 menu aplikasi lama + langganan
	// + tiket (menu tiket tampil mulai Fase 4, kuncinya sudah ada).
	if len(rbac.MenuKeys) != 21 {
		t.Errorf("MenuKeys harus 21, dapat %d", len(rbac.MenuKeys))
	}
	// Izin inti Owner harus selalu ada di matriks bawaannya.
	for _, core := range rbac.CoreOwner {
		if !rbac.Has(nil, models.RoleOwner, "", core) {
			t.Errorf("Owner bawaan kehilangan izin inti %q", core)
		}
	}
}
