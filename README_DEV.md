# InvenTrack — Panduan Menjalankan (Development)

Aplikasi manajemen inventaris (nyata) dari prototipe UI/UX "InvenTrack".
Stack: **Go + Gin + GORM** (backend), **MySQL 8** (database utama),
**Next.js + zustand** (frontend).

**Milestone 1 (fondasi)**: auth JWT + 6 peran & cakupan unit, inventaris
(tambah barang lama berkode otomatis, edit beralasan + log aktivitas),
dashboard agregat, log aktivitas.
**Milestone 2 (siklus aset inti)**: unggahan bukti foto/dokumen nyata,
penerimaan barang masuk (GR) sebagian/bertahap + draf registrasi,
pelabelan & verifikasi (+ label sementara), serah terima/BAST, dan
peminjaman–pengembalian.
**Milestone 3 (persetujuan & siklus lanjut)**: persetujuan berjenjang
penuh dengan pemisahan tugas (mesin pengajuan generik), migrasi/mutasi
massal ber-BA, penghapusan aset ber-BA, serta perawatan/servis dengan
pengingat garansi. Skema dikelola **migrasi .sql berversi**
(modern style); data contoh diisi **seeder terpisah**.
**Milestone 4 (audit, laporan, notifikasi, penyelesaian menu)**: stock
opname ber-BA dengan tindak lanjut selisih lewat mesin persetujuan,
laporan resmi KIB/DBR/Semesteran/Penyusutan (dihitung dari data +
cetak HTML), notifikasi model **outbox tercatat** (pengiriman WA/Email
nyata belum tersambung — belum ada kredensial Fonnte/SMTP; status
"Menunggu Pengiriman" berarti antre di outbox, BUKAN terkirim), scan
QR dari HP (kamera bila tersedia + fallback ketik kode), denah &
ruangan, registry dokumen, CRUD data master berpengaman, dan
manajemen pengguna khusus Super Admin (termasuk peran tambahan &
akun Super Admin kedua). **Seluruh menu sidebar kini modul nyata —
tidak ada placeholder.**
**Milestone 5 (penutup)**: skrip regresi gabungan `scripts/e2e.sh`
(146 pemeriksaan atas seluruh alur M1–M4 terhadap database uji,
termasuk perbaikan diff log "status → (kosong)", audit keamanan
dasar & konsistensi kode status), validasi paket Docker Compose
tanpa Docker (sintaks YAML + simulasi interpolasi `.env` + cek
konsistensi env; Compose kini membaca `.env` di akar repo), serta
dokumentasi final — **PANDUAN.md** untuk menjalankan aplikasi &
dokumen ini diselaraskan.

**RBAC Dinamis (migrasi 000006)**: hak akses kini dikelola Super
Admin dari aplikasi — katalog izin didefinisikan di kode
(`backend/internal/rbac`), pembagian izin per peran tersimpan di
tabel `roles`/`role_permissions` dan diubah lewat Pengaturan →
Peran & Hak Akses (API `GET|POST /roles`, `PUT /roles/:nama`,
`PUT /roles/:nama/permissions`, `DELETE /roles/:nama`, gerbang izin
`roles.manage`). Penegakan per route memakai izin
(`RequirePermission`), dimuat segar per request lewat AuthChecked —
perubahan berlaku tanpa login ulang. `GET /auth/me` memaparkan
`hak_akses {menu, aksi}`; frontend menyaring sidebar/rute/tombol
darinya (helper `web/lib/hak.ts`). Invarian yang tetap hardcoded &
terdokumentasi: pemisahan tugas per identitas, anti-terkunci Super
Admin, dan cakupan unit yang tidak dapat dilampaui izin. Uraian
lengkap + tabel screening: PENJELASAN_KODE.md bab 17.

**SaaS Multi-Tenant (2026-10-30)**: satu instalasi melayani banyak
perusahaan dengan isolasi data penuh per `company_id` (akses
silang → 404). **Master** platform (akun tersendiri, panel
`/platform`) mengelola paket & biaya, token Midtrans + mode
sandbox/production dan kredensial Google (terenkripsi
AES-256-GCM di `platform_settings`, kunci dari env
`PLATFORM_SECRET_KEY`), monitoring perusahaan & akun,
suspend/aktifkan, dan perpanjangan manual. **Owner** adalah akun
pertama perusahaan — mendaftar di `/daftar` atau lewat Login
Google — yang membuat akun turunan di perusahaannya. Paket
bawaan: trial 30 hari, lalu 1/6/12 bulan Rp79.000/Rp399.000/
Rp649.000; perpanjangan menumpuk dari tanggal berakhir berjalan.
Pembayaran Midtrans Snap + webhook verifikasi signature sha512
yang idempoten (`POST /webhooks/midtrans`). Langganan berakhir
→ **402** untuk semua kecuali `/auth/me`, `/billing/*`,
`/tiket/*`; suspend lebih keras (hanya `/auth/me` + `/tiket/*`).
Tiket pengaduan Owner → Master memakai status berjenjang +
persentase progres. Endpoint utama: `POST /auth/register`,
`GET /auth/google/start` & `GET /auth/google/callback`,
`GET /billing/paket`, `GET /billing/status`,
`POST /billing/checkout`, grup `/master/*` (ringkasan,
perusahaan, akun, paket, pembayaran, pengaturan, tiket —
gerbang `RequireMaster`), dan grup `/tiket` untuk Owner.
Uraian lengkap: PENJELASAN_KODE.md bab 22.

**Branding per Perusahaan & Gaya UI Playful Bubble Flow
(2026-10-31)**: setiap perusahaan dapat mengatur identitas
tampilannya sendiri — judul aplikasi, warna primer & sekunder,
logo, dan favicon — dari Pengaturan → Branding Aplikasi (izin
`settings`); hasilnya berlaku untuk semua akun perusahaan itu.
Resolusi branding tiga lapis per elemen: nilai perusahaan →
branding global yang diatur Master di `/platform/pengaturan` →
bawaan kode (judul "InvenTrack", primer `#ea580c`, sekunder
`#7c3aed`, tanpa logo/favicon). Global Master hanya menjadi
fallback dan TIDAK menimpa perusahaan yang sudah mengatur
nilainya; mengosongkan nilai perusahaan ("Kembalikan ke Bawaan
Platform") membuatnya kembali mewarisi lapis di bawahnya.
Halaman pra-login (login/daftar) memakai branding global karena
perusahaan belum diketahui. Berkas logo/favicon disimpan di
`uploads/branding/` dengan pemeriksaan isi (magic bytes);
endpoint: `GET|PUT /pengaturan/branding`,
`POST|DELETE /pengaturan/branding/logo|favicon`,
`GET /branding/logo|favicon` (ber-token), dan untuk Master lewat
`PUT /master/pengaturan` + `POST|DELETE
/master/pengaturan/branding/logo|favicon`. Branding efektif ikut
dimuat di `GET /auth/me` & `GET /platform/public-config`.
Seluruh UI memakai gaya **Playful Bubble Flow** (sudut sangat
membulat, tombol pill, bayangan lembut berwarna dari variabel
branding, gelembung gradasi, hover mengambang) yang terpusat di
`web/app/globals.css`; dokumen resmi & hasil cetak sengaja
dikecualikan dan tetap formal. Uraian lengkap: PENJELASAN_KODE.md
bab 28 (branding) & 29 (restyle).

**Layanan Mandiri Akun & Audit Statis (2026-11-02)**: setiap
pengguna tenant kini dapat mengganti kata sandinya sendiri
(`PUT /auth/sandi` — verifikasi sandi saat ini, sesi tetap hidup)
dan nama tampilnya (`PUT /auth/profil`) dari halaman
**Profil & Keamanan** (`/profil`, tautan di kartu pengguna
sidebar, tidak terikat menu RBAC dan tetap terbuka saat langganan
terkunci — kedua endpoint sejajar `/auth/me` di luar grup tenant).
Owner mereset sandi akun turunan dari Organisasi & Unit → tombol
**Ubah** (formulir ubah pengguna; API `PUT /users/:id` menerima
`kata_sandi` opsional). Lupa sandi mandiri via email belum ada —
pengiriman nyata masih outbox; jalur pemulihannya reset oleh
Owner. Audit statis ronde ini juga mendinamiskan subjudul
Organisasi (nama perusahaan dari sesi) dan resolusi `org.nama`:
nilai efektif kop cetak per tenant kini berurutan baris tersimpan
→ nama perusahaan sendiri → bawaan registri, sehingga kop tenant
tidak pernah memuat nama perusahaan lain. Uraian lengkap:
PENJELASAN_KODE.md bab 31.

Penjelasan arsitektur & kode: baca **PENJELASAN_KODE.md** di folder ini.
Panduan menjalankan untuk pengguna/pemilik: baca **PANDUAN.md**.

## Struktur

```
inventrack/
├── backend/     # Go REST API Gin+GORM (Handler → Service → Repository), port 8080
│   ├── cmd/         # server | migrate | seed
│   └── migrations/  # berkas migrasi .sql berversi (satu-satunya sumber skema)
├── web/         # Next.js + zustand, port 3000
├── scripts/
│   └── e2e.sh   # regresi gabungan M1–M5 + Paket Dinamis + RBAC + Review + SaaS + Branding + Akun (917 cek)
├── docker-compose.yml
├── Makefile     # make migrate | seed | run-api | run-web | test
├── PANDUAN.md       # panduan menjalankan (lokal, Docker, HP, backup, migrasi baru)
├── README_DEV.md
└── PENJELASAN_KODE.md
```

## Cara 1 — Lokal tanpa Docker (dipakai di VM pengembangan)

Prasyarat: Go ≥ 1.25 (di VM ini: `~/go-dist/bin`), Node ≥ 20, MySQL 8 berjalan
(database `inventrack_db` + user `inventrack` — samakan dengan DB_DSN).

Terminal 1 — backend (MySQL):

```bash
cd backend
export PATH=$HOME/go-dist/bin:$PATH
go run ./cmd/migrate up   # terapkan migrasi skema (juga otomatis saat server start)
go run ./cmd/seed         # isi data contoh (idempoten; hanya bila DB kosong)
go run ./cmd/server       # API: http://localhost:8080
```

Terminal 2 — frontend:

```bash
cd web
npm install
npm run dev
# Web: http://localhost:3000  (API default http://localhost:8080,
# ganti lewat web/.env.local: NEXT_PUBLIC_API_URL=...)
```

## Cara 2 — Docker Compose (laptop/VPS)

```bash
cp .env.example .env   # lalu ganti JWT_SECRET & kata sandi MySQL di .env
docker compose up -d --build
# Web http://localhost:3000 · API http://localhost:8080 · MySQL localhost:3306
```

Nilai env Compose dibaca dari `.env` di akar repo lewat interpolasi
`${VAR:-default}` di `docker-compose.yml` — jangan lagi mengedit nilai
inline di berkas compose. Urutan start: MySQL sehat (healthcheck) →
API: migrasi otomatis → seed idempoten (flag `-seed`) → server →
API sehat (healthcheck `/api/v1/health`) → web. Alamat API untuk
browser dipasok dari `API_PUBLIC_URL` (`.env`) sebagai argumen build
`NEXT_PUBLIC_API_URL`; kode web menormalkan akhiran `/api/v1`, jadi
bentuk origin polos pun diterima. Langkah lengkap & catatan VPS/HP:
**PANDUAN.md §3–§4**. Status: paket ini SUDAH dijalankan & dibuktikan
ulang lewat Podman di VM pengembangan (daemon Docker murni tidak
tersedia di sana) pada skema v6 — volume kosong → migrasi+seed →
health, login, dashboard kanonik, matriks peran, web 200, dan seed
idempoten pada `up` kedua (PENJELASAN_KODE.md §21; riwayat putaran
sebelumnya §15–§16). Skema sejak itu maju ke v11; migrasi baru
diterapkan otomatis saat API start sehingga pola boot-nya tidak
berubah.

## Akun Contoh (Seed)

Semua akun contoh memakai kata sandi default yang sama:

> **inventrack123** — DEFAULT, **wajib diganti** sebelum production
> (hash bcrypt disimpan di tabel `users`; sejak M4 kata sandi & akun
> dikelola Super Admin lewat menu Organisasi & Unit / `PUT /users/{id}`).

| Email | Peran | Cakupan |
|---|---|---|
| superadmin@inventrack.local | Super Admin | Semua unit, semua aksi |
| bagas@inventrack.local | Admin Inventaris | Semua unit (Bagas Saputra) |
| dewi@inventrack.local | Pimpinan / Kepala Unit | Semua unit, persetujuan |
| andi@inventrack.local | Auditor | Semua unit, **read-only** |
| sari@inventrack.local | Admin Unit | Hanya unit Keuangan & Umum |
| rizky@inventrack.local | Pegawai | Hanya unit Operasional, baca + ajukan |

Data contoh: 16 aset kanonik prototipe (total nilai perolehan Rp258.950.000,
nilai buku Rp115.343.750), 7 jenis stok habis pakai, 5 unit kerja,
7 ruangan + 2 gudang (dengan zona/rak), 5 kategori, 5 vendor.

> **Mode SaaS:** keenam akun di atas kini milik perusahaan #1
> (PT Nusantara Karya) dan peran "Super Admin" bernama **Owner**.
> Di atasnya ada akun **Master** platform `master@inventrack.local`
> (sandi sama, wajib diganti) yang mengelola paket langganan,
> token Midtrans/Google, dan monitoring semua perusahaan lewat
> panel `/platform`. Lihat PANDUAN §12.

## Konfigurasi Backend (environment)

| Variabel | Default | Keterangan |
|---|---|---|
| `PORT` | 8080 | Port HTTP API |
| `DB_DRIVER` | mysql | `mysql` (utama) atau `sqlite` (hanya tes cepat) |
| `DB_DSN` | inventrack@tcp(localhost:3306)/inventrack_db | DSN MySQL / path SQLite |
| `JWT_SECRET` | (dev) | Kunci tanda tangan JWT — ganti di production |
| `JWT_TTL_HOURS` | 12 | Masa berlaku token |
| `SEED` | false | `true` → jalankan seeder setelah migrasi (cara utama: `cmd/seed`) |
| `UPLOAD_DIR` | uploads | Folder berkas bukti unggahan (di luar DB) |
| `CORS_ORIGIN` | http://localhost:3000 | Origin frontend yang diizinkan |
| `PLATFORM_SECRET_KEY` | (dev) | Kunci enkripsi token platform (Midtrans/Google) di DB — ganti di production |
| `APP_PUBLIC_URL` | http://localhost:3000 | URL publik web — basis redirect selesai-login Google |
| `GOOGLE_REDIRECT_BASE` | (APP_PUBLIC_URL) | Basis URL callback Google bila API beda origin dari web |

## Verifikasi Cepat

```bash
curl http://localhost:8080/api/v1/health
curl -X POST http://localhost:8080/api/v1/auth/login \
  -d '{"email":"bagas@inventrack.local","kata_sandi":"inventrack123"}'
cd backend && go test ./...   # termasuk tes nilai buku kanonik
go run ./cmd/migrate version  # versi skema saat ini (terakhir: 11)

# Regresi gabungan penuh M1–M5 + Paket Dinamis + RBAC Dinamis
# + SaaS multi-tenant/billing/Google/tiket + branding per
# perusahaan + audit akun & statis (database uji inventrack_test,
# dikembalikan ke seed murni sesudahnya — 917 pemeriksaan; audit
# akun 2026-11-02: 917/917 lulus + uji browser alur akun 10/10,
# 0 error konsol aplikasi):
bash scripts/e2e.sh
```

Endpoint M2 (semua di bawah `/api/v1`, wajib JWT): `POST /evidence`
(multipart, field `berkas`), `GET /evidence?kode_aset=…`,
`GET /evidence/{id}/file`, `POST|GET /goods-receipts`,
`POST /goods-receipts/{id}/register`, `GET /stocks`,
`GET /labels/pending`, `GET /items/{id}/label`,
`POST /items/{id}/label/verify`, `POST /items/{id}/label/temp`,
`POST|GET /basts`, `GET /basts/{id}/print`,
`POST|GET /loans`, `GET /loans/{id}`, `POST /loans/{id}/approve`
(Pimpinan), `POST /loans/{id}/checkout`, `POST /loans/{id}/return`.

Endpoint M3: `GET /approvals?status=&jenis=`, `GET /approvals/{id}`,
`POST /approvals/{id}/decide` (Pimpinan/Super Admin; pengusul sendiri
→ 403 pemisahan tugas), `POST|GET /mutations`, `GET /mutations/{id}`,
`POST /mutations/{id}/execute`, `GET /mutations/{id}/print` (BA Mutasi),
`POST|GET /disposals`, `GET /disposals/{id}/print` (BA Penghapusan),
`GET /vendors`, `POST|GET /maintenance`,
`POST /maintenance/{id}/close`, `GET /maintenance/warranty`
(pengelompokan garansi dari pengaturan `garansi.ambang_hari`,
bawaan 90/30/7 hari), `GET /maintenance/costs`.
Aturan jenjang kini PENGATURAN (lihat Endpoint Paket Dinamis):
penghapusan bawaan 2 jenjang; mutasi bertambah 1 jenjang bila total
nilai buku ≥ ambang (bawaan Rp25.000.000); peminjaman bawaan 1 jenjang
— semua berjalan lewat mesin pengajuan generik yang sama (peminjaman
yang dibuat punya `pengajuan_id`). Rencana jenjang adalah SNAPSHOT di
baris pengajuan: perubahan pengaturan hanya berlaku untuk pengajuan
baru.

Endpoint M4: `POST|GET /opname`, `GET /opname/{id}`,
`POST /opname/{id}/mark`, `POST /opname/{id}/finalize`,
`GET /opname/{id}/print` (BA Opname; opname dipimpin Auditor — satu-
satunya modul tulis Auditor, termasuk unggah bukti `ref_tipe=opname`),
`GET /reports/kib|dbr|semester|penyusutan` + `/print` masing-masing,
`GET /notifications`, `POST /notifications/{id}/read`,
`POST /notifications/check`, `GET|PUT /notifications/settings`,
`GET /scan?kode=`, `POST /scan/lapor-rusak`, `GET /floorplan`,
`GET /documents`, `GET /master`,
`POST|PUT|DELETE /master/{categories|units|vendors|stocks|buildings|floors|rooms|warehouses|zones}`
(hapus berpengaman → 403/422 beralasan bila masih dipakai),
`GET|POST /users`, `PUT /users/{id}` (khusus Super Admin).

Endpoint Paket Dinamis (skema v5): `GET /settings` (Super Admin,
Admin Inventaris, Pimpinan — mengembalikan definisi lengkap dari
registri + nilai efektif + nilai bawaan + placeholder sah),
`PUT /settings` (HANYA Super Admin; body objek datar
`{"kunci": "nilai"}`; nilai tak sah/kunci asing → 422; setiap
perubahan tercatat sebagai log `SETTINGS_UPDATE` berisi lama → baru).
Kunci: `approval.threshold_nilai_tinggi` (bawaan 25000000),
`approval.jenjang_peminjaman|mutasi|penghapusan` (1/1/2, rentang
1–3), `org.nama|kop_teks|alamat|telepon|email` (kop semua dokumen
cetak), `notif.template_persetujuan_menunggu|peminjaman_terlambat|stok_menipis|garansi_mendekati`
(placeholder tak dikenal ditolak saat simpan),
`garansi.ambang_hari` (bawaan "90,30,7"). Desain lengkap:
PENJELASAN_KODE.md bab 16.
Catatan migrasi: komentar di berkas `.sql` migrasi **tidak boleh
mengandung titik koma** — runner memisah pernyataan pada `;`.
