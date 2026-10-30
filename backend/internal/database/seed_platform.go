package database

// SeedPlatform (SaaS Fase 1) memastikan fondasi PLATFORM selalu ada
// dan idempoten — dijalankan SETIAP boot (bukan hanya saat -seed):
//
//   - perusahaan pertama id=1 "PT Nusantara Karya" (perusahaan asal
//     data lama & data contoh; migran 000007 juga membuatnya pada
//     database yang sudah berisi — di sini untuk database baru);
//   - akun MASTER platform: master@inventrack.local / kata sandi
//     bawaan sama seperti akun contoh (TERDOKUMENTASI wajib ganti),
//     company_id NULL, is_master=1, peran "Master";
//   - tiga paket langganan bawaan (harga dapat diubah Master di
//     Fase 3 — di sini hanya disisipkan bila tabel masih kosong);
//   - langganan MANUAL jangka panjang (+10 tahun) untuk perusahaan
//     1 agar demo internal & regresi tidak pernah terkunci.
//
// Tidak ada data contoh di sini — data contoh inventaris tetap
// urusan Seed() yang eksplisit.

import (
	"database/sql"
	"fmt"
	"time"

	"golang.org/x/crypto/bcrypt"
)

// EmailMaster adalah alamat akun Master platform bawaan.
const EmailMaster = "master@inventrack.local"

// SeedPlatform menjalankan penyiapan fondasi platform (idempoten).
func SeedPlatform(db *sql.DB) error {
	exec := func(q string, args ...any) error {
		if _, err := db.Exec(q, args...); err != nil {
			return fmt.Errorf("seed platform %q: %w", q, err)
		}
		return nil
	}

	// Perusahaan pertama (id eksplisit 1 — dirujuk backfill migrasi
	// dan seluruh data contoh).
	var nComp int
	if err := db.QueryRow("SELECT COUNT(*) FROM companies WHERE id = 1").Scan(&nComp); err != nil {
		return err
	}
	if nComp == 0 {
		if err := exec("INSERT INTO companies (id, nama, status) VALUES (1, 'PT Nusantara Karya', 'aktif')"); err != nil {
			return err
		}
	}

	// Akun Master platform.
	var nMaster int
	if err := db.QueryRow("SELECT COUNT(*) FROM users WHERE email = ?", EmailMaster).Scan(&nMaster); err != nil {
		return err
	}
	if nMaster == 0 {
		hash, err := bcrypt.GenerateFromPassword([]byte(SeedPassword), bcrypt.DefaultCost)
		if err != nil {
			return err
		}
		if err := exec(`INSERT INTO users (company_id, is_master, name, email, password_hash, role, active)
			VALUES (NULL, 1, 'Master InvenTrack', ?, ?, 'Master', 1)`, EmailMaster, string(hash)); err != nil {
			return err
		}
	}

	// Paket langganan bawaan.
	var nPlans int
	if err := db.QueryRow("SELECT COUNT(*) FROM plans").Scan(&nPlans); err != nil {
		return err
	}
	if nPlans == 0 {
		pakets := []struct {
			nama       string
			bulan      int
			harga      int64
			keterangan string
			urutan     int
		}{
			{"Paket 1 Bulan", 1, 79000, "Langganan InvenTrack selama 1 bulan", 1},
			{"Paket 6 Bulan", 6, 399000, "Langganan InvenTrack selama 6 bulan — lebih hemat", 2},
			{"Paket 1 Tahun", 12, 649000, "Langganan InvenTrack selama 1 tahun — paling hemat", 3},
		}
		for _, p := range pakets {
			if err := exec(`INSERT INTO plans (nama, durasi_bulan, harga, keterangan, aktif, urutan)
				VALUES (?, ?, ?, ?, 1, ?)`, p.nama, p.bulan, p.harga, p.keterangan, p.urutan); err != nil {
				return err
			}
		}
	}

	// Langganan manual jangka panjang perusahaan 1 (demo internal).
	var nSub int
	if err := db.QueryRow("SELECT COUNT(*) FROM subscriptions WHERE company_id = 1").Scan(&nSub); err != nil {
		return err
	}
	if nSub == 0 {
		now := time.Now()
		if err := exec(`INSERT INTO subscriptions (company_id, plan_id, jenis, status, mulai, berakhir)
			VALUES (1, NULL, 'manual', 'aktif', ?, ?)`,
			now.Format("2006-01-02 15:04:05"),
			now.AddDate(10, 0, 0).Format("2006-01-02 15:04:05")); err != nil {
			return err
		}
	}
	return nil
}
