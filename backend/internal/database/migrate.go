package database

// Runner migrasi berversi (modern style, gaya golang-migrate).
//
// Berkas migrasi hidup di backend/migrations/ dengan penomoran menaik
// (000001_…, 000002_…, dst.; setiap versi punya pasangan .up.sql/.down.sql)
// dan disematkan via embed.FS. Runner ini mencatat keadaan di tabel
// schema_migrations (satu baris: version + dirty), menerapkan migrasi
// yang belum jalan secara berurutan, dan mendukung turun satu versi.
//
// Target utama adalah MySQL 8. Untuk SQLite (hanya tes cepat) runner
// menerjemahkan dialek secara terbatas — lihat adaptDialect.

import (
	"database/sql"
	"fmt"
	"sort"
	"strconv"
	"strings"

	"inventrack/backend/migrations"
)

type migrationFile struct {
	version int
	name    string // nama berkas, mis. 000002_m2_siklus_aset.up.sql
	up      bool
	content string
}

func loadMigrations() ([]migrationFile, error) {
	entries, err := migrations.FS.ReadDir(".")
	if err != nil {
		return nil, err
	}
	var out []migrationFile
	for _, e := range entries {
		name := e.Name()
		if !strings.HasSuffix(name, ".sql") {
			continue
		}
		parts := strings.SplitN(name, "_", 2)
		if len(parts) != 2 {
			continue
		}
		v, err := strconv.Atoi(parts[0])
		if err != nil {
			continue
		}
		b, err := migrations.FS.ReadFile(name)
		if err != nil {
			return nil, err
		}
		out = append(out, migrationFile{
			version: v, name: name,
			up: strings.HasSuffix(name, ".up.sql"), content: string(b),
		})
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].version != out[j].version {
			return out[i].version < out[j].version
		}
		return out[i].name < out[j].name
	})
	return out, nil
}

// ensureVersionTable membuat tabel schema_migrations bila belum ada dan
// memastikan ada tepat satu baris keadaan (version=0 artinya kosong).
func ensureVersionTable(db *sql.DB) error {
	if _, err := db.Exec(`CREATE TABLE IF NOT EXISTS schema_migrations (
		version BIGINT NOT NULL, dirty INTEGER NOT NULL DEFAULT 0)`); err != nil {
		return err
	}
	var n int
	if err := db.QueryRow("SELECT COUNT(*) FROM schema_migrations").Scan(&n); err != nil {
		return err
	}
	if n == 0 {
		_, err := db.Exec("INSERT INTO schema_migrations (version, dirty) VALUES (0, 0)")
		return err
	}
	return nil
}

// SchemaVersion mengembalikan (versi saat ini, dirty, error).
func SchemaVersion(db *sql.DB) (int, bool, error) {
	if err := ensureVersionTable(db); err != nil {
		return 0, false, err
	}
	var v int
	var dirty int
	if err := db.QueryRow("SELECT version, dirty FROM schema_migrations LIMIT 1").Scan(&v, &dirty); err != nil {
		return 0, false, err
	}
	return v, dirty == 1, nil
}

func setVersion(db *sql.DB, version int, dirty bool) error {
	d := 0
	if dirty {
		d = 1
	}
	_, err := db.Exec("UPDATE schema_migrations SET version = ?, dirty = ?", version, d)
	return err
}

func splitStatements(sqlText string) []string {
	var out []string
	for _, part := range strings.Split(sqlText, ";") {
		s := strings.TrimSpace(part)
		// Buang baris komentar murni di awal pernyataan.
		lines := strings.Split(s, "\n")
		var kept []string
		for _, ln := range lines {
			if strings.HasPrefix(strings.TrimSpace(ln), "--") && len(kept) == 0 {
				continue
			}
			kept = append(kept, ln)
		}
		s = strings.TrimSpace(strings.Join(kept, "\n"))
		if s != "" {
			out = append(out, s)
		}
	}
	return out
}

// adaptDialect menerjemahkan SQL MySQL ke SQLite untuk tes cepat.
// Satu-satunya perbedaan yang dipakai berkas migrasi kita adalah
// sintaks kunci utama auto-increment dan tipe BIGINT.
func adaptDialect(driver, stmt string) string {
	if driver != "sqlite" {
		return stmt
	}
	stmt = strings.ReplaceAll(stmt, "BIGINT PRIMARY KEY AUTO_INCREMENT", "INTEGER PRIMARY KEY AUTOINCREMENT")
	stmt = strings.ReplaceAll(stmt, "BIGINT", "INTEGER")
	return stmt
}

func applyFile(db *sql.DB, driver string, f migrationFile) error {
	for _, stmt := range splitStatements(f.content) {
		if _, err := db.Exec(adaptDialect(driver, stmt)); err != nil {
			return fmt.Errorf("migrasi %s: %w (pernyataan: %.80s)", f.name, err, stmt)
		}
	}
	return nil
}

// MigrateUp menerapkan semua migrasi yang belum jalan, berurutan.
func MigrateUp(db *sql.DB, driver string) error {
	files, err := loadMigrations()
	if err != nil {
		return err
	}
	cur, dirty, err := SchemaVersion(db)
	if err != nil {
		return err
	}
	if dirty {
		return fmt.Errorf("schema_migrations dalam keadaan dirty di versi %d — periksa migrasi yang gagal sebelumnya", cur)
	}
	for _, f := range files {
		if !f.up || f.version <= cur {
			continue
		}
		if err := setVersion(db, f.version, true); err != nil {
			return err
		}
		if err := applyFile(db, driver, f); err != nil {
			return err
		}
		if err := setVersion(db, f.version, false); err != nil {
			return err
		}
		cur = f.version
	}
	return nil
}

// MigrateDown membatalkan tepat satu versi teratas (satu langkah).
func MigrateDown(db *sql.DB, driver string) error {
	files, err := loadMigrations()
	if err != nil {
		return err
	}
	cur, dirty, err := SchemaVersion(db)
	if err != nil {
		return err
	}
	if dirty {
		return fmt.Errorf("schema_migrations dalam keadaan dirty di versi %d", cur)
	}
	if cur == 0 {
		return fmt.Errorf("sudah di versi 0 — tidak ada migrasi untuk diturunkan")
	}
	for _, f := range files {
		if f.up || f.version != cur {
			continue
		}
		if err := setVersion(db, cur, true); err != nil {
			return err
		}
		if err := applyFile(db, driver, f); err != nil {
			return err
		}
		return setVersion(db, cur-1, false)
	}
	return fmt.Errorf("berkas down untuk versi %d tidak ditemukan", cur)
}

// Migrate adalah kompatibilitas pemanggil lama (server start): jalankan up.
func Migrate(db *sql.DB, driver string) error { return MigrateUp(db, driver) }
