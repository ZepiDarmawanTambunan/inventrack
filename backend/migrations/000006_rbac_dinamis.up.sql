-- Migrasi 000006 — RBAC dinamis: peran & pembagian izin pindah ke database.
-- Katalog izin tetap didefinisikan di kode (paket internal/rbac), sedangkan
-- tabel roles + role_permissions menyimpan peran dan izin yang dimilikinya,
-- dapat diubah Super Admin dari aplikasi (izin roles.manage).
-- users.role / users.extra_role tetap menyimpan NAMA peran (teks) sehingga
-- data lama tidak berubah — nama itu kini dirujuk ke tabel roles.
-- Perhatian: komentar berkas migrasi TIDAK boleh mengandung titik-koma
-- (aturan runner InvenTrack sejak M4).

CREATE TABLE roles (
  id INT AUTO_INCREMENT PRIMARY KEY,
  name VARCHAR(100) NOT NULL UNIQUE,
  label VARCHAR(150) NOT NULL DEFAULT '',
  scope VARCHAR(20) NOT NULL DEFAULT 'semua_unit',
  is_system TINYINT(1) NOT NULL DEFAULT 0,
  sort_order INT NOT NULL DEFAULT 0,
  created_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
  updated_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;

CREATE TABLE role_permissions (
  role_id INT NOT NULL,
  permission_key VARCHAR(80) NOT NULL,
  PRIMARY KEY (role_id, permission_key),
  CONSTRAINT fk_role_permissions_role FOREIGN KEY (role_id) REFERENCES roles(id) ON DELETE CASCADE
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;
