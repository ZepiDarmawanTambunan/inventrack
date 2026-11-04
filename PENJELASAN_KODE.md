# Penjelasan Kode InvenTrack (Milestone 1–5)

Dokumen ini menjelaskan **bagaimana kode InvenTrack tersusun dan kenapa** —
peta folder, tanggung jawab tiap lapisan, dua alur data ujung-ke-ujung,
daftar endpoint, dan keputusan desain penting. Ditulis agar siapa pun
(termasuk Zepi sebagai pemilik produk) bisa menelusuri kode tanpa menebak.

---

## 1. Gambaran Besar

```
Browser (Next.js + zustand)          Backend Go (Gin + GORM)             Database
─────────────────────────            ──────────────────────              ────────
Halaman ──► Store (zustand) ──► lib/api.ts ──HTTP/JSON+JWT──► Handler ──► Service ──► Repository ──► GORM ──► MySQL 8 (utama)
(Gin)                                                                                                    SQLite (tes saja)
```

Dua keputusan bentuk yang memengaruhi semuanya:

1. **Backend berlapis Handler → Service → Repository.** Setiap permintaan
   berjalan satu arah ke bawah; tidak ada lapisan yang melompati tetangganya.
2. **Frontend berpola Halaman → Store → API client.** Halaman tidak pernah
   memanggil `fetch` sendiri; semua lewat `lib/api.ts` dan state global
   dikelola zustand.

---

## 2. Peta Folder Backend (`backend/`)

```
backend/
├── cmd/
│   ├── server/main.go          Titik masuk API: migrasi → (seed bila -seed) → rakit lapisan → Gin
│   ├── migrate/main.go         Perintah migrasi terpisah: up | down | version
│   └── seed/main.go            Perintah seeder terpisah (idempoten)
├── migrations/                 Berkas migrasi .sql berversi (gaya golang-migrate) + embed.FS
│   ├── 000001_init_schema.up/down.sql      Skema fondasi M1
│   ├── 000002_m2_siklus_aset.up/down.sql   Bukti, GR, BAST, peminjaman
│   ├── 000003_m3_persetujuan.up/down.sql   Persetujuan, mutasi, penghapusan, perawatan, garansi
│   └── 000004_m4_audit_laporan.up/down.sql Opname, notifikasi, peran tambahan, penanggung jawab lokasi
├── internal/
│   ├── config/config.go        Konfigurasi environment + Validate() (gagal cepat)
│   ├── database/
│   │   ├── database.go         Buka koneksi GORM (MySQL utama, SQLite tes)
│   │   ├── migrate.go          Runner migrasi berversi (schema_migrations)
│   │   └── seed.go             Seeder data contoh kanonik (16 aset, 6 pengguna, dst.)
│   ├── models/                 Struct bersama + tag GORM + konstanta 6 peran
│   │   ├── models.go           Inti M1–M3 (barang, bukti, GR, BAST, pinjaman, pengajuan, mutasi, penghapusan, tiket)
│   │   └── m4.go               Opname, notifikasi, laporan, data master lokasi, scan
│   ├── repository/             SATU-SATUNYA lapisan yang berbicara ke DB (GORM)
│   │   ├── user_repo.go        users & units
│   │   ├── item_repo.go        items, kategori, lokasi (ruangan+gudang), stok
│   │   ├── log_repo.go         activity_logs (append-only)
│   │   ├── m2_repo.go          evidence, goods_receipts, basts, loans
│   │   ├── m3_repo.go          approvals (+actions), mutations, disposals, maintenance, vendors
│   │   └── m4_repo.go          opname, notifications, master lokasi (gedung/lantai/ruangan/gudang/zona)
│   ├── service/                Aturan bisnis (tanpa HTTP, tanpa query)
│   │   ├── auth_service.go     Login (bcrypt) & penerbitan JWT
│   │   ├── item_service.go     Kode otomatis, gerbang bukti, koreksi beralasan
│   │   ├── dashboard_service.go Agregat dashboard dihitung dari data
│   │   ├── evidence_service.go Unggahan berkas bukti + validasi tipe/ukuran
│   │   ├── cycle_service.go    GR, pelabelan, BAST, peminjaman (gerbang bukti)
│   │   ├── approval_service.go Mesin persetujuan berjenjang generik + pemisahan tugas (M3)
│   │   ├── m3_service.go       Keputusan terpusat, mutasi, penghapusan, perawatan (M3)
│   │   ├── m4_service.go       Opname, laporan, denah, dokumen, scan (M4)
│   │   ├── master_service.go   Data master berpengaman + manajemen pengguna (M4)
│   │   └── notif_service.go    Mesin notifikasi outbox + pemicu berkala (M4)
│   ├── handler/                Terjemahan HTTP Gin ⇄ service
│   │   ├── handler.go          Auth, inventaris, dashboard, log (M1)
│   │   ├── m2_handler.go       Bukti, GR, label, BAST (+cetak), peminjaman (M2)
│   │   ├── m3_handler.go       Persetujuan, mutasi (+cetak BA), penghapusan (+cetak BA), perawatan (M3)
│   │   └── m4_handler.go       Opname (+cetak BA), laporan (+cetak), notifikasi, scan, denah, dokumen, master, pengguna (M4)
│   ├── middleware/middleware.go Middleware Gin: Auth JWT, peran, read-only Auditor, CORS
│   ├── router/router.go        Engine Gin: grup /api/v1 + penjagaan route
│   └── util/                   JWT HS256, format respons JSON, rumus nilai buku
│       ├── jwt.go  response.go  finance.go  util_test.go
├── Dockerfile
└── go.mod                      gin v1.12.0 · gorm v1.31.2 · driver mysql/sqlite v1.6.0
```

### Tanggung jawab tiap lapisan

| Lapisan | Boleh | Tidak boleh |
|---|---|---|
| **Handler** | Baca body/path/query, panggil service, tentukan status HTTP | Aturan bisnis, SQL |
| **Service** | Validasi & aturan bisnis, orkestrasi repo, tulis log aktivitas | Tahu HTTP (header/status), menulis SQL |
| **Repository** | Menjalankan query GORM, memetakan hasil → struct | Keputusan bisnis (mis. "boleh/tidak") |
| **Middleware** | Menjaga gerbang: token sah? peran boleh? Auditor menulis? | Mengubah data |
| **Util** | Fungsi murni bersama (JWT, Rupiah di frontend, nilai buku) | Mengakses DB/HTTP |

Kenapa dipisah begini? Karena aturan seperti *"foto nameplate wajib hanya
bila barang bernomor seri"* cukup ditulis **satu kali** di service — dan
otomatis berlaku untuk semua pemanggil API (web, nanti mobile), bukan
disebar di tombol-tombol UI.

---

## 3. Peta Folder Frontend (`web/`)

```
web/
├── app/
│   ├── layout.tsx              Kerangka HTML + metadata
│   ├── globals.css             Design system ringkas (putih bersih, aksen oranye)
│   ├── page.tsx                Akar situs → redirect ke /dashboard
│   ├── login/page.tsx          Halaman login (tersambung API)
│   ├── dashboard/page.tsx      Dashboard: angka dari GET /dashboard
│   ├── inventaris/page.tsx     Tabel + filter + form Tambah Barang Lama + Detail & galeri bukti
│   ├── gudang/page.tsx         Stok habis pakai + form Penerimaan (GR) + lanjutkan draf registrasi
│   ├── label/page.tsx          Antrean Menunggu Pelabelan, label/QR, verifikasi & label sementara
│   ├── bast/page.tsx           Daftar BAST + form (gerbang foto) + tautan halaman cetak
│   ├── peminjaman/page.tsx     Pengajuan, persetujuan, keluar/kembali + banding foto
│   ├── persetujuan/page.tsx    Antrean pengajuan generik + keputusan jenjang (M3)
│   ├── migrasi/page.tsx        Batch mutasi + foto verifikasi + eksekusi + cetak BA (M3)
│   ├── penghapusan/page.tsx    Usulan penghapusan + foto pemusnahan + cetak BA (M3)
│   ├── perawatan/page.tsx      Tiket servis + pengingat garansi + ringkasan biaya (M3)
│   ├── opname/page.tsx         Sesi opname, daftar periksa, finalisasi & cetak BA (M4)
│   ├── laporan/page.tsx        KIB, DBR, semesteran, penyusutan + cetak (M4)
│   ├── notifikasi/page.tsx     Kotak notifikasi per peran + pengaturan pemicu (M4)
│   ├── scan/page.tsx           Scan QR kamera + fallback ketik kode + lapor rusak (M4)
│   ├── denah/page.tsx          Denah gedung/lantai/ruangan & gudang dari data nyata (M4)
│   ├── dokumen/page.tsx        Registry dokumen terbit + tautan cetak (M4)
│   ├── master/page.tsx         CRUD data master berpengaman (M4)
│   └── organisasi/page.tsx     Struktur unit + manajemen pengguna Super Admin (M4)
├── components/AppShell.tsx     Sidebar 18 menu sesuai prototipe + penjaga login sisi klien
├── components/EvidenceUpload.tsx Komponen unggah bukti (dipakai semua modul M2+)
├── lib/api.ts                  Klien API: satu pintu semua panggilan backend
│                               (api M1–M2, apiM3 untuk M3, apiM4 untuk M4), tipe TypeScript, format Rupiah
├── store/auth.ts               Store zustand: token + profil pengguna (persist)
├── Dockerfile  package.json  tsconfig.json  next.config.js
```

Sejak M4 seluruh 18 menu sidebar adalah modul nyata — tidak ada
placeholder di mana pun (riwayat: di M2–M3 menu yang belum dibangun
sempat tampil sebagai placeholder berlabel jujur, kini semuanya aktif).

---

## 4. Alur Data #1 — Login

1. **Halaman login** (`app/login/page.tsx`) mengumpulkan email + kata sandi,
   memanggil `login()` di **store auth** (`store/auth.ts`).
2. Store memanggil `api.login()` di **lib/api.ts** →
   `POST /api/v1/auth/login`.
3. **Router** meneruskan ke `Handler.Login` (route publik, tanpa JWT).
4. Handler menerjemahkan JSON menjadi panggilan
   `AuthService.Login(email, sandi)`.
5. Service meminta `UserRepo.FindByEmail` (SQL `SELECT ... FROM users`),
   lalu membandingkan sandi dengan **bcrypt**
   (`bcrypt.CompareHashAndPassword`) — sandi asli tidak pernah disimpan.
6. Cocok → service menandatangani **JWT** (`util.SignJWT`, HMAC-SHA256)
   berisi `sub` (id), nama, peran, dan `unit_id`. Baris log `LOGIN` ditulis
   lewat `LogRepo`.
7. Token kembali ke browser; store menyimpannya (persist di localStorage)
   dan melampirkannya sebagai `Authorization: Bearer …` pada semua
   panggilan berikutnya. Router mengganti halaman ke `/dashboard`.
8. Pada setiap route terproteksi, **middleware Auth** memverifikasi tanda
   tangan & masa berlaku token dan menempelkan klaim pengguna ke context —
   handler/service tinggal membaca "siapa yang meminta".

Kegagalan di langkah 5 (email tak dikenal/sandi salah/akun nonaktif)
menghasilkan error yang sama ("email atau kata sandi salah", HTTP 401) —
disengaja, agar tidak membocorkan email mana yang terdaftar.

## 5. Alur Data #2 — Tambah Barang Lama

1. Di **halaman inventaris**, pengguna ber-peran pencatat mengisi form
   (nama, kategori, lokasi, nilai, keadaan nomor seri, dua centang bukti
   foto) lalu `api.createItem()` mengirim `POST /api/v1/items` + JWT.
2. **Middleware** memeriksa berurutan: token sah (`Auth`) → bukan Auditor
   yang menulis (`WriteGuard`) → peran termasuk pencatat
   (`RequireRoles`: Super Admin / Admin Inventaris / Admin Unit).
   Pegawai & Pimpinan berhenti di sini dengan 403.
3. **Handler** mem-parse JSON menjadi `CreateItemInput`.
4. **Service** (`ItemService.Create`) menerapkan aturan bisnis:
   - **Gerbang bukti**: foto keseluruhan wajib; foto nameplate wajib hanya
     bila `keadaan_seri = "ya"` (wajib-bersyarat). Foto label aset *tidak*
     diminta — label baru lahir setelah barang ada (menghindari paradoks
     label dari tahap desain). *(M1: bukti dicatat sebagai flag boolean
     penanda petugas; unggahan berkas aslinya dibangun di M2.)*
   - Kategori & lokasi harus dikenal; **Admin Unit** hanya boleh mencatat
     untuk unitnya sendiri (lokasi menentukan unit barang).
   - **Kode otomatis**: `ItemRepo.MaxCodeSuffix("ELK")` membaca nomor urut
     terbesar kode `INV-ELK-%`, lalu kode baru = `INV-ELK-0017`, dst.
   - Status awal selalu **"Menunggu Pelabelan"** — tahap ke-3 siklus hidup
     aset prototipe (Penerimaan → Registrasi → **Pelabelan** → Verifikasi →
     Penempatan).
5. `ItemRepo.Insert` menjalankan `INSERT INTO items …`; service menulis
   log `CREATE` ke `activity_logs`.
6. Respons 201 berisi barang lengkap — sudah diperkaya service dengan
   **nilai buku** (`util.NilaiBuku`: garis lurus, umur ekonomis per
   kategori, identik dengan rumus prototipe), nama lokasi & nama unit.
7. Halaman menampilkan pemberitahuan hijau "Barang tersimpan: INV-ELK-…"
   dan memuat ulang tabel dari API.

**Edit barang** berjalan serupa, plus dua aturan: field `alasan` **wajib**
(422 bila kosong), dan service menyusun daftar perubahan
*"field: sebelum → sesudah"* dari data lama vs baru untuk disimpan di log —
inilah fondasi audit trail koreksi data.

**Dashboard** tidak menyimpan angka apa pun: `DashboardService` membaca
seluruh item (yang lolos cakupan unit pengguna), menjumlahkan nilai
perolehan & nilai buku per kategori/kondisi/status, memilih daftar "perlu
perhatian" (kondisi bukan Baik / status Perbaikan / Menunggu Pelabelan),
dan stok yang di bawah minimum. Angka prototipe yang dulu tidak konsisten
tidak akan terulang karena tidak ada angka yang diketik tangan.

---

## 6. Daftar Endpoint Milestone 1

| Method & Path | Akses | Keterangan |
|---|---|---|
| `GET /api/v1/health` | Publik | Cek server hidup |
| `POST /api/v1/auth/login` | Publik | `{email, kata_sandi}` → `{token, user}` |
| `GET /api/v1/auth/me` | Login | Profil pengguna berjalan |
| `GET /api/v1/items` | Login | Daftar barang; filter `?q=&kategori=&status=&lokasi=&unit_id=`; otomatis dibatasi cakupan unit |
| `GET /api/v1/items/{id}` | Login | Detail barang (+nilai buku); 403 bila di luar cakupan unit |
| `POST /api/v1/items` | Pencatat | Tambah barang lama (kode otomatis, gerbang bukti) |
| `PUT /api/v1/items/{id}` | Pencatat | Edit; `alasan` wajib; perubahan tercatat di log |
| `GET /api/v1/dashboard` | Login | Agregat terhitung dari data |
| `GET /api/v1/logs` | Login | Log aktivitas terbaru (`?limit=`) |
| `GET /api/v1/locations` | Login | Ruangan + gudang untuk dropdown |
| `GET /api/v1/categories` | Login | Kategori + prefiks kode |
| `GET /api/v1/units` | Login | Unit kerja |

Format respons seragam: sukses `{"data": …}`, gagal `{"error": "…"}`.
Kode status yang dipakai: 200/201 sukses, 400 JSON rusak, 401 belum/invalid
login, 403 peran/cakupan melarang, 404 tidak ditemukan, 422 aturan bisnis
tidak terpenuhi (gerbang bukti / alasan kosong).

---

## 7. Peran, Cakupan Unit & Pemisahan Tugas (fondasi M1)

Enam peran dari prototipe ditegakkan di tiga titik:

1. **Middleware peran** (`RequireRoles`) — siapa boleh *menulis* inventaris.
2. **WriteGuard** — Auditor benar-benar read-only di semua route.
3. **Cakupan unit di service/repository** — klaim `unit_id` dari token
   diteruskan sebagai filter wajib (`ScopeUnitID`) untuk Admin Unit &
   Pegawai; ia *tidak* bisa dilewati dari query string karena scope
   diterapkan terpisah dari filter yang dipilih pengguna. Super Admin, Admin
   Inventaris, Pimpinan, dan Auditor ber-`unit_id` kosong = semua unit.

Aturan ini menyiapkan fondasi milestone berikutnya tanpa perubahan skema:
persetujuan berjenjang & pemisahan tugas (pengusul ≠ penyetuju) akan
menambah tabel pengajuan + pemeriksaan peran di service, memakai pola
log & middleware yang sama.

## 8. Keputusan Desain Penting

- **Kenapa berlapis?** Agar aturan bisnis terpusat & dapat diuji (service
  bisa dites tanpa HTTP), SQL tidak bocor ke mana-mana, dan mengganti mesin
  DB tidak menyentuh logika.
- **Kenapa JWT?** Stateless: server tidak menyimpan sesi, cocok untuk web
  sekarang dan aplikasi mobile nanti; peran & unit ikut di dalam token
  sehingga middleware murah. Konsekuensinya: token tidak bisa dicabut
  sebelum kedaluwarsa — dimitigasi masa berlaku pendek (12 jam).
- **Kenapa SQLite + MySQL?** MySQL adalah target utama & deployment.
  Di M1 VM pengembangan belum memiliki MySQL sehingga fondasi diverifikasi
  lewat SQLite; sejak M2 MySQL 8 lokal VM dipakai untuk SEMUA verifikasi
  (jalur dev & uji resmi adalah MySQL). SQLite dipertahankan hanya
  sebagai penolong tes cepat lewat `DB_DRIVER=sqlite` — bukan jalur
  deployment, dan datanya tidak pernah dipakai di deployment.
- **Kenapa kode barang dibuat di service, bukan DB auto-increment biasa?**
  Kode inventaris punya makna (prefiks kategori + urut 4 digit) dan harus
  unik per kategori — logika itu aturan bisnis, bukan urusan penyimpanan.
- **Kenapa seed terpisah & idempoten?** `database.Seed` hanya berjalan bila
  tabel pengguna kosong, berisi data kanonik prototipe agar angka dashboard
  bisa diverifikasi persis (16 aset; Rp258.950.000; Rp115.343.750).
- **Batas M1 yang disengaja:** bukti foto berupa flag (bukan unggahan
  berkas), belum ada modul GR/BAST/peminjaman/persetujuan/opname, dan
  belum ada manajemen pengguna dari UI (akun dikelola Super Admin via data).
  Semua itu milestone berikutnya di atas fondasi ini.

## 9. Cara Memverifikasi (yang sudah dijalankan untuk M1)

```bash
cd backend && go build ./... && go vet ./... && go test ./...
# go test memeriksa: total nilai buku 16 aset = Rp115.343.750 & JWT round-trip

# Jalankan server (SQLite) lalu:
curl -X POST localhost:8080/api/v1/auth/login \
  -d '{"email":"sari@inventrack.local","kata_sandi":"inventrack123"}'
# Sari (Admin Unit) hanya melihat 5 barang unit Keuangan & Umum;
# Andi (Auditor) mendapat 403 saat POST /items.
cd ../web && npm install && npm run build   # route /, /login, /dashboard, /inventaris
```

---

## 10. Milestone 2 — Siklus Aset Inti

Empat modul baru, semuanya mengikuti pola lama: Handler Gin →
Service (semua aturan) → Repository GORM. Yang berubah dari M1 hanyalah
mesinnya (Gin untuk HTTP, GORM untuk data — lihat Bab 11); kontrak API
(format `{"data": …}` / `{"error": …}` dan kode status) tidak berubah.

### 10.1 Unggahan bukti nyata (`evidence_service.go`)

M1 mencatat bukti sebagai flag boolean. M2 menggantinya dengan berkas
asli untuk semua alur baru:

- `POST /api/v1/evidence` menerima multipart (field `berkas`) + konteks
  `ref_tipe` (items/goods_receipts/basts/loans), `ref_id` (kode aset /
  nomor PO / nomor GR), `jenis` bukti, dan `kode_aset`.
- **Berkas disimpan di folder `UPLOAD_DIR` (default `uploads/`) di luar
  database.** Database (`evidence_files`) hanya menyimpan metadata:
  jenis bukti, nama & path berkas, tipe konten, ukuran, petugas, waktu,
  kode aset. Alasan: foto/dokumen besar dan cepat membengkak sebagai
  BLOB; metadata cukup untuk gerbang bukti, galeri, dan audit.
- Validasi di service: foto (JPG/PNG/WebP) maks **10 MB**, dokumen PDF
  maks **20 MB**; tipe lain ditolak 422.
- *Watermark* pada tahap ini berupa **label metadata** (kolom `watermark`
  pada respons: `KODE ASET • PETUGAS • WAKTU`) — cukup untuk menelusuri
  bukti; menggambar watermark visual ke piksel foto adalah pekerjaan
  terpisah yang sengaja tidak dilakukan agar unggahan tetap ringan.
- Urutan pakai di semua modul: **unggah bukti dulu, buat transaksi
  sesudahnya** — service transaksi memeriksa keberadaan bukti itu
  (`RequireKind`) sebagai gerbang. Satu fungsi gerbang, dipakai GR,
  BAST, label, dan peminjaman.

### 10.2 Alur data #3 — Penerimaan → Draf Registrasi (ujung ke ujung)

1. Petugas mengunggah `foto_penerimaan` + `surat_jalan` dengan
   `ref_id` = nomor PO (dan `foto_kerusakan` bila ada yang ditolak).
2. `POST /goods-receipts` — `CycleService.CreateReceipt` menjalankan
   gerbang bukti di atas, memvalidasi jumlah (diterima + ditolak ≤
   dipesan), lalu menghitung sisa: sisa > 0 → status PO **"Belum
   Tuntas"** (penerimaan sebagian/bertahap; sisa tercatat menyusul).
3. Cabang hasil:
   - `jenis = habis_pakai` → `ItemRepo.AddStockQty` menambah stok tepat
     sejumlah **diterima baik** (yang ditolak tidak masuk stok).
   - `jenis = aset_baru` → GR menjadi **draf registrasi**: tidak ada
     aset yang langsung lahir, agar kode inventaris tetap dibuat lewat
     satu jalur (ItemService).
4. `POST /goods-receipts/{id}/register` — `RegisterFromReceipt`
   meneruskan data terbawa (kategori, gudang tujuan sebagai lokasi awal,
   pengirim + nomor PO sebagai sumber perolehan, foto penerimaan sebagai
   foto keseluruhan) ke `ItemService.CreateFromDraft`. Aset lahir
   berstatus "Menunggu Pelabelan" dan nomor GR disimpan di kolom
   **`gr_ref`** — benang merah yang tampil di Detail Barang, sehingga
   aset apa pun bisa ditelusuri balik ke penerimaan & PO asalnya.
5. Setiap tahap menulis log aktivitas (`RECEIPT`, `REGISTRASI_DRAF`).

### 10.3 Pelabelan & verifikasi

- `GET /labels/pending` mendaftar aset "Menunggu Pelabelan";
  `GET /items/{id}/label` memberi data label (kode + `qr_payload` =
  teks kode aset untuk digambar menjadi QR saat dicetak).
- `POST /items/{id}/label/verify`: wajib ada bukti `foto_label` untuk
  aset itu → status menjadi **"Siap Digunakan"**; foto itu otomatis
  muncul di galeri bukti Detail Barang (`GET /evidence?kode_aset=…`).
- `POST /items/{id}/label/temp`: fallback **label sementara tulis
  tangan** berkode aset (temuan review prototipe) — barang ditandai
  `label_temp`, status tetap menunggu sampai label cetak diverifikasi.

### 10.4 BAST (satu jalur)

`POST /basts` hanya menerima jenis `penyerahan` dan `mutasi` — jenis
pinjam/kembali ditolak tegas agar tidak ada pencatatan ganda (peminjaman
punya modul sendiri). Gerbang: bukti `foto_kondisi_bast` dan
`foto_seri_bast` untuk aset itu wajib ada, tanpa keduanya **422** dengan
pesan yang menyebut bukti yang kurang. Nomor BAST otomatis
(`BAST-<tahun>-<urut 4 digit>`); efeknya penanggung jawab berpindah ke
penerima (dan lokasi/unit berpindah untuk mutasi). Halaman cetak resmi
tersedia di `GET /basts/{id}/print` (HTML sederhana siap Ctrl+P).

### 10.5 Alur data #4 — Peminjaman → Pengembalian (ujung ke ujung)

1. `POST /loans` (Pegawai boleh mengajukan): status **Menunggu
   Persetujuan**; barang berstatus Dipinjam/Menunggu Pelabelan ditolak.
2. `POST /loans/{id}/approve` oleh Pimpinan/Super Admin — **persetujuan
   dasar satu tingkat, ditandai sebagai fondasi M3**; persetujuan
   berjenjang penuh & pemisahan tugas pengusul≠penyetuju adalah M3.
3. `POST /loans/{id}/checkout`: wajib bukti `foto_keluar` → **BAST
   peminjaman terbit otomatis**, status pinjaman "Dipinjam", status
   barang "Dipinjam".
4. `POST /loans/{id}/return`: wajib bukti `foto_masuk` — tanpa foto
   masuk pengembalian **ditolak 422**, karena foto inilah pembandingnya.
   Status pinjaman "Kembali", barang kembali "Tersedia", dan
   **keterlambatan dihitung** dari tanggal rencana (`hari_terlambat`).
5. `GET /loans/{id}` mengembalikan detail + kedua bukti untuk tampilan
   **sebelum vs sesudah** di halaman Peminjaman.

### 10.6 Endpoint Milestone 2

| Method & Path | Akses | Keterangan |
|---|---|---|
| `POST /api/v1/evidence` | Pencatat | Unggah berkas bukti (multipart, field `berkas`) |
| `GET /api/v1/evidence?kode_aset=&ref_tipe=&ref_id=` | Login | Galeri bukti per aset / per rujukan |
| `GET /api/v1/evidence/{id}/file` | Login | Unduh berkas bukti asli |
| `POST /api/v1/goods-receipts` | Pencatat | Catat penerimaan (gerbang foto penerimaan + surat jalan) |
| `GET /api/v1/goods-receipts` | Login | Riwayat penerimaan + status PO |
| `POST /api/v1/goods-receipts/{id}/register` | Pencatat | Lanjutkan draf registrasi → aset (gr_ref tersimpan) |
| `GET /api/v1/stocks` | Login | Stok habis pakai per gudang |
| `GET /api/v1/labels/pending` | Login | Antrean "Menunggu Pelabelan" |
| `GET /api/v1/items/{id}/label` | Login | Data label + payload QR |
| `POST /api/v1/items/{id}/label/verify` | Pencatat | Verifikasi foto label → "Siap Digunakan" |
| `POST /api/v1/items/{id}/label/temp` | Pencatat | Label sementara tulis tangan |
| `POST /api/v1/basts` | Pencatat | Terbitkan BAST penyerahan/mutasi (gerbang 2 foto) |
| `GET /api/v1/basts` | Login | Daftar BAST |
| `GET /api/v1/basts/{id}/print` | Login | Halaman cetak BAST (HTML) |
| `POST /api/v1/loans` | Pencatat + Pegawai | Ajukan peminjaman |
| `GET /api/v1/loans` · `GET /api/v1/loans/{id}` | Login | Daftar & detail (foto keluar/masuk) |
| `POST /api/v1/loans/{id}/approve` | Pimpinan, Super Admin | Persetujuan dasar (fondasi M3) |
| `POST /api/v1/loans/{id}/checkout` | Pencatat | Keluarkan barang (foto keluar wajib, BAST terbit) |
| `POST /api/v1/loans/{id}/return` | Pencatat | Terima pengembalian (foto masuk wajib) |

---

## 11. Struktur Proyek & Migrasi Modern (termasuk refaktor Gin + GORM)

### 11.1 Pembagian kerja tiga alat

| Alat | Mengelola | Tidak mengelola |
|---|---|---|
| **Gin** | HTTP: routing grup `/api/v1`, middleware, binding JSON/multipart, status code | Aturan bisnis, akses data |
| **GORM** | Akses data di repository: query, Preload relasi, insert/update | Skema (dilarang AutoMigrate), aturan bisnis |
| **Berkas .sql berversi** | Skema database: satu-satunya sumber kebenaran struktur | Data (data contoh urusan seeder) |

Kenapa skema tidak diserahkan ke AutoMigrate GORM? Karena AutoMigrate
menebak perubahan dari struct: tidak ada riwayat versi, tidak ada jalur
turun (down), dan perubahan destruktif bisa terjadi diam-diam. Migrasi
berversi membuat setiap perubahan skema eksplisit, bisa di-review per
berkas, tercatat di `schema_migrations`, dan bisa diturunkan satu langkah.

### 11.2 Migrasi berversi (gaya golang-migrate)

- Letak: `backend/migrations/`, penamaan `NNNNNN_nama.up.sql` /
  `NNNNNN_nama.down.sql` (saat ini `000001_init_schema`,
  `000002_m2_siklus_aset`, `000003_m3_persetujuan`,
  `000004_m4_audit_laporan` — versi skema akhir **4**).
- Berkas disematkan ke biner lewat `embed.FS` (`migrations.go`), jadi
  perintah migrasi & server selalu membawa skema yang sama dengan kode.
- Runner ringkas sendiri di `internal/database/migrate.go` (tanpa
  dependensi berat): membaca versi dari `schema_migrations`
  (version + dirty), menerapkan yang belum jalan berurutan, menandai
  dirty selama satu berkas berjalan — bila gagal di tengah, keadaan
  dirty tertinggal dan migrasi berikutnya menolak jalan sampai diperiksa,
  sama seperti perilaku golang-migrate.
- Menjalankan: `go run ./cmd/migrate up|down|version` (satu `down` =
  turun tepat satu versi), `make migrate`, atau otomatis saat server
  start (untuk dev). Di docker-compose, MySQL membuat database kosong
  dan migrasi berjalan saat API menyala.
- **Menambah migrasi baru**: buat pasangan berkas bernomor berikutnya,
  tulis perubahan di `.up.sql` dan pembatalannya di `.down.sql`, jangan
  pernah mengedit berkas yang sudah terlanjur diterapkan di database
  mana pun.
- Dialek berkas adalah **MySQL** (target utama). Untuk SQLite (hanya
  tes cepat), runner menerjemahkan terbatas (`adaptDialect`:
  auto-increment & BIGINT) — dan default berbentuk ekspresi berkurung
  (`DEFAULT ('…')`, `DEFAULT (CURRENT_TIMESTAMP)`) dipakai agar sah di
  kedua mesin. Status SQLite sekarang: **bukan jalur dev/verifikasi**,
  hanya penolong tes lokal cepat; seluruh verifikasi M2 dijalankan
  terhadap MySQL asli.

### 11.3 Migrasi ≠ seed

Migrasi mengelola **struktur saja** dan tidak pernah berisi data.
Data contoh kanonik prototipe diisi oleh **seeder terpisah**
(`internal/database/seed.go`) yang dipanggil perintah `go run
./cmd/seed` (atau flag `-seed` di server / `SEED=true`). Seeder
**idempoten**: hanya berjalan bila tabel pengguna kosong, sehingga
aman dijalankan berulang dan tidak menimpa data nyata.

### 11.4 Struktur proyek final & konvensi

Struktur mengikuti konvensi proyek Go standar: `cmd/` berisi titik
masuk tipis (server, migrate, seed — masing-masing hanya merakit),
`internal/` berisi aplikasi (config, database, models, repository,
service, handler, middleware, router, util), `migrations/` di tingkat
backend karena ia milik skema, dan di akar repo ada `Makefile`
(`make migrate|seed|run-api|run-web|test|fmt`) serta `.env.example`
lengkap. Konfigurasi divalidasi di awal (`config.Validate`) agar
kesalahan env gagal cepat; logging memakai `log/slog` terstruktur
sederhana; error bisnis selalu dibungkus `service.ErrValidasi` →
422, di luar cakupan → 403, konsisten di semua handler Gin.

### 11.5 Catatan kinerja GORM (anti N+1)

Relasi dibaca dengan disiplin: `Item → Category` memakai **Preload**
(satu query tambahan untuk seluruh daftar, bukan satu query per baris);
filter atas nama kategori memakai **JOIN yang disengaja**; daftar
lokasi & stok disusun dari dua query join gabungan (ruangan+gudang,
stok+nama gudang), bukan query per baris. Nama lokasi & unit pada Item
diisi sekali dari hasil join/service, bukan lazy-load per item.

### 11.6 Verifikasi M2 (yang sudah dijalankan)

```bash
# Fondasi: MySQL 8.0.44 lokal — migrasi dari DB kosong → versi 2,
# down satu langkah → 1, up lagi → 2; seed → 16 aset & 6 pengguna.
# Regresi M1 (semua hijau): login salah 401; /me; 16 item; dashboard
# 258950000 / 115343750; tambah INV-ELK-0017 (Menunggu Pelabelan);
# gerbang bukti 422; edit wajib alasan + log diff "sebelum → sesudah";
# Sari tepat 5 item & 403 lintas unit; Rizky & Andi POST 403.
# M2 (semua hijau, terhadap MySQL):
#  - penerimaan habis pakai sebagian: dipesan 10, diterima 6, ditolak 1
#    → stok Kertas A4 42→48 (tepat +6), status PO "Belum Tuntas", sisa 3;
#  - penerimaan aset baru → draf registrasi → aset dengan gr_ref benar
#    & status Menunggu Pelabelan;
#  - unggah foto label → verifikasi → status "Siap Digunakan";
#    label sementara tercatat untuk INV-ELK-0013;
#  - BAST tanpa foto wajib → 422; dengan foto → terbit, penanggung jawab
#    barang berubah; halaman cetak memuat nomor BAST;
#  - peminjaman Pegawai → disetujui Pimpinan → checkout tanpa foto 422,
#    dengan foto keluar → Dipinjam + BAST terbit → pengembalian tanpa
#    foto masuk 422, dengan foto → Kembali, terlambat ≥1 hari terhitung,
#    barang kembali Tersedia; detail memuat foto keluar & masuk;
#  - peran: Auditor menulis 403; Pegawai membuat BAST 403.
# Frontend: npm run build lolos; uji asap /, /login, /dashboard,
# /inventaris, /gudang, /label, /bast, /peminjaman → 200 (akar 307).
# Data & berkas uji dibersihkan; inventrack_db berakhir pada seed murni.
```

## 12. Milestone 3 — Persetujuan Berjenjang, Mutasi, Penghapusan, Perawatan

Skema: migrasi `000003_m3_persetujuan` (versi akhir **3**) menambah tabel
`approvals` + `approval_actions`, `mutations` + `mutation_items`,
`disposals`, `maintenance_tickets`, kolom `items.warranty_until`
(tanggal akhir garansi), dan `loans.approval_id`. AutoMigrate tetap
tidak dipakai — semua lewat berkas .sql berversi seperti sebelumnya.

### 12.1 Model persetujuan generik & mesin jenjangnya

Satu tabel `approvals` melayani SEMUA jenis pengajuan (kolom `jenis`:
Peminjaman | Mutasi | Penghapusan | Serah Terima; `ref_tipe`/`ref_id`
menunjuk entitas pemiliknya). Setiap pengajuan menyimpan pemohon, total
nilai buku objeknya, jenjang berjalan (`stage`/`stages_total`), peran
penanggung jenjang, dan status. Setiap KEPUTUSAN dicatat sebagai baris
`approval_actions` (jenjang, oleh siapa, peran, keputusan, catatan) —
jadi "siapa menyetujui di jenjang berapa" selalu bisa diaudit, di luar
log aktivitas umum.

Mesinnya adalah `ApprovalEngine` di `service/approval_service.go`
(fungsi murni keadaan: `Buat` & `Putuskan`), sedangkan efek samping ke
entitas pemilik diatur `M3Service.PutuskanPengajuan`:

| Jenis | Jenjang | Efek persetujuan FINAL | Efek penolakan |
|---|---|---|---|
| Peminjaman | 1 (Pimpinan) | loan "Disetujui" → checkout M2 boleh jalan | loan "Ditolak", barang tetap Tersedia |
| Mutasi | 1; **2 bila total nilai buku ≥ Rp25.000.000** (`AmbangNilaiTinggi`) | batch "Disetujui" → boleh dieksekusi | batch "Ditolak" |
| Penghapusan | **selalu 2** (Pimpinan → Super Admin) | BA Penghapusan terbit, barang "Dihapuskan" | usulan "Ditolak" |

Aturan jenjang ditulis SATU kali di `TahapanPersetujuan(jenis, nilai)`
(dan diuji unit di `approval_service_test.go`): jenjang akhir pada
pengajuan multi-jenjang hanya boleh diputus Super Admin (persetujuan
akhir); jenjang lain boleh diputus Pimpinan maupun Super Admin.
Menyetujui di jenjang bukan-akhir menaikkan jenjang; menolak di jenjang
mana pun menutup pengajuan dan **wajib beralasan** (alasan tersimpan di
`reject_reason`). Persetujuan dasar peminjaman M2 resmi digantikan:
pengajuan peminjaman kini melahirkan baris `approvals` saat dibuat
(`CycleService.CreateLoan` memanggil `Engine.Buat`), dan endpoint lama
`POST /loans/{id}/approve` mendelegasikan ke mesin yang sama.

### 12.2 Pemisahan tugas ditegakkan di service — kenapa bukan di UI

`ApprovalEngine.Putuskan` memeriksa, SEBELUM peran: bila
`applicant_id == id pemanggil`, keputusan ditolak dengan error
`ErrTerlarang` (→ HTTP 403) berpesan "Pemisahan tugas: pengusul tidak
dapat menyetujui/menolak usulannya sendiri…". Ini sengaja bukan aturan
tampilan: UI memang menyembunyikan & mengunci tombol untuk pengajuan
sendiri (halaman Persetujuan menandainya "Pemisahan tugas"), tetapi
penegakan yang sesungguhnya di service berlaku untuk semua pemanggil
API. Kasus ujinya persis contoh prototipe APR-2026-013: pengusul
mencoba memutus usulannya sendiri. Konsekuensi yang disadari: usulan
milik Super Admin hanya dapat difinalkan Super Admin LAIN (di jenjang
akhir) — bila organisasi cuma punya satu Super Admin, pengajuan itu
perlu akun Super Admin kedua, bukan pengecualian aturan.

Satu gerbang tambahan diletakkan tepat sebelum keputusan final
penghapusan dikonsumsi (`M3Service.PutuskanPengajuan`): untuk alasan
"Rusak Berat" & "Dijual / Lelang", foto pemusnahan/lelang
(`foto_pemusnahan` pada usulan) wajib sudah terunggah — bila belum,
keputusan final ditolak 422 TANPA menghanguskan persetujuan jenjang
sebelumnya, petugas mengunggah, lalu memutus lagi.

### 12.3 Alur mutasi ditelusuri ujung-ke-ujung

1. Admin membuat batch `POST /mutations` (banyak barang, satu lokasi
   tujuan): service menolak barang berstatus Dihapuskan/Dipinjam/Dalam
   Perbaikan & barang yang sudah di tujuan; total nilai buku dihitung;
   batch "Menunggu Persetujuan" + pengajuan generik terbit bersamaan.
2. Keputusan mengalir lewat mesin §12.1. **Eksekusi sebelum status
   batch "Disetujui" ditolak 422** — inilah gerbang yang di prototipe
   dicatat sebagai "urusan development".
3. `POST /mutations/{id}/execute`: service memeriksa foto verifikasi
   penempatan (`foto_verifikasi_mutasi`, per barang, pada rujukan batch)
   untuk SEMUA barang lebih dulu — satu saja kurang, tidak ada barang
   yang berpindah (tidak ada eksekusi separuh). Lalu lokasi & unit tiap
   barang berpindah, nomor **Berita Acara Mutasi `BAM-<tahun>-NNNN`**
   terbit (cetak HTML di `GET /mutations/{id}/print`), dan perpindahan
   SETIAP barang ditulis ke log aktivitas (`MUTATION_MOVE`).

### 12.4 Alur penghapusan & aturan status "Dihapuskan"

1. `POST /disposals`: alasan harus salah satu dari lima (Rusak Berat,
   Hilang, Usang, Tidak Ekonomis Diperbaiki, Dijual / Lelang) dan foto
   kondisi terakhir (`foto_kondisi_terakhir` pada aset) wajib ada.
   Nilai buku barang dipotret ke usulan saat itu juga (snapshot).
2. Dua jenjang berjalan (§12.1); di jenjang akhir berlaku gerbang foto
   pemusnahan bersyarat (§12.2).
3. Final → nomor **Berita Acara Penghapusan `BAH-<tahun>-NNNN`** terbit
   (cetak HTML di `GET /disposals/{id}/print`) dan status barang menjadi
   **"Dihapuskan"**. Baris barang TIDAK dihapus dari tabel: detail,
   riwayat, dan log-nya tetap tertelusur. Aturan agregatnya ditegakkan
   di `DashboardService`: barang "Dihapuskan" dilewati dari total aset,
   total nilai perolehan/buku, rincian per kategori/kondisi/status, dan
   daftar perlu perhatian — ia bukan lagi aset aktif, hanya arsip.
   (Terverifikasi: menghapus INV-FUR-0012 menurunkan total aset 16 → 15
   dan nilai perolehan tepat sebesar nilai barang itu.)

### 12.5 Perawatan/servis & gerbang buktinya

Tiket (`maintenance_tickets`, nomor `SRV-<tahun>-NNN`) dibuka dengan
gerbang foto sebelum (`foto_sebelum` pada aset) dan memilih vendor dari
tabel Data Master `vendors`. Selama tiket aktif, status barang menjadi
"Dalam Perbaikan" — status sebelumnya disimpan di
`item_status_before` agar penutupan memulihkan status PERSIS seperti
semula (bukan tebakan "Siap Digunakan"). Penutupan tiket (`POST
/maintenance/{id}/close`) bergerbang tiga lapis pada rujukan
`maintenance/<no tiket>`: foto sesudah **dan** invoice vendor wajib;
khusus jenis `kalibrasi`, sertifikat kalibrasi juga wajib — kekurangan
satu saja → 422 dan tiket tetap terbuka. Biaya penutupan tercatat di
tiket dan diagregasi per barang (`GET /maintenance/costs`) sebagai
laporan biaya perawatan sederhana yang juga dirujuk Detail Barang.

Pengingat garansi membaca kolom `items.warranty_until`:
`GET /maintenance/warranty` mengembalikan aset yang garansinya sudah
habis atau berakhir ≤ 90 hari, dikelompokkan **Habis / 7 hari / 30 hari
/ 90 hari** — halaman Perawatan menampilkannya sebagai lencana peringatan
di bagian atas. Seeder memberi contoh tanggal garansi pada 4 aset
(termasuk INV-ELK-0007 untuk kelompok 90 hari).

### 12.6 Endpoint Milestone 3

| Method & Path | Akses | Keterangan |
|---|---|---|
| `GET /api/v1/approvals?status=&jenis=` | Login | Antrean pengajuan generik |
| `GET /api/v1/approvals/{id}` | Login | Detail pengajuan + riwayat keputusan per jenjang |
| `POST /api/v1/approvals/{id}/decide` | Pimpinan / Super Admin | `{setuju, catatan}` — pemisahan tugas di service (403 untuk usulan sendiri) |
| `GET /api/v1/mutations`, `GET /api/v1/mutations/{id}` | Login | Daftar & detail batch mutasi |
| `POST /api/v1/mutations` | Pencatat | Buat batch + pengajuan persetujuan |
| `POST /api/v1/mutations/{id}/execute` | Pencatat | Eksekusi (wajib Disetujui + foto verifikasi per barang) |
| `GET /api/v1/mutations/{id}/print` | Login | Berita Acara Mutasi (HTML cetak) |
| `GET /api/v1/disposals` | Login | Daftar usulan penghapusan |
| `POST /api/v1/disposals` | Pencatat | Usulkan penghapusan (foto kondisi terakhir wajib) |
| `GET /api/v1/disposals/{id}/print` | Login | Berita Acara Penghapusan (HTML cetak) |
| `GET /api/v1/vendors` | Login | Vendor perawatan dari Data Master |
| `GET /api/v1/maintenance?status=` | Login | Daftar tiket perawatan |
| `POST /api/v1/maintenance` | Pencatat | Buka tiket (foto sebelum wajib) |
| `POST /api/v1/maintenance/{id}/close` | Pencatat | `{biaya}` — foto sesudah + invoice (+ sertifikat utk kalibrasi) wajib |
| `GET /api/v1/maintenance/warranty` | Login | Garansi habis / mendekati habis 90/30/7 hari |
| `GET /api/v1/maintenance/costs` | Login | Ringkasan biaya perawatan per barang |

### 12.7 Verifikasi M3 (yang sudah dijalankan)

```bash
# Migrasi di MySQL 8.0.44 lokal: DB kosong → up v3; down → v2 (tabel M3
# hilang, kolom garansi hilang); up lagi → v3 bersih; seed → 16 aset.
# inventrack_db (utama) juga dinaikkan v2 → v3; angka kanonik utuh.
# Skrip E2E terhadap inventrack_test: 77 pemeriksaan, 0 gagal, urutan:
#   (1) regresi kanonik SEBELUM skenario: dashboard 16 / 258950000 /
#       115343750;
#   (2) pemisahan tugas: Super Admin menyetujui usulannya sendiri → 403
#       "Pemisahan tugas…" di jenjang 1 DAN jenjang akhir; Bagas (peran
#       bukan pemutus) → 403; Dewi memutus usulan orang lain → boleh;
#   (3) penghapusan INV-FUR-0012 (Rusak Berat): jenjang 1 Dewi → belum
#       final & barang belum berubah; final Super Admin tanpa foto
#       pemusnahan → 422; unggah → BA BAH-2026-0001 terbit, barang
#       "Dihapuskan", dashboard 15 aset & perolehan 257100000, cetak BA
#       memuat nomor BAH;
#   (4) mutasi INV-ELK-0011: eksekusi tanpa persetujuan → 422; Dewi
#       setujui (1 jenjang, nilai buku Rp1.700.000 < ambang) → eksekusi
#       tanpa foto → 422; unggah foto verifikasi → lokasi berpindah ke
#       r-keuangan, BA BAM-2026-0001, log per barang tercatat;
#   (5) peminjaman lewat mesin penuh: tolak tanpa alasan → 422; ditolak
#       Dewi → barang tetap Tersedia; pengajuan baru disetujui →
#       checkout/return bergerbang foto seperti M2 sampai Kembali;
#   (6) perawatan: buka tanpa foto sebelum → 422; tutup tanpa foto
#       sesudah → 422, tanpa invoice → 422, lengkap → biaya Rp350.000
#       tercatat & status barang pulih; kalibrasi tanpa sertifikat →
#       422, lengkap → tertutup; garansi memuat kelompok 7/30/90 hari.
# Frontend: npm run build lolos (route baru /persetujuan /migrasi
# /penghapusan /perawatan); uji asap semua route → 200 (akar 307).
# Data & berkas uji dibersihkan; kedua database berakhir pada seed murni.
```

---

## 13. Milestone 4 — Audit/Opname, Laporan, Notifikasi, Scan QR, Data Master & Pengguna

M4 menutup seluruh menu prototipe: tidak ada lagi placeholder di
sidebar. Empat berkas inti baru: `internal/models/m4.go`,
`internal/repository/m4_repo.go`, `internal/service/m4_service.go`
(opname, laporan, denah, dokumen, scan) + `master_service.go` (data
master & pengguna), `internal/service/notif_service.go` (mesin
notifikasi), dan `internal/handler/m4_handler.go`.

### 13.1 Migrasi 000004 — dan satu jebakan runner

`migrations/000004_m4_audit_laporan.up.sql` menambah:
`users.extra_role` (peran tambahan), `rooms.custodian` &
`warehouses.custodian` (penanggung jawab lokasi untuk DBR), tabel
`opname_sessions` + `opname_items` (sesi audit & daftar periksa), dan
`notifications` + `notification_settings` (outbox & pengaturan pemicu).
Down-nya membuang semuanya dengan aman. **Tidak ada tabel dokumen dan
tidak ada tabel laporan** — keduanya disusun/dihitung saat diminta
(lihat 13.3 & 13.6).

Jebakan yang benar-benar terjadi saat M4: runner migrasi internal
memisah pernyataan SQL pada karakter `;`. Sebuah **komentar** yang
mengandung titik koma (`-- … Fonnte/SMTP; status …`) memotong
pernyataan di tengah komentar dan migrasi gagal sintaks. Aturannya
sejak itu: komentar di berkas migrasi tidak boleh mengandung `;`.

### 13.2 Stock Opname — sesi DRAF lintas shift & tindak lanjut lewat mesin persetujuan

Modelnya dua tabel. `opname_sessions` adalah kepala sesi: nomor
`OPN-<tahun>-<urut>`, judul, cakupan (lokasi / unit / semua), tanggal,
pemimpin, status `Draf | Final`, dan nomor BA `BAO-<tahun>-<urut 4>`
yang terbit saat finalisasi. `opname_items` adalah **daftar periksa**:
satu baris per barang yang dibuat sebagai *snapshot* saat sesi dibuat
(barang berstatus "Dihapuskan" tidak ikut). Hasil periksa per baris:
`Ditemukan | Tidak Ditemukan | Selisih Kondisi`, plus kondisi
ditemukan, catatan, bukti, dan **nama pemeriksa per baris**.

Konsekuensi desainnya:

- **Draf tersimpan & berganti petugas.** Sesi tidak dikunci ke
  pembuatnya; setiap baris mencatat siapa yang memeriksanya, jadi
  pekerjaan yang terputus dilanjutkan petugas/shift lain — termasuk
  finalisasi oleh orang yang berbeda dari pembuat sesi (terverifikasi
  E2E: dibuat Auditor, difinalisasi Admin Inventaris).
- **Gerbang bukti.** Barang "Tidak Ditemukan" wajib punya bukti
  `foto_lokasi_kosong` (ref `opname`/nomor sesi/kode aset) — tanpa
  itu penandaan ditolak 422. "Selisih Kondisi" wajib menyebut kondisi
  yang ditemukan, dan kondisi barang ikut diperbarui dengan log
  sebelum→sesudah.
- **Selisih TIDAK disesuaikan diam-diam.** Saat finalisasi, setiap
  selisih menjadi tindak lanjut resmi: barang tidak ditemukan →
  usulan penghapusan alasan **Hilang**; selisih kondisi **Rusak
  Berat** → usulan penghapusan alasan **Rusak Berat**. Keduanya dibuat
  sebagai baris `disposals` + pengajuan lewat **mesin persetujuan
  M3** (`ApprovalEngine.Buat`, dua jenjang) — bukan jalur paralel.
  Pengusul tindak lanjut adalah petugas yang memfinalisasi BA
  (penandatangan berita acara); riwayat barang & log aktivitas
  mencatat rantai opname → usulan → keputusan.
- **Auditor memimpin.** Auditor read-only global (WriteGuard), dengan
  dua pengecualian sempit yang disengaja: jalur `/api/v1/opname`
  dikecualikan dari WriteGuard, dan unggah bukti `POST /evidence`
  diizinkan bagi Auditor **hanya bila `ref_tipe=opname`** (diperiksa
  dari form multipart di middleware) — tanpa itu gerbang foto lokasi
  kosong tidak akan pernah bisa dipenuhi pemimpin audit. Rute opname
  sendiri tetap dibatasi peran (Auditor/Admin Inventaris/Admin Unit/
  Super Admin); modul lain tetap tertutup bagi Auditor.

### 13.3 Laporan resmi — dihitung dari data, tidak ada angka simpanan

Empat laporan di `M4Service` adalah query + hitungan saat diminta,
selalu menghormati cakupan unit pemanggil:

- **KIB** — seluruh aset aktif per kategori (filter opsional) dengan
  total nilai perolehan & nilai buku; totalnya identik dengan
  agregat dashboard karena sumber & rumus yang sama.
- **DBR** — per ruangan/gudang: daftar barang di lokasi itu +
  penanggung jawab. Penanggung jawab diambil dari kolom
  `custodian` lokasi (data master); bila kosong, dipakai modus
  penanggung jawab barang-barang di lokasi itu.
- **Semesteran/Rekap** — posisi per kategori & kondisi, plus gerak
  periode dari tabel pemiliknya: penerimaan (GR), mutasi tereksekusi,
  penghapusan ber-BA terbit, peminjaman baru.
- **Penyusutan** — rincian garis lurus per barang memakai rumus yang
  sama persis dengan `util.NilaiBuku` (perolehan ÷ umur ekonomis
  kategori, akumulasi dibatasi nilai perolehan): perolehan, per-tahun,
  tahun pakai, akumulasi, nilai buku, sisa umur.

Setiap laporan punya rute `/print` yang merender HTML bersih mandiri
(kop PT Nusantara Karya, tabel, tanda tangan) untuk dicetak/disimpan
PDF dari browser — pola yang sama dengan cetak BA M2/M3.

### 13.4 Notifikasi — outbox tercatat & batas kejujurannya

`NotifService` memisahkan **peristiwa** dari **pengiriman**:

- `Pengirim` adalah antarmuka pengiriman kanal. Satu-satunya
  implementasi sekarang `OutboxPengirim`: kanal `internal` langsung
  berstatus **"Tercatat"** (muncul di halaman Notifikasi penerima);
  kanal `whatsapp`/`email` berstatus **"Menunggu Pengiriman"**.
- **Kejujuran status:** pengiriman WhatsApp/Email NYATA belum ada —
  belum ada kredensial Fonnte/SMTP dari pemilik sistem, jadi tidak
  ada kode yang berpura-pura mengirim. Baris "Menunggu Pengiriman"
  adalah antrean outbox yang siap diambil implementasi `Pengirim`
  sungguhan (Fonnte/SMTP) nanti tanpa mengubah pemicu.
- **Pemicu** mengikuti prototipe (`DaftarPemicu`): persetujuan
  menunggu (email → Pimpinan + Super Admin, dipancarkan
  `ApprovalEngine.Buat` untuk SEMUA jenis pengajuan), peminjaman
  terlambat, stok menipis/habis, garansi mendekati habis, jadwal
  perawatan, jadwal opname, laporan rusak. Penerima dinyatakan per
  PERAN; daftar notifikasi pengguna menampilkan baris untuk perannya.
- **Pengaturan** per pemicu (toggle aktif + kanal) disimpan di
  `notification_settings`, dibuat malas (lazy) dari `DaftarPemicu`
  saat pertama dibaca — bukan urusan seeder. `Emit` memeriksa toggle
  sebelum menulis baris; toggle mati = pemicu berhenti total.
- **Anti-banjir:** pemeriksaan berkala (`PeriksaPemicu`, dipanggil
  saat daftar notifikasi dibaca dan lewat `POST /notifications/check`)
  men-dedupe per jenis+judul per hari (`ExistsToday`) — stok yang
  sama tidak mengisi outbox berulang kali dalam sehari.

### 13.5 Scan QR — satu kode aset, aksi dihitung server

Payload QR label M2 adalah **kode aset** itu sendiri, jadi scan tidak
butuh format khusus: `GET /api/v1/scan?kode=…` mencari barang
(cakupan unit tetap berlaku — memindai barang di luar unit sendiri
ditolak), lalu server menghitung **aksi yang sah untuk peran
pemanggil**: `detail` (semua), `ajukan_pinjam` (semua), `lapor_rusak`
(bukan Auditor), `verifikasi_label` (peran pencatat, hanya saat
barang "Menunggu Pelabelan"), `tandai_opname` (bila ada sesi Draf
yang memuat barang itu). Frontend tidak menebak hak akses — ia hanya
menampilkan aksi dari server, sehingga Pegawai tidak pernah melihat
aksi admin.

Halaman `/scan` memakai kamera `getUserMedia` + `BarcodeDetector`
bila browser mendukung; **jalur ketik/tempel kode aset selalu
tersedia** sebagai fallback yang pasti jalan. Aksi **Lapor Rusak**
disengaja ringan: mencatat log aktivitas + notifikasi internal ke
Admin Inventaris, **tanpa mengubah data barang** — tindak lanjutnya
(tiket perawatan dll.) tetap keputusan petugas, bukan efek samping
scan.

### 13.6 Denah, Dokumen, Data Master & Manajemen Pengguna

- **Denah** (`GET /floorplan`) menyusun gedung → lantai → ruangan
  dari data lokasi nyata + jumlah barang per lokasi; gudang tampil
  dengan zona/rak & kapasitasnya. Klik ruangan membuka Data
  Inventaris terfilter (`/inventaris?lokasi=<kode>` — halaman
  inventaris kini membaca parameter itu sebagai filter awal).
- **Dokumen** (`GET /documents`) adalah *registry* yang disusun dari
  tabel pemilik dokumen: BAST terbit, BA Mutasi & BA Penghapusan yang
  nomornya sudah terbit, BA Opname final, plus empat laporan —
  masing-masing dengan tautan cetaknya. Tidak ada tabel dokumen
  terpisah yang bisa tidak sinkron.
- **Data Master** (`MasterService` + `MasterRepo`): CRUD kategori,
  unit kerja, vendor, jenis stok, gedung, lantai, ruangan, gudang,
  dan zona. Pola prototipe ditegakkan sebagai **hapus berpengaman**:
  kategori yang dipakai barang, unit yang dipakai
  pengguna/ruangan/barang, vendor yang dirujuk tiket, stok berjumlah
  > 0, gedung berlantai, lantai beru ruangan, ruangan/gudang yang
  berisi barang/stok — semua **ditolak 422 dengan alasan eksplisit**
  ("…masih berisi N barang; migrasikan dulu…"). Tulis master hanya
  Super Admin & Admin Inventaris.
- **Manajemen pengguna** hanya untuk Super Admin (`GET/POST /users`,
  `PUT /users/{id}`; peran lain 403): tambah pengguna (bcrypt, sandi
  ≥ 8, email unik), ubah peran/unit/aktif, nonaktifkan (akun nonaktif
  ditolak saat login), dan ganti sandi. Inilah penutup **catatan
  M3**: kini Super Admin dapat membuat akun Super Admin kedua, dan
  usulan milik Super Admin pertama dapat difinalkan Super Admin lain
  (terverifikasi E2E sampai BA Penghapusan terbit).
- **Peran tambahan** (`users.extra_role`): satu orang boleh memegang
  peran kedua untuk unit kecil (mis. Admin Unit merangkap Pimpinan).
  Peran tambahan diakui di tiga tempat: klaim JWT (`extra_role`),
  `RequireRoles`, dan mesin persetujuan (`Putuskan` memeriksa peran
  utama lalu peran tambahan). **Pemisahan tugas tidak ikut
  digabung**: ia memeriksa *identitas* pengusul sebelum peran apa
  pun, jadi peran ganda tidak pernah menjadi jalan menyetujui usulan
  sendiri.

### 13.7 Endpoint M4 (semua di bawah `/api/v1`, wajib JWT)

Opname: `POST|GET /opname`, `GET /opname/{id}`, `POST /opname/{id}/mark`,
`POST /opname/{id}/finalize`, `GET /opname/{id}/print` (BA Opname).
Laporan: `GET /reports/kib|dbr|semester|penyusutan` + masing-masing
`/print`. Notifikasi: `GET /notifications`,
`POST /notifications/{id}/read`, `POST /notifications/check`,
`GET|PUT /notifications/settings` (PUT hanya Super Admin/Admin
Inventaris). Scan: `GET /scan?kode=`, `POST /scan/lapor-rusak`.
Lainnya: `GET /floorplan`, `GET /documents`, `GET /master`,
`POST|PUT|DELETE /master/{categories|units|vendors|stocks|buildings|floors|rooms|warehouses|zones}`,
`GET|POST /users`, `PUT /users/{id}` (khusus Super Admin).

Halaman web baru: `/opname`, `/laporan`, `/notifikasi`, `/scan`,
`/denah`, `/dokumen`, `/master`, `/organisasi` — sidebar 18 menu,
seluruhnya modul nyata.

### 13.8 Verifikasi M4 (yang sudah dijalankan)

```bash
# Migrasi MySQL 8.0.44: DB kosong → up v4; down → v3 bersih; up → v4
# bersih (dirty=false setiap langkah). inventrack_db v3 → v4 menyusul
# dengan data kanonik utuh.
# Skrip E2E terhadap inventrack_test: 65 pemeriksaan, 0 gagal:
#   (1) regresi kanonik sebelum skenario: 16 / 258950000 / 115343750;
#   (2) opname: sesi Auditor atas r-rapat (4 barang) → finalisasi dini
#       422; "Tidak Ditemukan" tanpa foto lokasi kosong 422 → unggah →
#       lolos; 1 selisih kondisi Rusak Berat; finalisasi oleh petugas
#       LAIN (draf lintas shift) → BAO terbit memuat selisih; tindak
#       lanjut = 2 usulan penghapusan lewat mesin M3 (Hilang & Rusak
#       Berat), bukan penyesuaian diam-diam;
#   (3) laporan: total KIB == dashboard; DBR r-rapat == inventaris
#       ruangan itu (4) + penanggung jawab dari master; penyusutan
#       INV-ELK-0001 cocok hitungan manual (4.625.000/th, akumulasi
#       13.875.000, buku 4.625.000, sisa 1 th); 4 cetakan HTML bersih;
#   (4) notifikasi: toggle stok_menipis MATI → periksa pemicu → nol
#       baris; dinyalakan → baris whatsapp "Menunggu Pengiriman" untuk
#       Admin Inventaris; persetujuan menunggu → baris email untuk
#       Pimpinan; lapor rusak → baris internal "Tercatat";
#   (5) scan: Pegawai memindai INV-ELK-0001 → barang benar, aksi
#       pinjam + lapor rusak, TANPA aksi admin; barang luar unit
#       ditolak cakupan;
#   (6) master: tambah ruangan 201; hapus ruangan berisi 4 barang →
#       422 berpengaman; hapus ruangan kosong lolos; Admin Unit
#       menulis master → 403;
#   (7) pengguna & penutupan M3: non-Super-Admin membuat pengguna →
#       403; Super Admin membuat Super Admin kedua; usulan penghapusan
#       Super Admin pertama: jenjang 1 oleh Pimpinan, pemfinal sendiri
#       → 403 pemisahan tugas, Super Admin KEDUA memfinalkan → BA
#       Penghapusan terbit; pengguna berperan tambahan (Admin Unit +
#       Pimpinan/Kepala Unit) dapat memutus jenjang Pimpinan; akun
#       dinonaktifkan → login ditolak; dashboard akhir konsisten 14
#       aset & semesteran mencatat 2 penghapusan.
# Backend: go build/vet/test & gofmt bersih. Frontend: npm run build
# lolos (21 route); uji asap 19 route sidebar+login → 200 semua, nol
# placeholder. Data & berkas uji dibersihkan; kedua database berakhir
# pada seed murni v4.
```

---

## 14. Milestone 5 — Penutup: Regresi Gabungan, Perbaikan Sisa, Paket Deployment

M5 tidak menambah fitur. Isinya: menyatukan seluruh pengujian
milestone sebelumnya menjadi satu skrip yang bisa dijalankan ulang,
membereskan sisa-sisa kecil yang tercatat selama M1–M4, memvalidasi
paket deployment sejauh yang bisa dilakukan tanpa Docker, dan
memfinalkan dokumentasi (dokumen ini + `PANDUAN.md` untuk pengguna).

### 14.1 Skrip regresi gabungan `scripts/e2e.sh`

Skenario E2E M1–M4 sebelumnya dijalankan per milestone lalu dibuang.
M5 menyatukannya menjadi **`scripts/e2e.sh`** (146 pemeriksaan,
16 kelompok S1–S16) yang meniru pola yang sama setiap kali dijalankan:

1. Membangun biner server/migrate/seed sendiri ke folder sementara.
2. **Mereset database `inventrack_test`** (turun migrasi ke versi 0 →
   naik ke versi 4 → seed) — database utama `inventrack_db` tidak
   pernah disentuh skrip ini.
3. Menyalakan server uji di port sendiri (default 18099) dengan folder
   uploads sementara & `JWT_SECRET` khusus uji.
4. Menjalankan pemeriksaan HTTP asli (curl + jq) per kelompok:
   keamanan & auth, kanonik M1, perbaikan diff log, keamanan unggahan,
   penerimaan & draf registrasi, pelabelan, BAST, pengguna & Super
   Admin kedua, peminjaman penuh lewat persetujuan, mutasi,
   penghapusan dua jenjang + pemisahan tugas, perawatan & kalibrasi,
   opname & tindak lanjutnya, laporan, notifikasi outbox, scan QR,
   data master & konsistensi kode status.
5. Mematikan server dan **mengembalikan DB uji ke seed murni**
   (kecuali `KEEP=1` untuk debug).

Hasil jalan final M5: **146/146 pemeriksaan lulus, 0 gagal** — angka
ini mencakup regresi silang antar-milestone (mis. total KIB harus
identik dengan agregat dashboard SETELAH rangkaian mutasi &
penghapusan berjalan), bukan sekadar pengulangan uji lama.

Satu-satunya kegagalan selama pengembangan skrip adalah asersi yang
salah tulis di skrip itu sendiri (bentuk detail peminjaman adalah
`{peminjaman, foto_keluar, foto_masuk}`), bukan cacat aplikasi —
diperbaiki di skrip dan jalan ulang bersih.

### 14.2 Perbaikan sisa M1–M4 — status satu per satu

**(a) Diff log "status: … → (kosong)" — DIPERBAIKI.**
Di `ItemService.Update`, daftar perubahan dulu dihitung dari input
mentah, padahal field opsional (`status`, `kondisi`) diperlakukan
"kosong = tidak dikirim, pertahankan nilai lama" saat menyusun data
baru. Akibatnya edit yang tidak mengirim status tercatat seolah
mengubah status menjadi kosong. Sekarang nilai efektif dihitung
terlebih dahulu (guard yang sama dipakai untuk diff maupun data),
dan diff memakai nilai efektif itu. Terverifikasi di skrip regresi
(S2): edit tanpa field status → log bersih dari baris hantu &
"(kosong)"; edit DENGAN status eksplisit → tetap tercatat
"Menunggu Pelabelan → Disimpan".

**(b) Aturan komentar migrasi tanpa `;` — DIPATUHI SEMUA.**
Pemeriksaan menyeluruh atas 8 berkas `000001`–`000004` (up & down):
tidak ada komentar yang mengandung titik koma. Aturan ini kini juga
tertulis di `PANDUAN.md` §7 untuk penulis migrasi berikutnya.

**(c) Konsistensi kode status buat/ubah — KONSISTEN, tanpa perubahan.**
Audit semua handler: pembuatan sumber daya baru selalu **201**
(items, evidence, GR, register draf, BAST, loans, mutations,
disposals, maintenance, opname, users, master POST, lapor rusak),
perubahan/aksi selalu **200** (PUT semua modul, decide, approve,
checkout, return, execute, close, mark, finalize, read, check),
penghapusan master **200**. Endpoint master memang sudah memakai
pembantu `saveStatus` (201 buat / 200 ubah). Skrip regresi kini
mengunci perilaku ini dengan asersi eksplisit pada POST/PUT users
& master (S7 & S16) agar tidak diam-diam berubah.

**(d) Keamanan dasar — TERUJI di skrip (S1 & S3).**
`ParseJWT` memverifikasi tanda tangan HMAC & masa berlaku: token
kedaluwarsa bertanda tangan sah → 401; token dirusak → 401. Tanpa
token, tujuh grup route contoh (items, goods-receipts, approvals,
opname, reports, master, users) → 401 menyeluruh — seluruh grup
`/api/v1` memang di belakang middleware `Auth` yang sama. Unggahan:
tipe di luar daftar (.txt) → 422, foto 11 MB → 422 (batas foto
10 MB / dokumen 20 MB ditegakkan di service). CORS menjawab hanya
origin terkonfigurasi (`CORS_ORIGIN`) dan tidak memantulkan origin
asing — keduanya diasersi dari header respons.

**(e) Responsivitas & tampilan — DIPERIKSA + 1 perbaikan kecil.**
Metode (jujur soal alat): VM ini tidak memiliki peramban headless,
jadi pemeriksaan dilakukan dengan (i) audit statis CSS & struktur
AppShell, dan (ii) uji asap build production (semua route 200).
Temuan: grid statistik `auto-fit minmax(210px, 1fr)` membungkus
dengan aman; tabel selalu di dalam `.table-wrap { overflow-x: auto }`
sehingga halaman tidak melebar; `.content { min-width: 0 }` mencegah
ledakan grid; modal `max-height: 92dvh` + gulir internal; breakpoint
tunggal ≤860px melipat shell & form dua kolom menjadi satu kolom.
Satu kelemahan nyata ditemukan & diperbaiki: pada ≤860px, 18 item
menu sidebar tertumpuk vertikal mendorong konten jauh ke bawah —
sekarang menu menjadi **strip horizontal yang bisa digeser**
(`.sidebar nav` flex + `overflow-x: auto`, item `nowrap`) di dalam
blok media yang sama. Keterbatasan: tanpa peramban sungguhan,
pengukuran overflow per piksel pada lebar tertentu tidak dilakukan
di tahap ini — pola CSS di atas adalah penjaminnya, dan pola
pengujian visual prototipe (7 lebar × 20 menu) tetap menjadi acuan
bila nanti ada perubahan tampilan besar.

### 14.3 Validasi paket Docker Compose — tanpa Docker

VM pengembangan **tidak memiliki Docker** (`docker: command not
found`), jadi `docker compose up` TIDAK pernah dijalankan dan tidak
diklaim terverifikasi jalan. Yang dilakukan sebagai gantinya:

- **Sintaks & struktur**: `docker-compose.yml` di-parse dengan
  parser YAML (Python/PyYAML) — lulus.
- **Simulasi interpolasi**: nilai `${VAR:-default}` diselesaikan dari
  `.env.example` meniru perilaku Compose — DSN API hasil rakit
  (`inventrack:…@tcp(mysql:3306)/inventrack_db`) konsisten persis
  dengan `MYSQL_USER`/`MYSQL_PASSWORD`/`MYSQL_DATABASE` service
  mysql; argumen build web & origin CORS konsisten.
- **Perbaikan konsistensi (baru di M5)**: compose sebelumnya menulis
  nilai env secara inline sehingga menyalin `.env.example` → `.env`
  tidak berpengaruh. Sekarang semua nilai yang perlu diganti
  (kata sandi MySQL, `JWT_SECRET`, `CORS_ORIGIN`,
  `NEXT_PUBLIC_API_URL`) dibaca dari `.env` di akar repo lewat
  interpolasi, dengan default pengembangan yang aman.
- **Pemeriksaan manual Dockerfile**: backend multi-stage
  `golang:1.25-alpine` membangun tiga biner (server, migrate, seed);
  perintah compose `./inventrack-api -seed` menjalankan urutan
  migrasi → seed (idempoten) → server di dalam `cmd/server` — urutan
  benar tanpa skrip tambahan; healthcheck MySQL + `depends_on:
  service_healthy` menjaga API tidak mulai sebelum DB siap; volume
  `mysql_data` & `uploads_data` persisten; port 3306/8080/3000.
- **Batas yang tersisa**: perilaku runtime Compose (jaringan antar
  container, build cache, healthcheck sungguhan) hanya bisa dibuktikan
  di mesin ber-Docker — langkah pertama di laptop/VPS Zepi mengikuti
  `PANDUAN.md` §3.

### 14.4 Peta akhir repo & endpoint lengkap

Keadaan akhir repo (di luar `node_modules/` & `.next/`): 88 berkas —
backend Go ±9.200 baris, frontend TypeScript/TSX ±3.900 baris,
19 halaman web + akar redirect, 89 endpoint API (2 publik: health &
login; 87 terproteksi: 47 GET, 20 POST, 11 PUT, 9 DELETE).

Tabel endpoint lengkap per milestone ada di bab-bab sebelumnya dan
tetap berlaku persis: M1 di §6, M2 di §10.6, M3 di §12.6, M4 di
§13.7. Tidak ada endpoint yang berubah kontraknya di M5 (satu-satunya
perubahan perilaku adalah perbaikan diff log §14.2a, yang mengubah
isi catatan log — bukan API).

### 14.5 Keputusan desain keseluruhan (rekap)

Berlapis Handler → Service → Repository dengan aturan bisnis terpusat
di service; Gin untuk HTTP & GORM untuk akses data, tetapi **skema
selalu berkas .sql berversi** (AutoMigrate dilarang) dan data contoh
selalu seeder terpisah; JWT stateless berisi peran + peran tambahan +
cakupan unit; cakupan unit ditegakkan di middleware DAN repository;
pemisahan tugas diperiksa per identitas di mesin persetujuan generik
satu-satunya; gerbang bukti foto diperiksa di service sebelum
transaksi dikonsumsi; agregat (dashboard & laporan) selalu dihitung
dari data, tidak ada angka simpanan; dokumen resmi adalah registry
yang disusun dari tabel pemiliknya; notifikasi memisahkan peristiwa
dari pengiriman lewat antarmuka `Pengirim`.

### 14.6 Batas-batas jujur aplikasi (keadaan final)

- **Pengiriman WhatsApp/Email nyata belum tersambung** — belum ada
  kredensial Fonnte/SMTP; outbox mencatat status "Menunggu
  Pengiriman", bukan "terkirim" (lihat §13.4).
- **Docker Compose terverifikasi hidup lewat Podman** di VM
  pengembangan dengan deviasi khusus sandbox (rincian §15.1); daemon
  Docker murni tetap tidak bisa menjalankan container di VM ini.
- **Belum ada mode offline/sinkronisasi** untuk pekerjaan lapangan;
  draf opname tersimpan di server.
- Watermark bukti masih **label metadata**, belum digambar ke piksel.
- Token JWT sendiri stateless, tetapi sejak putaran QA (§15.2 #11)
  setiap permintaan memeriksa ulang status akun ke DB: menonaktifkan
  pengguna langsung mematikan aksesnya tanpa menunggu kedaluwarsa.
- SQLite hanya penolong tes cepat; jalur resmi dev, uji & deployment
  adalah MySQL — seluruh angka verifikasi M2–M5 berasal dari MySQL
  asli.
- Akun & kata sandi seed adalah contoh publik repo: wajib diganti
  sebelum pemakaian nyata, dan buatlah Super Admin kedua (PANDUAN §5).

---

## 15. Putaran QA Manual (Fase B–C): Docker Compose, Uji Eksploratif, Perbaikan

Setelah M5, atas perintah pemilik repo dilakukan satu putaran QA di luar
skenario bahagia regresi: mencoba `docker compose` sungguhan di VM
pengembangan, lalu pengujian manual eksploratif terhadap stack native
(MySQL asli + biner server + build production web), dan memperbaiki
setiap bug yang terbukti.

### 15.1 Docker Compose di VM pengembangan

Daemon Docker murni **tidak dapat menjalankan container** di VM ini
(`docker run` gagal di runc: `setns: operation not permitted` saat join
mount-namespace) dan `docker pull` gagal total (TLS klien Go diblokir
egress proxy sandbox — tanda tangan kegagalan yang sama dengan
cloudflared/whatsmeow). Jalan keluar yang terbukti: **Podman 4.9.3 +
crun + podman-compose 1.0.6** (di samping docker.io 29.1.3 &
compose v2 2.40.3 yang terinstal), dengan image dasar diimpor lewat
unduhan curl dari mirror registry lalu `podman load` (format
docker-save klasik), dan deviasi khusus sandbox pada SALINAN uji
(repo tidak diubah): `network_mode: host`, injeksi sertifikat CA
egress ke tahap build, dan argumen proxy pada build.

Hasilnya: **seluruh stack compose terverifikasi hidup** — MySQL
container sehat; container API menjalankan migrasi + seed otomatis
saat start persis seperti dirancang `cmd/server`; `GET /health` 200;
login Super Admin berhasil; dashboard dari container menunjukkan
angka seed kanonik (16 aset, Rp258.950.000); halaman login web 200 di
port 3000. Setelah verifikasi, stack dimatikan (`compose down -v`)
dan MySQL native dipulihkan. Dua catatan kejujuran: (1) image yang
ter-build berasal dari salinan repo SEBELUM perbaikan §15.2 —
infrastruktur compose terbukti, sedangkan pengujian perilaku memakai
build native terbaru; (2) deviasi di atas murni kebutuhan sandbox —
di laptop/VPS normal `docker compose up -d --build` dari repo
berjalan tanpa semuanya itu.

### 15.2 Bug yang ditemukan & diperbaiki (semua terkunci regresi S17 di `scripts/e2e.sh`)

| # | Bug (kondisi sebelum) | Perbaikan |
|---|---|---|
| 1 | Checkout pinjaman kedua untuk barang yang sedang Dipinjam berhasil — BAST ganda untuk satu barang fisik | `CreateLoan` menolak bila barang punya peminjaman aktif (`LoanRepo.FindActiveByItem`); `CheckoutLoan` memeriksa ulang status barang saat pengeluaran |
| 2 | Barang Dalam Perbaikan / Dihapuskan dapat diajukan pinjam | Daftar status terlarang di `CreateLoan` dilengkapi: Dipinjam, Menunggu Pelabelan, Dalam Perbaikan, Dihapuskan |
| 3 | Tanggal kembali berupa string bebas ("besok") tersimpan & merusak hitungan terlambat | Validasi format ketat `YYYY-MM-DD` di `CreateLoan`. Tanggal lampau sengaja diizinkan (pencatatan backdating) — keterlambatan tetap terhitung |
| 4 | Nilai perolehan negatif diterima; tahun perolehan 2099 diterima | `validateEvidence` (dipakai buat & ubah barang): nilai < 0 → 422; tahun di luar 1990..tahun berjalan → 422. Nilai 0 tetap sah (hibah) |
| 5 | Nomor PO sama diterima penuh berkali-kali; stok naik berlipat; status PO dihitung per dokumen | `GRRepo.SumByPO` + penjaga kumulatif di `CreateReceipt`: akumulasi diterima+ditolak semua dokumen PO tidak boleh melewati jumlah dipesan dokumen pertama; sisa & status PO kini kumulatif |
| 6 | Satu Super Admin dapat memutus kedua jenjang penghapusan sendirian | Mesin persetujuan: pejabat yang sudah memutus satu jenjang tidak boleh memutus jenjang lain pada pengajuan yang sama (`ApprovalRepo.ListActions`) |
| 7 | Pimpinan unit A dapat memutus pengajuan unit B | Mesin persetujuan: pemutus terikat unit hanya boleh memutus pengajuan dari unitnya (`claims.UnitID` vs `ApplicantUnit`) |
| 8 | Bukti basi: checkout/return siklus baru lolos memakai foto siklus sebelumnya | `RequireKindSince` + `EvidenceRepo.FindKindSince`: foto keluar wajib diunggah sejak pengajuan dibuat; foto masuk sejak barang keluar |
| 9 | Berkas 0 byte diterima sebagai bukti | `EvidenceService.Upload`: isi dibaca terbatas & ditolak bila kosong |
| 10 | Berkas teks diganti nama `.jpg` diterima sebagai foto | Pemeriksaan isi (magic bytes via `http.DetectContentType`) harus cocok keluarga formatnya |
| 11 | Token pengguna yang dinonaktifkan tetap berlaku sampai kedaluwarsa; peran lama tetap terpakai | `middleware.AuthChecked`: setiap permintaan memuat ulang pengguna — nonaktif → 401; peran/peran tambahan/unit disegarkan dari DB. Konsekuensi: satu query tambahan per permintaan (dapat diterima pada skala aplikasi ini) |

Fikstur regresi ikut diperbarui: berkas bukti contoh di `e2e.sh` kini
berisi header JPEG/PDF asli (sebelumnya teks biasa — persis pola yang
kini ditolak perbaikan #10).

### 15.3 Yang terverifikasi BUKAN bug (sempat dicurigai, terbukti benar)

Putus pengajuan yang sudah final → 422; jenjang akhir menolak Pimpinan
dengan 403 (setelah gerbang bukti lolos); gerbang foto pemusnahan
menolak keputusan final TANPA mengonsumsi keputusan; hapus
kategori/ruangan yang dipakai → 422; unduh bukti yang berkas fisiknya
hilang → 404 anggun; keterlambatan 1 hari kalender → 1 hari; finalisasi
opname sebelum semua dicek → 422; dashboard == KIB == semesteran pada
momen yang sama; perjalanan utuh satu barang (penerimaan → registrasi
→ label → pinjam → servis → mutasi → penghapusan) konsisten di setiap
langkah termasuk angka dashboard.

### 15.4 Observasi yang dibiarkan (dengan alasan)

- Penerimaan 0/0/0 tercatat sebagai dokumen "Belum Tuntas" — tidak
  menggerakkan stok; berguna sebagai catatan kedatangan bertahap.
- Dua sesi opname draf untuk lokasi sama dapat bersamaan aktif —
  tindak lanjut selisihnya digerbangi larangan usulan penghapusan
  ganda di mesin persetujuan.
- Tidak ada penguncian akun setelah gagal login berulang (kredensial
  tetap dibandingkan bcrypt; kandidat peningkatan keamanan berikutnya).
- Sidebar menampilkan semua menu ke semua peran; otorisasi ditegakkan
  penuh di server (403), jadi ini murni soal kerapian tampilan.
- Keterlambatan dihitung per periode 24 jam dari tanggal jatuh tempo
  (tengah malam), bukan selisih tanggal kalender murni — selisihnya
  hanya terasa pada pengembalian <24 jam melewati tengah malam.

### 15.5 Hasil akhir putaran

Regresi gabungan: **168/168 pemeriksaan lulus** (146 lama + 22 baru di
S17), `go build`/`go vet`/`gofmt`/`go test` bersih, `next build`
bersih. Perbaikan diverifikasi hidup satu per satu terhadap build
baru (bukan hanya lewat regresi).

## 16. Paket Dinamis — Pengaturan yang Dapat Diubah Super Admin

Putaran ini memindahkan nilai-nilai yang sebelumnya menempel sebagai
konstanta di kode menjadi **pengaturan** yang diubah dari halaman
`/pengaturan`. Syarat mutlaknya: **perilaku bawaan tidak berubah** —
semua nilai default sama persis dengan konstanta lama, dan regresi
168 pemeriksaan hijau pada default sebelum satu pun pemeriksaan baru
ditulis.

### 16.1 Desain: registri di kode + baris DB yang malas (lazy)

Pengaturan disimpan sebagai pasangan kunci–nilai di tabel `settings`
(migrasi `000005_dinamis_pengaturan`): `setting_key` unik,
`setting_value` (teks), `value_type`, `description`, `updated_by`,
`updated_at`. Tetapi tabel ini **hanya berisi kunci yang sudah pernah
diubah** — tidak ada baris untuk nilai yang masih bawaan. Sumber
kebenaran untuk "kunci apa saja yang sah, tipe, batas, dan nilai
bawaannya" adalah **registri di kode** (`RegistriPengaturan` di
`service/settings_service.go`), dan pembacaan efektif berjalan:
baris DB bila ada → bawaan registri bila belum. Pola yang sama dengan
`notification_settings` di M4.

Kenapa bukan "semua baris di-seed ke DB"? (1) Menambah kunci baru
cukup menambah satu entri registri — tanpa migrasi data. (2) Nilai
bawaan yang berubah di rilis berikutnya otomatis berlaku bagi
instalasi yang belum pernah mengubah kunci itu. (3) Registri adalah
satu-satunya tempat validasi dirumuskan, jadi API, halaman web, dan
uji membaca definisi yang sama (API mengirim definisi lengkap —
termasuk placeholder sah — ke frontend).

### 16.2 Keputusan: profil organisasi di settings, bukan kolom baru

Kop dokumen butuh nama tampilan, baris kop, alamat, telepon, email.
Tabel `organizations` yang ada memodelkan **struktur** (induk bagi
unit kerja), sedangkan kop adalah **profil tampilan dokumen**. Maka
profil disimpan sebagai kunci `org.*` di tabel settings — satu
mekanisme untuk semua pengaturan: satu jalur validasi, satu jalur
pencatatan log, satu layar. Kolom baru di `organizations` berarti
menulis ulang seluruh rantai itu hanya untuk lima teks.

### 16.3 Daftar kunci & nilai bawaan

| Kunci | Tipe | Bawaan | Menggerakkan |
|---|---|---|---|
| `approval.threshold_nilai_tinggi` | angka (Rp) | `25000000` | jenjang tambahan mutasi |
| `approval.jenjang_peminjaman` | jenjang 1–3 | `1` | rencana jenjang peminjaman baru |
| `approval.jenjang_mutasi` | jenjang 1–3 | `1` | rencana jenjang mutasi baru (+1 bila ≥ ambang, maks 3) |
| `approval.jenjang_penghapusan` | jenjang 1–3 | `2` | rencana jenjang penghapusan baru |
| `org.nama` | teks | `PT Nusantara Karya` | kop semua dokumen cetak |
| `org.kop_teks` | teks | *(kosong)* | baris di bawah nama pada kop |
| `org.alamat` / `org.telepon` / `org.email` | teks/email | *(kosong)* | baris kontak pada kop |
| `notif.template_persetujuan_menunggu` | template | lihat §16.6 | isi outbox persetujuan |
| `notif.template_peminjaman_terlambat` | template | lihat §16.6 | isi outbox keterlambatan |
| `notif.template_stok_menipis` | template | lihat §16.6 | isi outbox stok menipis |
| `notif.template_garansi_mendekati` | template | lihat §16.6 | isi outbox garansi |
| `garansi.ambang_hari` | daftar hari | `90,30,7` | kelompok pengingat garansi |

Validasi saat simpan (satu nilai buruk membatalkan SELURUH simpanan —
tidak ada simpan sebagian): angka 0 s.d. batas registri; jenjang 1–3;
daftar hari: 1–5 nilai, masing-masing 1–365, tanpa duplikat, dan
**dinormalkan terurut menurun** sebelum disimpan; email non-kosong
wajib mengandung `@`; template tunduk pada aturan §16.6. Kunci tak
dikenal → 422, sama seperti nilai tak sah.

### 16.4 Mesin persetujuan membaca pengaturan + snapshot rencana

`ApprovalEngine` kini memegang `SettingsService`. Saat pengajuan
DIBUAT, aturan efektif dibaca sekali (`AturanJenjang()`) dan jumlah
jenjang dihitung oleh `TahapanDenganAturan(jenis, nilai, aturan)`,
lalu hasilnya **disimpan di baris pengajuan** (`jenjang_total`) —
persis arsitektur lama. `Putuskan` sejak M3 memang selalu membaca
`jenjang_total` dari baris, bukan menghitung ulang; jadi snapshot
bukan fitur tambahan melainkan konsekuensi alami: mengubah pengaturan
hanya memengaruhi pengajuan yang dibuat sesudahnya. Dibuktikan di
regresi S18 dua kali: mutasi yang sama berpindah 1 → 2 jenjang setelah
ambang diturunkan (pengajuan lamanya tetap 1), dan penghapusan
2 → 3 jenjang untuk usulan baru (yang lama tetap 2).

Konstanta lama `AmbangNilaiTinggi = 25_000_000` dipertahankan sebagai
nilai bawaan registri + cadangan bila service pengaturan belum
terpasang (pola nil-safe yang sama di semua konsumen: `Settings`
boleh `nil`, perilaku kembali ke bawaan).

### 16.5 Aturan aman jenjang terakhir

Dulu peran tiap jenjang dirumuskan per jenis secara terpisah. Kini
satu fungsi, `peranJenjangUntuk(jenis, jenjang, total)`, dipakai baik
saat pengajuan dibuat maupun saat diputuskan (keduanya harus selalu
sepakat): jenjang 1 = Pimpinan; jenjang 2 (bila total 3) = Pimpinan;
**jenjang terakhir = Super Admin bila total > 1 — atau selalu, untuk
Penghapusan**. Artinya penghapusan tetap mustahil tuntas tanpa Super
Admin bahkan bila jenjangnya disetel 1: keputusan yang disengaja,
karena penghapusan adalah tindakan tak dapat ditarik. Bila suatu saat
ingin dilonggarkan, ubahnya di satu fungsi ini + dokumentasikan.
Pemisahan tugas (pengusul ≠ pemutus di SEMUA jenjang, dan satu orang
≠ dua jenjang) tidak berubah dan berlaku di atas aturan peran ini.

### 16.6 Template notifikasi: ketat saat simpan, toleran saat render

Empat template (satu per pemicu utama) memakai placeholder `{nama}`.
Aturan yang dipilih: **placeholder tak dikenal DITOLAK saat simpan**
(422) — kesalahan ketik tertangkap sebelum berdampak, bukan sesudah
notifikasi terkirim. Daftar placeholder sah per template dikirim API
ke halaman web sehingga pengguna melihatnya sebelum mengetik;
placeholder umum: `{barang} {kode} {jumlah} {tanggal} {unit}`, plus
khusus per pemicu (`{judul} {nomor} {pemohon} {jenjang} {total}`,
`{peminjam}`, `{minimum} {satuan}`, `{kelompok} {sisa}`).

Saat render, `RenderTemplate` mengganti placeholder yang dikenal dari
peta konteks peristiwa dan **membiarkan yang tak dikenal apa adanya**
— render tidak pernah gagal di tengah pembuatan notifikasi; keketatan
sudah ditegakkan di gerbang simpan. Keempat template bawaan dirumuskan
agar hasil rendernya **persis sama** dengan teks notifikasi lama yang
dulu ditulis `fmt.Sprintf` di kode; ini dikunci uji unit (render
bawaan == teks lama untuk keempat pemicu). Bila service pengaturan
belum terpasang atau template kosong, `NotifService` jatuh kembali ke
teks lama tersebut.

### 16.7 Kop dokumen dari profil organisasi

Semua halaman cetak — BAST, BA Mutasi, BA Penghapusan, BA Opname,
KIB, DBR, Semesteran, Penyusutan — kini membuka dengan blok kop yang
sama (`kopHTML()` di handler pengaturan): nama organisasi besar di
tengah, baris `org.kop_teks` bila terisi, satu baris kontak dari
bagian alamat/telepon/email yang terisi saja, garis bawah ganda.
Baris kontak yang kosong tidak menyisakan pemisah yatim. Fallback
aman: `org.nama` kosong → "PT Nusantara Karya". Nama lama yang dulu
tertulis tetap di lima tempat cetak kini tinggal satu sumber.

### 16.8 Ambang garansi dinamis

`PengingatGaransi` membaca `garansi.ambang_hari` lewat
`AmbangGaransi()`: barang tampil bila sisa garansi ≤ ambang terbesar,
dan kelompoknya adalah ambang terkecil yang masih ≥ sisa hari
("Habis" bila sudah lewat). Pada bawaan `90,30,7` hasilnya identik
dengan pengelompokan lama `7/30/90 hari` yang dulu hardcoded —
dibuktikan regresi S18: ambang `30,7` menghilangkan kelompok 90 hari,
ambang tunggal `365` memindahkan pengingat jauh ke kelompok 365 hari.
Nilai rusak di DB (tak terbayangkan lewat API) jatuh kembali ke
bawaan, bukan mengosongkan pengingat.

### 16.9 Hak akses & pencatatan

`GET /settings` boleh dibaca **Super Admin, Admin Inventaris, dan
Pimpinan** — peran pengelola yang pekerjaannya bersinggungan dengan
aturan ini; peran lain 403 dan halaman web menampilkan penjelasan,
bukan formulir rusak. `PUT /settings` **hanya Super Admin** (peran
lain 403, ditegakkan middleware `RequireRoles`, bukan sekadar tombol
yang disembunyikan). Setiap kunci yang berubah dicatat satu baris log
aktivitas `SETTINGS_UPDATE` berisi `kunci: nilai lama → nilai baru` —
jejak auditnya dibaca di halaman Log Aktivitas seperti perubahan lain.

### 16.10 Cara menambah kunci baru

1. Tambah satu entri di `RegistriPengaturan` (kunci, kelompok, tipe,
   bawaan, keterangan, batas/placeholder bila relevan).
2. Tambah getter bertipe di `SettingsService` (pola `AturanJenjang`,
   `ProfilOrganisasi`, `AmbangGaransi`) yang nil-safe.
3. Pakai getter itu di konsumennya — jangan membaca tabel langsung.
4. Halaman `/pengaturan` menampilkannya otomatis (dikelompokkan dari
   respons API); tambahkan pemeriksaan di `scripts/e2e.sh` bila kunci
   itu menggerakkan perilaku.

### 16.11 Perbaikan pendamping: penanda urutan bukti (flake detik)

Di luar scope dinamis, putaran ini menutup satu kerlip (flaky) lama
yang muncul saat regresi dijalankan beruntun: gerbang foto segar
peminjaman membandingkan cap waktu **teks presisi detik**, sehingga
pengajuan siklus kedua yang dibuat pada detik yang sama dengan
unggahan foto siklus pertama dapat meloloskan bukti basi (satu run
S17 gagal 200-vs-422, run berikutnya hijau). Perbaikannya bukan
mengendurkan uji, melainkan memperkuat gerbangnya: checkout &
pengembalian kini juga menuntut **ID bukti lebih besar dari ID bukti
yang sudah dikonsumsi peminjaman lain atas barang yang sama**
(`LoanRepo.MaxBuktiKonsumsi`) — untuk pengembalian, juga lebih besar
dari bukti keluar peminjaman itu sendiri. ID naik monoton mengikuti
urutan unggah sebenarnya, kebal presisi cap waktu. Sesudah perbaikan,
regresi hijau dua kali beruntun.

### 16.12 Hasil verifikasi putaran

- Regresi gabungan `scripts/e2e.sh`: **205/205 pemeriksaan lulus,
  dua kali beruntun** (168 lama pada nilai bawaan + 37 baru: versi
  skema 5 menggantikan pemeriksaan versi 4, dan 36 pemeriksaan S18 —
  hak akses 403/422, snapshot jenjang ambang & penghapusan, kop
  dinamis di BAST & KIB, dua template ter-render di outbox,
  pengelompokan garansi berubah, pemulihan bawaan, log
  `SETTINGS_UPDATE`).
- Uji unit baru `settings_service_test.go`: validasi tiap tipe
  (termasuk normalisasi daftar hari), render template bawaan identik
  teks lama, placeholder asing ditolak saat simpan & dibiarkan saat
  render, aturan jenjang kustom + aturan aman penghapusan 1 jenjang.
  `go build`/`go vet`/`gofmt`/`go test` bersih; `next build` bersih
  (route `/pengaturan` terdaftar).
- Siklus migrasi di DB dev: naik ke versi 5 → turun ke 4 → naik ke 5,
  bersih. DB dev berakhir pada seed murni (16 aset, nilai perolehan
  Rp258.950.000, nilai buku Rp115.343.750) di skema 5.
- **Compose dari kode terbaru** (jalur Podman yang sama dengan §15,
  deviasi sandbox hanya di salinan uji luar repo): MySQL container
  sehat → API container bermigrasi ke skema 5 + seed → `GET
  /api/v1/health` 200 → login Super Admin → dashboard kanonik
  (16 aset / Rp258.950.000 / Rp115.343.750) → **perilaku dinamis dari
  dalam container**: ambang diturunkan ke Rp1.000 lewat API, mutasi
  baru yang dibuat sesudahnya berencana 2 jenjang → web container
  menjawab 200. Sesudahnya `down -v`, salinan uji dihapus, MySQL
  native dipulihkan dan diverifikasi. Catatan jujur: podman-compose
  di VM ini sesekali menciptakan ulang container dengan ID yatim
  ("dependency graph … not found") sehingga urutan naiknya perlu
  dibantu `podman start` manual setelah MySQL sehat — kelemahan
  perkakas sandbox, bukan compose file repo (di Docker asli,
  `depends_on: service_healthy` dihormati penuh).

## 17. RBAC Dinamis — Tampilan per Role & Hak Akses yang Dikelola Super Admin

### 17.1 Masalah yang diperbaiki & keputusan arsitektur

Sebelumnya ada dua kekurangan yang saling terkait: (1) sidebar
frontend merender 19 menu yang sama untuk semua peran (penolakan
baru terasa sebagai 403 dari server), dan (2) seluruh penjagaan
peran di backend berbentuk daftar nama peran yang menempel di kode
(middleware `RequireRoles`, `WriteGuard` read-only Auditor, dan
pemeriksaan nama peran di service) — mengubah siapa boleh apa
berarti mengubah kode & men-deploy ulang.

Sejak bab ini, arsitekturnya **RBAC dinamis penuh**:

- **Katalog izin didefinisikan di kode** (`backend/internal/rbac`):
  kode adalah satu-satunya pihak yang tahu izin apa saja yang ada —
  19 izin menu (`menu.dashboard` … `menu.pengaturan`, urutannya sama
  dengan sidebar) dan izin aksi per modul (`items.create`,
  `receipts.register`, `labels.verify`, `loans.approve`,
  `approvals.decide`, `approvals.decide_final`, `mutations.execute`,
  `opname.finalize`, `master.manage`, `users.manage`,
  `roles.manage`, `settings.view`, `settings.update`,
  `notifications.manage`, `logs.view`, `scan.report`,
  `evidence.upload`, `evidence.upload_opname`, dst.). Setiap izin
  punya label Bahasa Indonesia & kelompok untuk editor matriks.
- **Pembagian izin per peran tersimpan di database** (migrasi
  `000006_rbac_dinamis`): tabel `roles` (nama unik, label, cakupan
  `semua_unit`/`unit_sendiri`, penanda `is_system`, urutan) dan
  `role_permissions` (role_id × permission_key). Super Admin
  mengubah pembagian dari Pengaturan → Peran & Hak Akses — tanpa
  menyentuh kode.
- **Penegakan dimuat per request**: `AuthChecked` sudah memuat ulang
  pengguna dari DB pada setiap permintaan; kini muatan itu termasuk
  izin efektif (gabungan peran utama + peran tambahan) dan cakupan
  peran utama. Perubahan matriks berlaku **seketika, tanpa login
  ulang dan tanpa cache** — tidak ada cache agar tidak ada jendela
  ketidakkonsistenan yang harus dijelaskan.
- **Sumber kebenaran tunggal di server**: `GET /auth/me` (dan
  respons login) memaparkan `hak_akses: {menu: [...], aksi: [...]}`
  hasil hitungan server dari DB. Frontend hanya *mencerminkan*:
  sidebar disaring, rute di luar hak dialihkan ke Dashboard dengan
  pemberitahuan, tombol disembunyikan memakai kunci aksi yang sama
  (helper `web/lib/hak.ts`: `bisa(menu)` / `boleh(aksi)`). Frontend
  yang dimanipulasi tetap mentok di 403 server — tampilan adalah UX,
  bukan benteng.

### 17.2 Matriks bawaan (nilai default migrasi 000006)

Matriks bawaan **persis meniru penegakan era hardcoded** — regresi
lama wajib hijau sebelum perilaku dinamis apa pun dibuktikan.
Ringkasan (menu = boleh melihat; aksi kunci):

| Peran | Menu | Aksi khas | Cakupan |
|---|---|---|---|
| Super Admin | 19 (semua) | semua aksi + `users.manage`, `roles.manage`, `settings.update` | semua unit |
| Admin Inventaris | 19 (semua) | pencatat penuh (barang, penerimaan, label, BAST, pinjam keluar/masuk, mutasi+eksekusi, penghapusan usulan, perawatan, opname), `master.manage`, `notifications.manage`, `settings.view` — **tanpa** memutus persetujuan & tanpa kelola pengguna/peran/pengaturan | semua unit |
| Pimpinan / Kepala Unit | 16 (tanpa label, master, pengaturan) | `loans.approve`, `approvals.decide` (bukan `decide_final`), `settings.view`, `logs.view` | semua unit (pemutusan diikat unit pemutus di service) |
| Admin Unit | 17 (tanpa master, pengaturan) | sama seperti pencatat Admin Inventaris pada wilayahnya | **unit sendiri** |
| Auditor | 17 (tanpa master, pengaturan) | **hanya** `opname.create/mark/finalize` + `evidence.upload_opname` + `logs.view` — baca-saja di semua modul lain | semua unit |
| Pegawai | 6 (dashboard, inventaris, denah, scan, peminjaman, notifikasi) | `loans.create`, `scan.report` | **unit sendiri** |

Dua penyimpangan sadar dari perilaku lama, keduanya *pelonggaran
tampilan yang server izinkan secara sah* dan tercatat di sini:
(1) menu Organisasi kini terlihat Admin Inventaris (endpoint
`GET /master`-nya memang selalu boleh diaksesnya; seksi pengguna di
dalamnya tetap digerbang `users.manage`); (2) Pegawai kini melihat
menu Inventaris/Denah — endpoint bacanya memang selalu terbuka
untuknya dengan cakupan unit dari server. Tidak ada menu/aksi yang
ditampilkan tetapi server tolak, dan tidak ada akses sah yang
disembunyikan.

### 17.3 Hasil screening — semua pemeriksaan peran hardcoded

| Lokasi | Sebelumnya | Sesudahnya / alasan tetap |
|---|---|---|
| `middleware.RequireRoles` (13 grup route) | daftar nama peran per grup | **dihapus** → `RequirePermission(izin)` per route; baca per modul digerbang izin `menu.<modul>` yang sama dengan sidebar |
| `middleware.WriteGuard` (Auditor read-only global) | nama peran "Auditor" memblokir semua tulis | **dihapus** — read-only kini *muncul alami* dari matriks: peran tanpa izin aksi memang tidak bisa menulis; Auditor tetap bisa opname & unggah bukti opname karena izinnya memang itu |
| `router` GET /users | RequireRoles(Super Admin) | `users.manage` |
| `router` PUT /settings | RequireRoles(Super Admin) | `settings.update`; GET settings → `settings.view` |
| `router` master tulis | RequireRoles(SA, Admin Inventaris) | `master.manage` |
| `router` POST /evidence | lolos untuk semua penulis | `RequireAnyPermission(evidence.upload, evidence.upload_opname)` + service menolak bukti non-opname bagi pemegang izin opname saja |
| `approval_service.Putusan` | `peranBolehMemutus(nama peran)` per jenjang | izin: jenjang biasa `approvals.decide`, jenjang akhir `approvals.decide_final`; nama peran pada jenjang kini hanya **label tampil** (`peranJenjangUntuk`) |
| `middleware.ScopeUnitID` + `item_service` (3 titik) + `m4.ScopeOf` | cek nama "Admin Unit"/"Pegawai" | sifat **cakupan peran dari DB** (`unit_sendiri`) via klaim `Scope` / helper `scopedUnit` — peran tambahan tidak memperluas wilayah |
| `m4_service` aksi cepat Scan | daftar nama peran per aksi | dihitung dari izin: `loans.create`, `scan.report`, `opname.mark`, `labels.verify` |
| `m4_service` pemimpin opname | `Role == Auditor` | atribusi dari izin `opname.finalize` |
| `master_service` validasi peran pengguna | konstanta `DaftarPeranSah` 6 peran | membaca **tabel roles** (peran baru langsung sah); konstanta tinggal sebagai jalan pintas aman |
| `notif_service` "lihat semua" | `Role == Super Admin` | izin `roles.manage` (sifat yang sama pada matriks bawaan) |
| `notif_service` penargetan penerima per nama peran | — | **tetap** — itu *penargetan pesan*, bukan penegakan; menggantinya berarti mengubah makna notifikasi |
| Frontend: 13 halaman `BOLEH_TULIS/BOLEH_*` berbasis nama peran | daftar peran per halaman | kunci aksi lewat `useHak().boleh(...)`; `AppShell` menyaring 19 menu dari `hak_akses`; Organisasi memuat daftar peran dari API |

### 17.4 Invarian yang SENGAJA tidak didinamiskan

1. **Pemisahan tugas per identitas** — pengusul tidak pernah dapat
   memutus usulannya sendiri dan satu orang hanya memutus satu
   jenjang, apa pun izinnya. Ini aturan integritas, bukan pembagian
   hak; mematikannya dari pengaturan akan merusak jejak audit.
2. **Anti-terkunci Super Admin** — peran Super Admin adalah peran
   sistem: izin inti `roles.manage`, `users.manage`,
   `settings.update` tidak dapat dicabut (upaya → 422 beralasan),
   cakupannya tidak dapat diubah, perannya tidak dapat dihapus;
   peran sistem lain tidak dapat dihapus; peran yang sedang dipakai
   pengguna tidak dapat dihapus (422 berpengaman). Tanpa ini, satu
   kesalahan centang mengunci semua orang dari sistem.
3. **Cakupan tidak dapat dilampaui izin** — izin memberi *aksi*,
   cakupan memberi *wilayah*; keduanya harus lulus. Cakupan mengikuti
   peran **utama**; peran tambahan hanya menambah izin, tidak pernah
   memperluas wilayah.

### 17.5 API & cara memakai

- `GET /api/v1/roles` (izin `roles.manage`) → katalog izin berlabel
  berkelompok + daftar peran, matriksnya, dan jumlah pengguna.
- `POST /api/v1/roles`, `PUT /api/v1/roles/:nama` (label/cakupan),
  `PUT /api/v1/roles/:nama/permissions` (ganti matriks),
  `DELETE /api/v1/roles/:nama` — semua tercatat di log aktivitas
  (`ROLE_CREATE/ROLE_UPDATE/ROLE_PERMISSIONS/ROLE_DELETE`).
- **Menambah peran**: Pengaturan → Peran & Hak Akses → Buat Peran
  Baru (mulai tanpa izin) → centang izinnya → tetapkan ke pengguna
  lewat Organisasi & Unit (dropdown peran membaca tabel roles).
- **Menambah izin baru** (pengembang): tambahkan entri katalog di
  `internal/rbac/rbac.go`, gerbang route/servicenya, kunci aksinya
  di frontend — izin langsung muncul di editor matriks; pembagian
  awalnya diatur lewat matriks bawaan/`DefaultMatrix` untuk peran
  bawaan dan dari UI untuk seterusnya.

### 17.6 Verifikasi

Regresi `scripts/e2e.sh` bertambah dua seksi: **S19** (27 pemeriksaan
— `/auth/me` keenam peran sesuai matriks termasuk tersempitnya
Pegawai dan baca-sajanya Auditor, serta gabungan peran tambahan
Sari+Pimpinan) dan **S20** (27 pemeriksaan — perilaku dinamis:
cabut `items.create` Admin Unit → POST Sari 403 seketika & pulih
saat dikembalikan; beri Pegawai `menu.laporan` → endpoint laporan
lolos lalu tertolak lagi; peran baru "Kepala Gudang" + pengguna uji
→ hanya izinnya yang berlaku, hapus berpengaman saat terpakai lalu
berhasil setelah dilepas; upaya melanggar anti-terkunci → 422;
perubahan tercatat di log). Uji unit `internal/rbac` mengunci
matriks bawaan agar tetap meniru penegakan lama.

## 18. Ronde Review — UI/UX, Error Handling & Perburuan Bug (2026-10-27)

Ronde ini BUKAN fitur baru: seluruh kode diperiksa ulang (inspeksi
frontend 20 halaman + backend), lalu diserang dengan simulasi
eksploratif di luar regresi (string ekstrem, injeksi, kirim
ganda/paralel, tanggal tepi, paginasi & parameter sampah, unggahan
tepi, JWT dimanipulasi, pencabutan izin di tengah sesi, snapshot
pengaturan). Setiap temuan direproduksi dulu sebelum disebut bug.
Hasil akhir: regresi **299/299** (259 lama + 40 pemeriksaan baru
seksi **S21** yang mengunci semua perbaikan di bawah).

### 18.1 Temuan & perbaikan — backend

| # | Temuan (keparahan) | Bukti reproduksi | Perbaikan |
|---|---|---|---|
| B1 | **Putusan persetujuan paralel lolos dua-duanya** (tinggi) — jenjang akhir tercatat diputus dua kali oleh orang yang sama; riwayat memuat 3 keputusan untuk pengajuan 2 jenjang | Dua `POST /approvals/:id/decide` bersamaan → 200 + 200 | **Klaim atomik jenjang**: `ApprovalRepo.UpdateBilaJenjang` (UPDATE … WHERE status='Menunggu' AND stage=harapan); yang kalah klaim → catatan keputusannya dibatalkan (`DeleteAction`) dan ditolak 422 "keputusan ganda ditolak" |
| B2 | **Error SQL mentah bocor ke klien** (tinggi) — `{"error":"kesalahan server: Error 1062 (23000): Duplicate entry …"}` pada kategori duplikat, stok duplikat, checkout balapan | Respons 500 berisi teks MySQL persis | `writeServiceError`: cabang 500 kini generik ("kesalahan server — silakan coba lagi…"), error asli hanya ke log server (`slog`) |
| B3 | **Balapan nomor dokumen** (sedang) — semua nomor (BAST/PJ/APR/GR/BA/tiket/opname/kode aset) dibuat `MAX+1` tanpa kunci; insert bersamaan bertabrakan indeks unik | Checkout paralel → satu 200, satu 500 1062 `basts.bast_no` | Helper `repository/nomor.go` `buatBernomor`: insert yang menabrak nomor duplikat dicoba ulang dengan nomor segar (maks 5×) di semua repo bernomor |
| B4 | **Checkout paralel** (sedang) — konsekuensi B2+B3 | Sama seperti B3 | Klaim atomik `LoanRepo.UpdateBilaStatus(…, "Disetujui")`; BAST pihak kalah dihapus lagi (kompensasi `BastRepo.Delete`); pola sama diterapkan ke pengembalian, eksekusi mutasi (`MutationRepo.UpdateBilaStatus`), dan finalisasi opname (`OpnameRepo.UpdateSessionBilaStatus`, klaim SEBELUM tindak lanjut dibuat) |
| B5 | **Tanpa batas ukuran body** (sedang) — JSON 30 MB dibaca & diproses utuh; multipart raksasa tertulis ke cakram tmp sebelum ditolak | POST JSON 30 MB → 422 setelah diproses 0,33 dtk | Middleware `BatasUkuranBody` 25 MB: Content-Length di atas batas → **413** berpesan jelas; `MaxBytesReader` sebagai penahan belakang; unggahan memetakan `MaxBytesError` → 413 |
| B6 | **Validasi master lolos** (sedang) — kategori bernama sama & stok berkode sama menabrak unik DB (→ B2); stok minimum −1 tersimpan | POST duplikat → 500; POST minimum −1 → 201 | Pemeriksaan duplikat lebih dulu di `SimpanKategori`/`SimpanStok` → 422 berpesan; jumlah & minimum negatif → 422 |
| B7 | **Tanggal dokumen tak divalidasi** (sedang) — BAST bertanggal "2026-13-45" tersimpan & tercetak di dokumen resmi; tanggal kembali "0001-01-01" diterima (keterlambatan akan meledak ratusan ribu hari) | POST BAST → 201; POST loans → 201 | `CreateBast` memvalidasi tanggal kalender sah; `CreateLoan` menolak tahun < 2000 (tanggal lampau wajar tetap diizinkan — backdating sah, dibuktikan S8) |
| B8 | **Header keamanan dasar belum ada** (rendah) | Inspeksi header respons | Middleware `Keamanan`: `X-Content-Type-Options: nosniff`, `X-Frame-Options: DENY`, `Referrer-Policy: no-referrer` pada semua respons |
| B9 | **Wildcard pencarian** (rendah) — `q=%` / `q=_` mengembalikan semua baris (LIKE tak terlolap) | GET /items?q=% → 16 baris | Kata kunci dilolapkan (`\`, `%`, `_`) di `ItemRepo.List` — pencarian selalu literal |
| B10 | **Parameter diam-diam ditelan** (rendah) — `unit_id=abc` diabaikan (daftar tampil tanpa filter); parameter semester sampah (tahun=abc, semester=3, tahun=99999) diganti periode berjalan / diterima | Respons 200 menyesatkan | `unit_id` tak-numerik → 400; `paramsSemester` (dipakai JSON & cetak): tahun hadir harus 2000–2100, semester harus 1/2 → selain itu 400 |
| B11 | **Pesan GR serba-nol menyesatkan** (rendah) — ditolak dengan pesan "melebihi dipesan" | POST GR 0/0/0 → 422 pesan salah sebab | Validasi dipecah per sebab: dipesan ≤ 0 / diterima-ditolak negatif / jumlah melebihi — masing-masing berpesan sendiri |
| B12 | **Tipe konten bukti = klaim pengunggah** (rendah) — unduhan menyajikan tipe yang diklaim saat unggah, bukan isi sebenarnya | Unggah JPEG berklaim `image/png` → tersimpan image/png | Yang disimpan kini **hasil deteksi isi** (`http.DetectContentType`) |
| B13 | **Enumerasi login lewat waktu** (rendah) — pesan error identik, tetapi email tak terdaftar dijawab tanpa bcrypt (jauh lebih cepat) | Inspeksi `AuthService.Login` | Banding bcrypt penyeimbang untuk jalur pengguna tak ditemukan/nonaktif |
| B14 | **Nama barang tanpa batas** (rendah) — kolom TEXT menelan nama 5000 karakter (merusak tabel/label/dokumen) | PUT/POST nama ekstrem lolos gerbang | Maksimal 200 karakter di validasi barang (buat & ubah & registrasi) |
| B15 | **Pesan scan menggembung** (rendah) — kode 3000 karakter dipantulkan utuh dalam pesan error | GET /scan?kode=3000 char | Kode di pesan dipangkas 50 karakter (`potongKode`) |

Yang diperiksa dan ternyata **sudah benar** (ditegaskan ulang, bukan
diubah): injeksi SQL (semua query terparameter — probe `' OR 1=1`
tanpa efek); XSS tersimpan di halaman cetak (semua nilai lolos
`html.EscapeString`, termasuk kop organisasi dari pengaturan);
pemisahan tugas & satu-orang-satu-jenjang pada jalur serial; snapshot
aturan jenjang (ambang diturunkan ke Rp1 di tengah pengajuan →
putusan tetap 1 jenjang); pencabutan izin RBAC di tengah sesi berlaku
seketika pada token lama; JWT kedaluwarsa/tanda tangan diubah → 401
berpesan jelas; route tak dikenal & metode salah → 404 JSON; format
respons error konsisten `{"error": "…"}` di semua handler; unggahan
tepat 10 MB lolos, 10 MB+1 & 30 MB tertolak, ekstensi ganda
(`foto.jpg.php`) tertolak, berkas kosong tertolak; mutasi massal
berisi barang tak layak ditolak utuh dengan alasan per barang;
finalisasi opname tanpa periksa lengkap tertolak; tutup tiket biaya
negatif tertolak. Dua draf opname satu lokasi oleh dua pengguna
tetap **diizinkan** (observasi lama — draf lintas shift memang
kebutuhan nyata; finalisasi kini terklaim atomik).

### 18.2 Temuan & perbaikan — frontend (UI/UX)

| # | Temuan | Perbaikan |
|---|---|---|
| U1 | **Semua tombol Cetak rusak dari UI** (tinggi): 6 titik (BAST, mutasi, penghapusan, opname, laporan, dokumen) memakai `<a href>` polos ke endpoint ber-JWT — tab baru hanya menampilkan `{"error":"token tidak ada…"}` | Helper `bukaCetak(token, path)` di `lib/api.ts`: dokumen diambil sebagai blob DENGAN header Authorization lalu dibuka (jendela dibuka di dalam gestur klik agar lolos popup blocker; kegagalan menutup jendela & menampilkan error) |
| U2 | **401 tidak ditangani**: token kedaluwarsa hanya menjadi pesan error abadi di halaman; `refreshMe` menelan error | `request()` & unggahan memanggil `sesiBerakhir()` pada 401 bertoken: simpanan sesi dibersihkan, pengguna diarahkan ke /login |
| U3 | **Klik ganda pada aksi penting**: putus persetujuan, setujui/checkout/return peminjaman, eksekusi mutasi, finalisasi & tandai opname, verifikasi label, lapor rusak — semua tanpa penonaktifan saat proses | Keadaan `sibuk` per halaman: tombol nonaktif + label "Memproses…" selama permintaan berjalan (server kini juga menahan dengan klaim atomik — dua lapis) |
| U4 | **Konfirmasi aksi berdampak belum ada** di eksekusi mutasi, finalisasi opname, dan penonaktifan pengguna (hapus master & hapus peran sudah punya) | `confirm()` bertuliskan akibatnya sebelum ketiganya berjalan |
| U5 | **Error ditelan senyap** (`catch(() => {})`) pada ±20 pemanggilan data — termasuk daftar penerimaan Gudang & beberapa muatan utama/formulir | Semua diarahkan ke `setError` halaman masing-masing; yang tersisa hanya `video.play()` kamera |
| U6 | **Halaman login membocorkan kredensial bawaan**: email contoh terisi otomatis + petunjuk "kata sandi default: inventrack123" | Prefill dihapus; petunjuk diganti teks netral "Masuk dengan akun yang diberikan admin Anda" (akun contoh tetap terdokumentasi di README_DEV untuk pengembangan) |

### 18.3 Rekomendasi yang TIDAK diterapkan (menunggu keputusan)

1. **Indikator muat (loading state) per halaman** — sebagian besar
   halaman menampilkan teks "Belum ada …" selama data dimuat
   (dashboard sudah punya "Memuat data…"). Seragamkan pola
   memuat/kosong/gagal di 20 halaman — perubahan rasa, bukan cacat.
2. **Field JSON tak dikenal** diterima diam-diam oleh
   `ShouldBindJSON` (util `DecodeJSON` ber-`DisallowUnknownFields`
   tidak dipakai handler). Menolaknya = 400 lebih tegas, tetapi
   berisiko mematahkan klien lama; perlu keputusan kontrak.
3. **Batas panjang nama/teks master lain** (vendor, ruangan, dst.)
   belum diseragamkan dengan batas nama barang 200 karakter.
4. **Lockout login** & batas laju percobaan masuk — tetap observasi
   lama; tidak diimplementasikan tanpa diminta.

### 18.4 Verifikasi ronde ini

- `scripts/e2e.sh` seksi **S21** (40 pemeriksaan): duplikat master
  422 tanpa jejak "1062/Duplicate entry", validasi tanggal & nama,
  pesan GR per sebab, pencarian literal, parameter jujur, header
  keamanan, body 28 MB → 413, pesan login anti-enumerasi, tipe bukti
  hasil deteksi, dan dua skenario paralel (putusan akhir & checkout:
  tepat satu 200 + satu 422, tepat satu dokumen terbit, riwayat
  keputusan tepat satu per jenjang). Total **299/299**.
- go build/vet/test & gofmt bersih; `tsc` & `next build` bersih.
- Uji asap production (biner & build production, DB utama): 20/20
  route 200, login 6 peran, alur utuh pinjam → setujui → checkout
  (BAST terbit) → cetak lewat jalur `bukaCetak` → kembali; DB utama
  sesudahnya dikembalikan ke seed murni (skema v6, 16 aset).
- Batas jujur: VM tanpa browser sungguhan — perbaikan UI dibuktikan
  lewat build + pemeriksaan chunk hasil build (`createObjectURL`
  terbit di bundle) + uji jalur API-nya; bukan klik browser nyata.

## 19. Probe API Menyeluruh — Konsistensi Status, Validasi Rujukan & Anti-Terkunci (2026-10-28)

Ronde ini menguji API secara sistematis per modul di LUAR regresi
yang ada (±370 skenario probe: alur sah per peran + matriks error
401/403/404/400/422/413 per endpoint) terhadap instance khusus di
database uji. Setiap kegagalan direproduksi dulu, ditriase
(bug / perilaku by-design terdokumentasi / artefak alat uji), dan
hanya bug terkonfirmasi yang diperbaiki — dikunci permanen di
`scripts/e2e.sh` seksi **S22** (44 pemeriksaan; total regresi kini
**343/343**).

### 19.1 Temuan & perbaikan

| Temuan | Perbaikan |
|---|---|
| Jalur AKSI pada sumber daya hilang menjawab 422 (checkout/decide/execute/close/mark/register/verify/scan/lapor/peran/pengguna), tak konsisten dengan GET yang 404 | Tipe error baru `service.ErrTidakKetemu` dipetakan 404 di `writeServiceError` & `gagalRole`; 27 titik "tidak ditemukan" di service dikonversi (kalimat validasi yang sekadar mengandung frasa itu TIDAK ikut) |
| Master: DELETE/PUT id tak ada menjawab sukses palsu 200 ("terhapus", objek gema) | Semua Simpan*/Hapus* master memeriksa eksistensi lebih dulu (finder repo baru: kategori/gedung/lantai/zona/kode gudang); hapus id hilang kini 404 |
| Master: duplikat nama vendor/unit/gedung diterima; kode gudang duplikat menabrak indeks unik → 500 (pemeriksaan lama lewat daftar lokasi gabungan melewatkan gudang ber-unit kosong) | Pemeriksaan duplikat seragam → 422; kode gudang diperiksa langsung ke tabel `warehouses` (`FindWarehouseByCode`) |
| Menandai notifikasi tak ada → sukses palsu "Dibaca" | `NotificationRepo.MarkRead` mengembalikan keterdampakan baris; tak ada → 404; handler memakai `writeServiceError` (dulu semua error jadi 500) |
| Pengguna: `unit_id` yatim (999999) tersimpan; email "bukan-email" diterima | Validasi unit (`unitSah`) & format email (`net/mail`) saat buat/ubah pengguna → 422 |
| Super Admin AKTIF TERAKHIR dapat dinonaktifkan (termasuk oleh dirinya) / diturunkan perannya → sistem terkunci permanen | Penjaga anti-terkunci di `UbahPengguna` (lanjutan invarian §17): ditolak 422 selama tidak ada Super Admin aktif lain |
| GR serba nol (diterima 0, ditolak 0) tersimpan sebagai dokumen sah begitu gerbang foto terpenuhi | Ditolak 422 "penerimaan kosong … sama-sama nol" sebelum gerbang bukti |
| Nomor seri pabrik duplikat diterima untuk dua barang | Penjaga unik di buat/ubah barang (hanya keadaan seri "ya"; mengecualikan diri sendiri & mencakup jalur registrasi GR). Fixture e2e lama yang memakai ulang satu seri untuk banyak barang (mkitem S17, ITEM21 S21) disesuaikan menjadi seri unik per barang |
| Keputusan persetujuan tanpa field `setuju` tercatat sebagai PENOLAKAN (bool zero-value) di `POST /approvals/:id/decide` & `POST /loans/:id/approve` | `setuju` menjadi `*bool`; tak terkirim → 400 berpesan eksplisit |
| Satu barang dapat masuk dua batch mutasi berjalan sekaligus (penjaga serupa sudah ada untuk penghapusan) | `MutationRepo.BatchAktifUntukItem` — batch kedua berisi barang yang sama → 422 menyebut nomor batch berjalan |
| Unggahan bukti menerima `ref_tipe`/`jenis` string bebas apa pun | Daftar putih di `EvidenceService.Upload`: 6 ref_tipe & 21 jenis (gabungan seluruh jenis yang dipakai backend, frontend, dan suite regresi — termasuk `foto_master`) → di luar itu 422 |
| Body JSON berlabel `text/plain` diproses normal (ShouldBindJSON mengabaikan Content-Type) | Middleware `WajibJSON`: POST/PUT/PATCH ber-body di luar `/evidence` wajib `application/json` → 415 |

### 19.2 Diperiksa dan terbukti BUKAN bug (tidak diubah)

- **Jumlah stok dari master diabaikan** — by design terdokumentasi
  di `SimpanStok`: qty hanya berubah lewat penerimaan/pemakaian;
  handler master memang tidak mengikat field `jumlah`.
- **Tandai/finalisasi opname oleh pemegang izin (bukan pemimpin
  sesi)** — sesuai desain RBAC dinamis §17 (atribusi berbasis izin,
  kerja lintas shift); pemimpin tercatat sebagai penanggung jawab.
- **Parameter `unit_id` pada laporan diabaikan** — bukan bagian
  kontrak laporan (frontend hanya mengirim `kategori`/`tahun`/
  `semester`, dan ketiganya tervalidasi); beda dengan daftar barang
  yang memang berparameter `unit_id` (400 untuk nilai tak numerik).
- **Pengaturan notifikasi terbaca pemegang menu Notifikasi** —
  desain route: baca = izin menu, ubah = `notifications.manage`.
- **Usulan penghapusan ganda** — sudah terjaga (422 saat usulan
  pertama masih berjalan); sangkaan awal berasal dari urutan uji
  (usulan pertama sudah Ditolak sehingga usulan baru memang sah).
- **Body 28 MB** — 413 terverifikasi via curl; "connection reset"
  yang terlihat dari klien Python adalah artefak klien yang masih
  menulis saat server menutup koneksi, bukan perilaku server.
- **Detail pinjaman bersarang** `{peminjaman, foto_keluar,
  foto_masuk}` dengan `hari_terlambat` terhitung benar — bentuk
  kontrak yang memang dipakai frontend.

### 19.3 Perbaikan temuan uji browser (Chromium sungguhan, 2026-10-28)

Uji browser penuh (Puppeteer + Chromium) menemukan enam hal yang tidak
tertangkap uji API/HTTP. Semua diperbaiki dan diverifikasi ulang di
Chromium yang sama:

1. **[TINGGI] Muat ulang penuh / deep-link membuang sesi valid ke
   /login.** Akar masalahnya balapan rehidrasi di `web/store/auth.ts` +
   `web/components/AppShell.tsx`: rehidrasi zustand/persist dari
   localStorage berjalan *asinkron*, sehingga pada commit pertama
   setelah muat ulang penuh `token` masih `null`; efek penjaga lama
   (`if (!token) router.replace("/login")`) memutuskan dari keadaan
   itu dan menang balapan melawan rehidrasi — padahal `GET /auth/me`
   dan data halaman menjawab 200 dan token tetap tersimpan. Menang/
   kalahnya balapan menjelaskan sifat intermiten antar-peran.
   Perbaikan berprinsip (tanpa delay/tambal waktu):
   - State `sesiSiap` di store auth: baru `true` setelah rehidrasi
     persist dinilai tuntas (`persist.onFinishHydration` +
     `persist.hasHydrated()`, khusus sisi browser). Selama
     `sesiSiap=false` penjaga TIDAK mengarahkan ke mana pun dan
     AppShell menampilkan status "Memulihkan sesi…".
   - `sesiBerakhir(tokenDipakai)` di `web/lib/api.ts` hanya mengakhiri
     sesi bila request yang menerima 401 benar-benar membawa token
     sesi yang sedang aktif (dibandingkan dengan token tersimpan);
     request bootstrap tanpa token / request basi sesi lama diabaikan.
     Semua pemanggil (`request`, `uploadEvidence`, `bukaCetak`)
     menyerahkan token yang dipakainya — sebelumnya `uploadEvidence`
     menendang sesi pada 401 mana pun.
   Verifikasi: login Sari / Super Admin / Andi, lalu navigasi PENUH ke
   /inventaris, /gudang, /inventaris (3x per peran) — tidak satu pun
   terlempar ke /login.
2. **[RENDAH] Request 403 dari halaman di luar hak.** Halaman
   Pengaturan menembak `GET /settings` pada saat mount untuk semua
   peran, termasuk yang tidak memegang izin `settings.view` (penjaga
   server untuk route itu) — konsol kotor saat Pegawai membuka URL-nya
   langsung, sebelum penjaga rute AppShell mengarahkannya pulang.
   Kini pemanggilan digerbang hak efektif di `app/pengaturan/page.tsx`:
   tunggu hak termuat (`useHak().dimuat`), tanpa `settings.view`
   langsung tampilkan penjelasan terlarang tanpa request. Verifikasi:
   dashboard Pegawai + paksa /pengaturan — nol respons 403, nol error
   konsol, dan /settings tidak ditembak sama sekali.
3. **[RENDAH] Favicon 404 di semua halaman.** Ditambah berkas konvensi
   Next: `web/app/favicon.ico` (ICO 32x32 berisi PNG: persegi oranye
   sudut membulat + huruf "IT" putih, digambar terprogram) dan
   `web/app/icon.svg` (lencana merek yang sama). Next menyisipkan
   `<link rel="icon">` otomatis. Verifikasi: /favicon.ico dan
   /icon.svg menjawab 200.
4. **[RENDAH-UX] Gelembung validasi Inggris bawaan browser** ("Please
   fill out this field.") karena atribut `required`. Pola baru untuk
   SEMUA formulir modal (Tambah Barang, Penerimaan, BAST, Peminjaman,
   Mutasi, Penghapusan, Perawatan, sesi Opname, Tambah Pengguna, Buat
   Peran): atribut `required` dicabut, `<form>` memakai `noValidate`,
   dan submit memeriksa kolom wajib lebih dulu lalu mengisi state
   error halaman dengan pesan Bahasa Indonesia yang menunjuk kolom
   dan meniru pesan server (mis. persis "nama barang wajib diisi").
   Server tetap penegak akhir; formulir login tidak diubah (sudah
   menampilkan pesan server). Verifikasi: Tambah Barang dengan nama
   kosong → pesan aplikasi "nama barang wajib diisi",
   `validationMessage` input kosong (tidak ada gelembung browser).
5. **[RENDAH-UX] Format Rupiah tak seragam** — UI "Rp 258.950.000"
   (spasi) vs cetak "Rp18.500.000" (tanpa spasi). Dipilih gaya
   **dengan spasi** karena itulah gaya helper `rp()` yang sudah
   dipakai seluruh permukaan layar; sisi cetak disamakan di SATU titik
   bersama: `formatRp` di `backend/internal/handler/m3_handler.go`
   (dipakai semua templat cetak handler m3 & m4) kini menghasilkan
   "Rp " + angka berkelompok. Tidak ada asersi e2e yang mengikat
   string Rupiah cetak, jadi penyeragaman ini tidak mengubah regresi.
   Verifikasi: cetakan KIB — seluruh nilai berbentuk "Rp \d" dan tidak
   ada lagi pola "Rp<angka>" tanpa spasi; sama dengan UI.
6. **[RENDAH-UX] Editor matriks peran (RolesAdmin).** Dua cacat CSS:
   (a) aturan global `input { width: 100% }` membuat kotak centang
   membentang selebar kartu dan menggantung di baris sendiri di atas
   labelnya → kelas baru `.izin-item` di `globals.css` (flex,
   align-items: flex-start, kolom centang tetap 16px, teks dalam
   `<span>`), dipakai label izin di `RolesAdmin.tsx`;
   (b) dropdown peran terpotong ("Super Admin (sistem) — 1 pe…")
   karena field toolbar berbagi lebar sama rata → field "Peran yang
   diedit" diberi `flex: 2 1 340px; min-width: 300px`.
   Verifikasi terukur di DOM: selisih top centang↔label 2px, centang
   di kiri label, lebar select 452px, teks terpilih tampil penuh.
   Murni tampilan — logika matriks tidak berubah.

Verifikasi gabungan ronde ini: `go build/vet/test` bersih, `tsc` +
`next build` bersih (route /icon.svg terdaftar), regresi
`scripts/e2e.sh` tetap **343/343**, stack production di-restart dengan
build baru, dan uji ulang Chromium di atas lulus semua skenario
penentu dengan **nol error konsol** di seluruh sesi uji. DB utama
kembali seed murni (16 aset, Rp258.950.000 / Rp115.343.750, 6 pengguna,
6 peran).

## 20. Terapan Evaluasi UI/UX Terukur — Rekomendasi 1–6 (2026-10-28)

Evaluasi terukur (Chromium, 4 viewport × 8 halaman + uji kecepatan;
skor Responsif 8/10, Kecepatan 9/10, Clean View 8/10, tanpa cacat)
menghasilkan 8 rekomendasi. User memilih paket **1–6** (murah &
berdampak); butir 7 (header mobile ringkas) dan 8 (paginasi
preventif) SENGAJA tidak dikerjakan. Semua perubahan murni sisi web —
backend, kunci/API/skema settings tidak berubah. Angka before→after
diukur ulang dengan skrip yang sama di `~/workspace/.tmp/browser-test/eval/`
(`ukur-before.json` / `ukur-after.json`, teks kode diukur via Range).

1. **Kolom kode satu baris.** Kelas bersama `.kol-kode` di
   `globals.css` (monospace 12,5px + `white-space: nowrap` +
   `min-width: 120px`) menggantikan gaya inline monospace pada
   15 sel `td` + 16 sel `th` kolom kode di 11 halaman (inventaris,
   gudang, bast, peminjaman, persetujuan, migrasi, penghapusan,
   perawatan, opname, laporan, dokumen). Before: teks kode terukur
   membungkus — lebar kolom hanya 89px (desktop) / 55px (HP).
   After: `nowrap`, lebar kolom 120px, teks kode via Range = 15px
   (tepat satu baris) di desktop, HP inventaris, dan HP laporan.
   Wadah tabel tetap bergeser internal.
2. **Sidebar mobile tidak meregang.** Pada ≤860px `.sidebar` diberi
   `align-self: start` — baris grid `.shell` sebelumnya meregangkan
   sidebar setinggi 100vh. Before: tinggi sidebar di Peminjaman HP
   391px (isi ±241px, pita putih 150px). After: **249px** ≈ isinya.
   Desktop tidak berubah (sticky 100vh seperti semula).
3. **Modal: footer lengket + tombol ✕.** Kelas `.modal-actions`
   (`position: sticky; bottom: -20px`, margin negatif meniadakan
   padding kartu) untuk baris Simpan/Batal dan `.modal-x` (✕ di sudut
   header, aksi sama dengan Batal/Tutup). Berlaku untuk SELURUH pola
   `.modal` bersama — 8 modal: formulir Tambah Barang, Penerimaan,
   BAST, Peminjaman, Mutasi, Penghapusan, Tiket Perawatan, dan modal
   Detail Barang. Before (HP): tombol Simpan di `bottom: 1104` pada
   layar 844 — di bawah lipatan. After: `bottom: 798` — terlihat
   TANPA menggulir, ✕ terverifikasi menutup modal. Isi & validasi
   formulir tidak diubah.
4. **Target sentuh ≥40px, khusus layar sentuh/kecil.** Blok
   `@media (pointer: coarse), (max-width: 860px)`: `.btn.small`
   min-height 40px (Detail & Keluar 32 → **40px**), `.izin-item`
   min-height 40px (24 → **40px**) dengan centang 16 → **20px**, dan
   `.modal-x` 40px. Desktop berpenunjuk halus TIDAK berubah
   (Detail tetap 32px, izin-item tetap 24px — terukur).
5. **Indikator geser tabel + keterangan izin ≥11px.** `.table-wrap`
   memakai teknik scroll-shadow CSS murni (gradasi penutup
   `background-attachment: local` + bayangan tepi `scroll`) — tepi
   kanan berf ade selama tabel masih bisa digeser. Keterangan kunci
   izin di matriks peran kini kelas `.izin-kunci` 11,5px
   (before: `<small>` bawaan peramban 10,42px → after: **11,5px**).
6. **Label Pengaturan manusiawi + format ribuan.** `LABEL_KUNCI` di
   `app/pengaturan/page.tsx` memetakan ke-14 kunci settings ke label
   Bahasa Indonesia (mis. `approval.threshold_nilai_tinggi` → "Ambang
   Nilai Pengajuan Berjenjang (Rp)", `org.nama` → "Nama Organisasi");
   kunci teknis tetap tampil sebagai teks kecil sekunder di bawah
   label. Kolom bertipe `angka` kini `input` teks ber-`inputMode`
   numerik yang MENAMPILKAN `formatRibuan()` ("25.000.000") sementara
   state & payload API selalu string digit polos (penguraian menelan
   semua non-digit). Uji round-trip lewat UI terverifikasi: ketik
   `30000000` → tampil "30.000.000" → simpan → API membaca
   `"30000000"`; ketik bertitik `25.000.000` → simpan → API membaca
   `"25000000"` (dan nilai dipulihkan ke bawaan).

Verifikasi gabungan ronde ini: `tsc` + `next build` bersih, regresi
`scripts/e2e.sh` tetap **343/343, 0 gagal**, stack production
di-restart dengan build baru (API :8080, web :3000, pidfile `.run/`
diperbarui), DB utama kembali seed murni (16 aset, 6 pengguna,
6 peran, 0 transaksi, tabel settings tanpa override). Bukti visual:
screenshot `ukur-after-*` di folder eval yang sama.

## 21. Penyelarasan Docker Compose — Env, Seed & Bukti `up` dari Volume Kosong (2026-10-28)

Permintaan: "seed, atau jika ada env, disesuaikan di docker compose" —
Compose harus mencerminkan kode terkini (migrasi 000006 RBAC, Paket
Dinamis/settings, pemetaan env terbaru) sehingga satu perintah
`docker compose up --build` di mesin bersih menghasilkan aplikasi
siap pakai.

### 21.1 Audit env: yang benar-benar dibaca kode vs yang dipasok Compose

Sumber kebenaran: `internal/config/config.go` (satu-satunya pembaca
`os.Getenv` di backend) dan `web/lib/api.ts` (`NEXT_PUBLIC_API_URL`).

| Variabel | Dipakai untuk | Compose sebelum | .env.example sebelum | Status → tindakan |
|---|---|---|---|---|
| `PORT` | port dengar backend | `"8080"` inline | ada | pas; tetap 8080 di container, port host diatur `API_PORT` |
| `DB_DRIVER` | driver database | `mysql` inline | ada | pas |
| `DB_DSN` | koneksi MySQL | disusun dari `MYSQL_*` | ada | pas |
| `JWT_SECRET` | tanda tangan JWT | `${JWT_SECRET:-…}` | ada | pas |
| `JWT_TTL_HOURS` | masa berlaku token | **tidak dipasok** (bawaan kode 12 menutupi) | ada | **HILANG → ditambah** `${JWT_TTL_HOURS:-12}` |
| `SEED` / flag `-seed` | picu seeder saat boot | command `-seed` | ada (untuk non-Docker) | pas — satu mekanisme saja yang dipakai Compose (flag) |
| `UPLOAD_DIR` | folder bukti | `/app/uploads` + volume | ada | pas |
| `CORS_ORIGIN` | origin web yang diizinkan | `${CORS_ORIGIN:-http://localhost:3000}` | ada | pas |
| `MYSQL_DATABASE/USER/PASSWORD/ROOT_PASSWORD` | layanan mysql + susunan DSN | `${…:-default}` | ada | pas |
| `NEXT_PUBLIC_API_URL` (build arg web) | alamat API bagi browser | dari var `.env` bernama sama | ada | **diganti sumbernya**: kini dari `API_PUBLIC_URL` (lihat 21.3) |
| `API_PORT` / `WEB_PORT` / `MYSQL_PORT` | port terbit di host | **tidak ada** (8080/3000/3306 dikunci) | tidak ada | **HILANG → ditambah** sebagai sisi kiri pemetaan port |
| `restart` | kebijakan hidup layanan | **tidak ada** | — | **ditambah** `unless-stopped` untuk mysql/api/web |
| healthcheck api | gerbang web menunggu API siap | **tidak ada**; web `depends_on` tanpa syarat | — | **ditambah** healthcheck `wget` ke `/api/v1/health`; web `condition: service_healthy` |

### 21.2 Keputusan seed: tidak ada layanan seed terpisah

Audit `cmd/server/main.go` + `internal/database/seed.go` membuktikan
mekanisme yang ada sudah tepat untuk alur satu perintah, sehingga
**tidak ditambah service `seed` sekali jalan** — cukup kabel yang
sudah ada (Compose menjalankan `./inventrack-api -seed`):

- Urutan boot di kode: migrasi berversi → `database.Seed` (bila flag
  `-seed`/`SEED=true`) → server. Urutan dijamin kode, bukan skrip.
- **Idempoten**: `Seed` kembali segera bila `users > 0`; tidak ada
  jalur menggandakan data pada `up`/restart berikutnya (dibuktikan
  di 21.4).
- Isi seed = data contoh kanonik (organisasi, unit, gedung/ruangan,
  gudang+zona, kategori, vendor, **6 pengguna**, **16 aset**
  Rp258.950.000 / nilai buku Rp115.343.750, stok habis pakai, log
  awal) **plus** 6 peran bawaan + matriks izinnya dari
  `rbac.DefaultMatrix` — hasil migrasi 000006 ter-seed dari seeder,
  bukan dari berkas migrasi (migrasi hanya membuat tabel).
- Settings Paket Dinamis (migrasi 000005) **tidak butuh seed**:
  nilai bawaan hidup di registri kode `SettingsService`; baris tabel
  baru lahir saat Super Admin mengubah nilai (pola lazy).
- Peran bawaan juga dijaga `RoleRepo.EnsureDefaults()` di setiap
  boot (mengisi peran sistem yang hilang tanpa menimpa perubahan
  Super Admin) — jaring pengaman untuk DB lama pra-000006.

### 21.3 `API_PUBLIC_URL` → argumen build web, dan normalisasi URL

Instruksi: alamat API untuk browser diatur dari `.env` lewat
`API_PUBLIC_URL` (bawaan `http://localhost:8080/api/v1`) dan menjadi
argumen build `NEXT_PUBLIC_API_URL` di `Dockerfile.web`. Karena kode
web selalu menyambung jalur dengan awalan `/api/v1`, nilai berbentuk
dasar-lengkap itu akan menggandakan segmen (`/api/v1/api/v1/…`).
Solusinya **normalisasi di satu titik** (`web/lib/api.ts`):
`API_URL` membuang garis miring ekor dan akhiran `/api/v1` dari
`NEXT_PUBLIC_API_URL`, sehingga **kedua bentuk diterima** — origin
polos (`http://localhost:8080`) maupun dasar lengkap
(`http://localhost:8080/api/v1`, termasuk domain VPS/Tailscale).
Skenario laptop/Tailscale/VPS kini cukup: ubah `API_PUBLIC_URL` di
`.env` → `docker compose up -d --build web`.

`docker-compose.yml` juga ditata ulang: healthcheck MySQL tetap
`mysqladmin ping`; API menunggu `service_healthy` MySQL; web
menunggu `service_healthy` API; volume bernama `mysql_data` &
`uploads_data` tetap; **tidak ada nilai sensitif inline** — semua
lewat `${VAR:-default}` dari `.env`. `.env.example` ditulis ulang
dua kelompok (Compose vs backend langsung) dengan komentar Bahasa
Indonesia, tanda **WAJIB DIGANTI** pada `JWT_SECRET`,
`MYSQL_PASSWORD`, `MYSQL_ROOT_PASSWORD`, dan peringatan mengganti
kata sandi bawaan akun seed (`inventrack123`) setelah login pertama.

### 21.4 Bukti uji nyata (Podman, volume kosong)

Metode sama seperti §15–§16: daemon Docker tidak bisa di VM;
dipakai Podman 4.9.3 + podman-compose 1.0.6 pada **salinan sandbox
di luar repo** (`~/workspace/.tmp/ictest3`, dibersihkan sesudahnya).
Deviasi khusus sandbox (TIDAK masuk repo): jaringan host, injeksi
CA egress + argumen proxy untuk build, image dibangun dengan
isolasi chroot (langkah RUN via crun tersangkut di sandbox VM), dan
`depends_on` dilonggarkan ke `service_started` dengan gerbang manual
— alasannya: `podman exec`/healthcheck tidak dapat masuk ke
namespace container dari sandbox ini (`crun: open /proc/<pid>/ns/mnt:
Permission denied`), sehingga status health Podman tidak pernah
"healthy" di VM ini walau server di dalam container terbukti siap
(perintah healthcheck yang sama, `mysqladmin ping`, dijalankan
sebagai proses utama container sekali jalan: **"mysqld is alive"**;
`wget` untuk healthcheck API terverifikasi ada di image runtime).
Di host Docker normal, healthcheck & `service_healthy` berjalan
sebagaimana tertulis di Compose.

Langkah & hasil dari volume kosong:

1. `up` → MySQL siap (log "ready for connections").
2. API: log `skema database versi=6 dirty=false` → `seeder
   dijalankan` → `InvenTrack API berjalan`; `GET /api/v1/health`
   **200**.
3. Login Super Admin (akun seed) **200**; `GET /dashboard` =
   **16 aset, total perolehan 258950000, nilai buku 115343750**.
4. `GET /roles` = katalog **50 izin**, **6 peran** dengan hitungan
   izin persis matriks bawaan: Super Admin 50, Admin Inventaris 43,
   Pimpinan 20, Admin Unit 38, Auditor 22, Pegawai 8; cakupan &
   penanda sistem benar.
5. Web: `GET /login` **200**; bundle JS terverifikasi memuat
   `http://localhost:8080/api/v1` (dari `API_PUBLIC_URL`) **dan**
   regex normalisasi `api\/v1$` — jalur efektif = origin + `/api/v1`.
6. **Idempotensi**: API di-restart + `up` diulang → query langsung
   ke DB container: items **16**, users **6**, roles **6**,
   role_permissions **181** (50+43+20+38+22+8), organizations 1,
   stok 7 — tidak ada penggandaan. `schema_migrations` = versi 6,
   dirty 0.
7. `down -v` bersih; salinan sandbox dihapus; stack native VM
   (MySQL + API :8080 + web :3000) dipulihkan dan diverifikasi
   (health 200, dashboard kanonik, DB utama tetap seed murni);
   regresi `scripts/e2e.sh` (DB uji) tetap **343/343**.

## 22. SaaS Fase 1 — Fondasi Multi-Tenant, Master/Owner, Pendaftaran, Trial & Kunci Langganan (2026-10-30)

Permintaan: InvenTrack diubah menjadi SaaS — paket langganan
1/6/12 bulan + trial 1 bulan; daftar/login email/kata sandi (Google
menyusul); akun **Master** (pemilik platform) mengelola paket,
biaya, token Midtrans & mode, token Google Auth, monitoring
perusahaan & akun; **Owner** = akun perusahaan pertama yang
mendaftar dan membuat akun turunan; tiket pengaduan Owner → Master
dengan progres. Rancangan disetujui utuh; fase ini mengerjakan
**fondasinya saja** — billing Midtrans, panel Master penuh, Google
OAuth, dan tiket adalah fase berikutnya (skema tabelnya sudah
disiapkan sekarang).

### 22.1 Migrasi 000007_saas — skema tenancy

- Tabel `companies` (id, nama, status `aktif`/`suspend`,
  dibuat_pada). Backfill: perusahaan id=1 "PT Nusantara Karya"
  dibuat di migrasi; **semua** baris lama mendapat `company_id = 1`
  (kolom ditambah NULL → diisi → dijadikan NOT NULL DEFAULT 1).
- `users`: + `company_id` NULL (NULL hanya untuk Master) +
  `is_master`. `users.email` tetap **UNIK GLOBAL** — satu alamat =
  satu akun di seluruh platform.
- `company_id` (NOT NULL, terindeks) ditambahkan ke **semua tabel
  akar tenant**: organizations, units, buildings, floors, rooms,
  warehouses, warehouse_zones, categories, vendors, items,
  consumable_stocks, activity_logs, evidence_files, goods_receipts,
  basts, loans, approvals, mutations, disposals,
  maintenance_tickets, opname_sessions, notifications,
  notification_settings, roles, settings. Indeks unik yang dulu
  global dilonggarkan menjadi per-tenant: categories(name),
  rooms(code), warehouses(code), items(code),
  consumable_stocks(code), roles(name), settings — kunci utama
  settings berubah menjadi `(company_id, setting_key)`.
- **Pengecualian anak-via-induk** (didokumentasikan sesuai
  rancangan): `mutation_items`, `opname_items`, `approval_actions`,
  dan `role_permissions` TIDAK membawa company_id — keempatnya
  selalu diakses lewat induknya yang ber-company_id (batch/sesi/
  pengajuan/peran), dan setiap query induk kini tersaring tenant,
  jadi tidak ada jalur baca yang melewati induk. warehouse_zones
  sebenarnya anak warehouses, tetapi ikut diberi company_id karena
  murah dan di-query langsung oleh repo zona.
- Rename peran puncak: baris roles "Super Admin" tenant 1 **diubah
  nama di tempat** menjadi **Owner** (id & matriks izinnya sama);
  `users.role`/`extra_role` bernilai "Super Admin" ikut diganti.
- Tabel platform (skema sekarang, logika fase berikut): `plans`
  (nama, durasi_bulan, harga, keterangan, aktif, urutan),
  `subscriptions` (company_id, plan_id NULL untuk trial/manual,
  jenis trial/berbayar/manual, status baris, mulai, berakhir),
  `payments` (order_id unik, jumlah, status, snap_token, payload,
  paid_at), `platform_settings` (kunci PK, nilai_terenkripsi —
  tempat token Midtrans & Google terenkripsi di Fase 2/3).
- Down membalikkan semuanya (nama peran kembali, unik global,
  kolom & tabel SaaS dibuang). **Batas jujur down**: mengembalikan
  indeks unik global akan gagal bila saat itu sudah ada data
  multi-tenant yang duplikat antar perusahaan (dua kategori
  bernama sama di dua tenant, dst.) — wajar untuk DB uji; produksi
  tidak melakukan down lintas fase ini tanpa pembersihan data.

### 22.2 Plumbing tenant di backend

- **JWT** membawa `company_id` + `is_master`; `AuthChecked`
  menyegarkannya dari baris pengguna DB pada setiap request
  (bersama pola lama: peran/izin/cakupan). Klaim disusun satu
  sumber (`service.KlaimUntuk`) untuk login & register.
- **Semua repository tenant menyaring company_id**: pola yang
  dipakai — (a) method baca/list/next-number menerima `companyID`
  eksplisit dari service (yang mengambilnya dari `actor.CompanyID`);
  (b) method ubah memakai `company_id` dari struct yang sudah
  termuat tersaring sebagai pengaman Where; (c) insert mengisi
  `CompanyID` dari actor di service. Penomoran dokumen (GR, BAST,
  PJ, APR, MIG, DSP, SRV, OPN, BA*) kini **per perusahaan**.
  Agregat dashboard & semua laporan resmi ikut tersaring (sumbernya
  daftar barang/stok/lokasi per tenant).
- **Settings per-tenant**: `SettingsService.Untuk(companyID)`
  (salinan dangkal terikat tenant) dipakai handler, mesin
  persetujuan (aturan jenjang per perusahaan), notifikasi (template
  per perusahaan), dan kop cetak. `SeedTenantDefaults(companyID)`
  membuat 6 peran dari `rbac.DefaultMatrix` + baris organizations +
  `org.nama` = nama perusahaan untuk tenant baru.
- **RBAC per-tenant**: roles milik tenant; anti-terkunci Owner
  dihitung **dalam tenant yang sama** (Owner aktif terakhir
  perusahaan itu). Matriks Owner = matriks puncak lama (semua
  katalog) + izin baru; Admin Inventaris TIDAK diberi izin baru.
- **Penjaga grup route**: `TenantOnly` menolak token Master dari
  seluruh modul aplikasi dengan 403 berpesan "Akun Master tidak
  mengakses data perusahaan…"; `RequireMaster` menjaga
  `/api/v1/master/*` (token tenant → 403). `/auth/me` berada di
  luar kedua grup — Master dan tenant terkunci tetap dapat
  membacanya.
- **Akun Master seed**: `master@inventrack.local` / kata sandi
  bawaan yang sama seperti akun contoh (terdokumentasi, **wajib
  diganti**), nama "Master InvenTrack", company_id NULL,
  is_master=1, peran "Master", `hak_akses` kosong tegas — ia tidak
  memiliki izin tenant apa pun. Master dibuat oleh
  `database.SeedPlatform` yang berjalan **setiap boot** (idempoten)
  bersama perusahaan 1, tiga paket bawaan, dan langganan manual
  +10 tahun untuk tenant 1 agar demo & regresi tidak terkunci.

### 22.3 Pendaftaran, trial & kunci langganan

- `POST /api/v1/auth/register` {nama_perusahaan, nama, email,
  kata_sandi ≥ 8}: validasi Bahasa Indonesia; email dobel →
  **409**; satu transaksi DB: company → `SeedTenantDefaults` →
  user Owner → subscription trial (mulai sekarang, berakhir
  **+30 hari**). Balas `{token, user}` (auto-login) dengan profil
  sudah diperkaya perusahaan + langganan.
- **Status efektif dihitung**, tidak disimpan: dari subscription
  terakhir + status perusahaan — `suspend` (companies.status)
  menang atas segalanya; berakhir < sekarang → `kedaluwarsa`;
  jenis trial & masih berlaku → `trial`; selain itu `aktif`.
  `sisa_hari` dibulatkan ke atas. `/auth/me` & login menyertakan
  `jenis_akun`, `perusahaan {id, nama}`, `langganan
  {status_efektif, jenis, berakhir, sisa_hari}`.
- `SubscriptionGuard` (tenant saja, sesudah AuthChecked):
  kedaluwarsa → **402** `{code: "LANGGANAN_BERAKHIR"}`;
  suspend → **402** `{code: "PERUSAHAAN_DISUSP"}`. Allowlist
  prefix: `/auth/me`, `/billing/*`, `/tiket/*`, `/platform/*`
  (jalur fase berikut diizinkan dari sekarang).
- `GET /api/v1/billing/paket` — paket aktif untuk halaman
  Langganan (termasuk saat terkunci). `GET /api/v1/master/ringkasan`
  — hitungan perusahaan per status + total akun untuk panel Master.
- **Katalog izin baru** (rbac): `menu.langganan`, `billing.kelola`
  (grup Langganan), `menu.tiket`, `tiket.buat`, `tiket.balas`
  (grup Tiket Pengaduan — dipakai Fase 4). Menu kini **21**.
  Owner satu-satunya pemegang izin baru di matriks bawaan.

### 22.4 Frontend fase ini

- `/daftar`: formulir pendaftaran → register → dashboard; tautan
  timbal-balik dengan `/login`; login Master dialihkan ke panel
  Master.
- Panel Master di **`/platform`** (ringkasan dari
  `/master/ringkasan`) — BUKAN `/master`, karena jalur itu sudah
  lama adalah halaman **Data Master** milik tenant; menimpanya
  akan merusak modul yang ada.
- Sidebar: nama perusahaan **dinamis** dari `/auth/me`; lencana
  langganan di kartu pengguna ("Trial • sisa X hari" / "Aktif s.d.
  <tgl>" / "Berakhir" / "Ditangguhkan"); menu **Langganan** tampil
  untuk pemegang `menu.langganan` (menu Tiket sengaja belum
  ditampilkan — halamannya Fase 4).
- Layar kunci di AppShell: status `kedaluwarsa`/`suspend` dari
  `/auth/me` menggantikan konten dengan penjelasan + tombol ke
  `/langganan` + keluar. `/langganan`: status efektif + daftar
  paket + catatan pembayaran menyusul (Fase 2).

### 22.5 Verifikasi fase ini

- Migrasi naik/turun bersih di DB uji (reset penuh e2e: turun ke
  0 → naik ke **versi 7** → seed).
- `scripts/e2e.sh`: **384/384 pemeriksaan lulus** — seluruh seksi
  lama (S1–S22) hijau dalam konteks tenant 1 (asersi peran puncak
  disesuaikan ke "Owner"; menu Owner 21), ditambah seksi baru
  **S23 (40 pemeriksaan)**: register B → daftar barang kosong →
  buat barang di B → token A ambil barang B **404** & sebaliknya
  **404** (termasuk scan kode A) → pengguna B hanya berisi B →
  peran B = 6 bawaan dengan Owner → settings org B berubah tanpa
  memengaruhi A → token Master ke endpoint tenant **403** →
  token tenant ke `/master/ringkasan` **403** → register email
  dobel **409** → berakhir B digeser ke masa lalu (SQL uji) →
  endpoint barang B **402 LANGGANAN_BERAKHIR**, `/auth/me` &
  `/billing/paket` tetap **200**, tenant A tidak terkunci. Data B
  dibersihkan lagi di akhir S23 agar migrasi turun saat reset
  tidak tersangkut unik global (lihat batas down di 22.1).
- `go build`/`go vet`/`go test`/`gofmt` bersih; `tsc --noEmit` &
  `next build` bersih (route baru /daftar, /langganan, /platform
  terdaftar). DB utama di-reseed bentuk SaaS & stack native
  di-restart dengan build baru.

### 22.6 Peta fase berikutnya (disiapkan skemanya di fase ini)

- **Fase 2 — Billing**: checkout Midtrans Snap memakai `plans` &
  `payments` (order_id, snap_token, payload); webhook bertanda
  tangan → subscription berbayar baru dengan berakhir =
  **menumpuk** dari berakhir langganan berjalan (bukan dari
  tanggal bayar); token & mode sandbox/production dari
  `platform_settings` terenkripsi.
- **Fase 3 — Panel Master penuh**: CRUD paket & biaya, pengaturan
  token Midtrans/Google (terenkripsi di `platform_settings`),
  monitoring perusahaan & akun per baris, suspend/aktifkan &
  perpanjangan manual (jenis `manual` sudah dikenal status
  efektif).
- **Fase 3/4 — Google OAuth**: kredensial dari `platform_settings`;
  mencocokkan email akun yang ada; pendaftaran perusahaan baru
  lewat Google memakai jalur `Register` yang sama.
- **Fase 4 — Tiket pengaduan**: izin `menu.tiket`/`tiket.buat`/
  `tiket.balas` sudah di katalog & matriks Owner; prefix
  `/tiket/*` sudah di allowlist SubscriptionGuard (perusahaan
  terkunci tetap dapat mengadu).

### 22.7 Fase 2 — Billing Midtrans: pengaturan terenkripsi, checkout Snap, webhook (2026-10-30)

*(Penomoran: catatan fase ini menempati 22.7 karena 22.1–22.6
adalah dokumentasi Fase 1; isinya adalah dokumentasi Fase 2.)*

**Migrasi 000008_billing** — dua kolom penghubung saja:
`payments.redirect_url` (tautan halaman bayar Snap dari respons
Midtrans) dan `subscriptions.payment_id` (+ indeks). Arah panah
dari subscription ke payment karena urutan lahirnya memang begitu:
payment dibuat saat checkout, subscription baru lahir saat webhook
menyatakan lunas — satu payment membiayai tepat satu subscription,
dan trial/manual tidak punya payment (payment_id NULL).

**Pengaturan platform terenkripsi** (`service.PlatformSettingsService`
di atas `platform_settings` Fase 1). Kunci yang dikenal:
`midtrans_server_key`, `midtrans_client_key`, `midtrans_mode`
(`sandbox` bawaan | `production`), `google_client_id`,
`google_client_secret` (dipakai Fase 4). Semua nilai disimpan
**terenkripsi AES-256-GCM** (`util.EnkripsiPlatform`; kunci 32 byte
diturunkan SHA-256 dari env `PLATFORM_SECRET_KEY` — ditambahkan ke
`docker-compose.yml` & `.env.example` dengan tanda WAJIB DIGANTI;
mengganti frasa membuat nilai lama tak terbaca dan Master mengisi
ulang). Endpoint Master (`RequireMaster`): `GET /master/pengaturan`
mengembalikan token hanya sebagai `{diatur, ekor "…xxxx"}` — teks
penuh token tidak pernah meninggalkan server; `PUT
/master/pengaturan` bersifat parsial: field tak dikirim atau string
kosong = nilai lama dipertahankan, penghapusan resmi lewat field
`hapus_*` bernilai true; mode divalidasi dua nilai. `GET
/platform/public-config` (pengguna terautentikasi mana pun)
memaparkan hanya yang memang publik: `midtrans_terkonfigurasi`,
`midtrans_client_key` utuh (memang untuk Snap JS), `midtrans_mode`,
`google_terkonfigurasi`, `google_client_id`.

**Alur billing** (`service.BillingService`, dijaga izin
`billing.kelola` — bawaan hanya Owner):
`POST /billing/checkout {plan_id}` memvalidasi plan aktif (404/422)
dan konfigurasi (belum diatur → 422 "Pembayaran belum
dikonfigurasi oleh pengelola platform."), membuat baris `payments`
DULU (order_id `SUB-<companyID>-<unix>-<acak4>`, jumlah = harga plan
saat itu, status `menunggu`), lalu memanggil Snap
(`app.sandbox.midtrans.com` / `app.midtrans.com` menurut mode,
Authorization Basic base64(server_key + ":"), timeout 30 dtk).
Sukses → token + redirect_url disimpan; gagal (HTTP bukan 2xx /
timeout) → payment ditandai `gagal` dan klien menerima **502
berpesan ramah** tanpa rincian mentah Midtrans (kode HTTP Snap
hanya dicatat di payload internal). Checkout TIDAK PERNAH
menganggap pembayaran berhasil.
`GET /billing/status` membalas langganan berjalan (jenis, status
efektif, mulai, berakhir, sisa hari, nama paket) + riwayat
subscriptions & payments perusahaan aktor sendiri.

**Keamanan & idempotensi webhook** — `POST /webhooks/midtrans`
publik tanpa JWT (di luar grup terproteksi), keamanannya tanda
tangan resmi Midtrans: `signature_key = hex(sha512(order_id +
status_code + gross_amount + server_key))`, dibandingkan konstan-
waktu; server key diambil dari pengaturan platform terdekripsi
(mode tak relevan untuk verifikasi). Signature salah / platform
belum terkonfigurasi → **403**. Jumlah pada notifikasi harus sama
dengan jumlah payment. Pemetaan: `settlement` atau `capture`
(fraud `accept`) → **lunas**; `pending`/`capture` fraud
`challenge` → menunggu; `deny`/`cancel` → gagal; `expire` →
kedaluwarsa; status lain diabaikan. Transisi lunas berjalan dalam
satu transaksi DB bersama penerbitan subscription-nya, dan
**idempoten**: payment yang sudah lunas tidak diproses lagi —
webhook yang sama dikirim ulang (Midtrans memang mengirim ulang)
membalas 200 tanpa memperpanjang dua kali; notifikasi sah untuk
order tak dikenal juga 200 tanpa perubahan. Masa periode baru
**menumpuk**: mulai = berakhir langganan berjalan bila masih
berlaku (trial pun dihitung), selain itu dari sekarang; berakhir =
mulai + `durasi_bulan` plan (AddDate kalender).

**Frontend /langganan**: kartu status (jenis berbahasa, tanggal
mulai/berakhir, sisa hari, bilah proporsi masa berjalan), kisi
paket dari `/billing/paket`, tombol "Pilih & Bayar" → checkout →
snap.js dimuat dinamis sesuai mode dari public-config →
`window.snap.pay` dengan callback Bahasa Indonesia (sukses/pending
menyegarkan status + catatan bahwa konfirmasi resmi datang via
webhook; tutup/error berpesan wajar). Belum terkonfigurasi →
tombol nonaktif + keterangan. Tabel riwayat pembayaran &
langganan dari `/billing/status`; pengguna tanpa `billing.kelola`
melihat kartu ringkas dari /auth/me dan catatan bahwa pembayaran
adalah wewenang Owner. AppShell kini juga mengecualikan `/tiket`
dari layar kunci (selain `/langganan`), selaras allowlist guard.

**Verifikasi (S24)**: Master PUT kunci dummy → GET ter-masking
dengan asersi negatif teks penuh; checkout dummy dari VM uji
membalas 502 terkendali (gerbang Midtrans tak terjangkau klien Go
dalam batas waktu dari jaringan ini — payment tercatat `gagal`,
order_id tetap ada); **simulasi webhook** bertanda tangan sah atas
order itu melunasi & menerbitkan langganan yang menumpuk tepat
dari akhir trial, pengiriman ulang tidak mengubah apa pun,
signature salah 403; perusahaan kedaluwarsa tetap boleh checkout
(dari allowlist) dan settlement-nya menghitung dari sekarang lalu
membuka kunci; tanpa `billing.kelola` → 403; akhir seksi kunci
dummy dihapus lagi lewat `hapus_*` sehingga platform_settings
kembali kosong seperti seed.

### 22.8 Fase 3 — Panel Master penuh: perusahaan, akun, paket, pembayaran (2026-10-30)

> Catatan penomoran: draf awal fase ini menyebut dokumentasinya
> "§22.3", tetapi §22.3 sudah terisi dokumentasi pendaftaran &
> kunci langganan Fase 1, dan Fase 2 memakai §22.7 — jadi Fase 3
> didokumentasikan di sini sebagai **§22.8** agar urutan bab tetap
> kronologis.

Panel Master berubah dari ringkasan tunggal menjadi panel
pengelolaan platform penuh. Semua endpoint baru berada di grup
`/master/*` yang sama (dijaga `RequireMaster`): token tenant
(Owner maupun Admin) menerima 403 dan tanpa token 401.

**Backend** (`service/platform_admin_service.go`,
`handler/master_admin_handler.go`, perluasan `repository/saas_repo.go`):

- `GET /master/perusahaan?q=&status=&halaman=&per_halaman=` —
  daftar perusahaan dengan pencarian (nama perusahaan / nama /
  email Owner) dan saring **status efektif**. Status efektif
  *dihitung* per perusahaan (`LanggananDari`: suspend > kedaluwarsa
  > trial > aktif) lalu disaring di memori setelah paginasi dasar —
  disengaja agar saringan selalu konsisten dengan status yang
  ditampilkan; volume perusahaan masih kecil sehingga biaya
  hitung-per-baris dapat diterima. Kolom: owner, jml_akun,
  jml_barang, langganan efektif, dibuat_pada.
- `GET /master/perusahaan/:id` — detail: info + Owner + langganan
  efektif + daftar akun + hitungan ringkas (barang, peminjaman,
  pengajuan) + riwayat subscriptions & payments (dengan nama
  paket). Id tak ada → 404.
- `POST /master/perusahaan/:id/suspend {alasan?}` & `/aktifkan` —
  mengubah `companies.status`. Tindakan Master **dicatat ke
  activity_logs perusahaan sasaran** (pelaku tercatat sebagai
  Master beserta alasannya, aksi `COMPANY_SUSPEND` /
  `COMPANY_ACTIVATE`) — perusahaan dapat melihat jejaknya, dan
  Master tidak menulis ke log perusahaan lain secara diam-diam.
- `POST /master/perusahaan/:id/perpanjang {bulan} ATAU {tanggal}`
  `+ {catatan?}` — perpanjangan manual: subscription baru jenis
  `manual`, status `aktif`, tanpa payment. Mulai = max(sekarang,
  berakhir berjalan bila masih masa depan) sehingga perpanjangan
  untuk perusahaan yang masih aktif MENUMPUK, dan untuk yang
  kedaluwarsa mulai dari sekarang; mode tanggal menetapkan
  berakhir = tanggal 23:59:59. Tepat satu dari bulan/tanggal wajib
  diisi; bulan ≤ 0 / > 120, tanggal tak sah atau lampau → 422.
  Catatan Master masuk deskripsi log `SUBSCRIPTION_EXTEND`
  (tabel subscriptions tidak punya kolom catatan — disengaja,
  tidak menambah skema untuk satu kolom teks bebas).
- `GET /master/akun` — akun TENANT saja (akun Master tidak pernah
  dicampur ke daftar ini), lengkap dengan perusahaan, peran,
  aktif, dibuat; cari nama/email/perusahaan; saring perusahaan &
  status. `POST /master/akun/:id/nonaktifkan|aktifkan` dengan
  PENJAGA: target akun Master → 422, target = diri sendiri → 422.
  Token akun yang dinonaktifkan langsung mati lewat `AuthChecked`
  (perilaku lama, tanpa perubahan).
- Paket CRUD: `GET /master/paket` (SEMUA paket termasuk nonaktif —
  berbeda dari `/billing/paket` yang hanya aktif),
  `POST /master/paket` (nama wajib, durasi > 0, harga ≥ 0),
  `PUT /master/paket/:id` (parsial + sakelar aktif),
  `DELETE /master/paket/:id` — paket yang pernah dirujuk payments
  ATAU subscriptions ditolak 422 berpesan persis "paket sudah
  memiliki riwayat — nonaktifkan saja"; belum dirujuk → terhapus.
- `GET /master/pembayaran?status=` — payments lintas perusahaan
  (perusahaan, paket, order_id, jumlah, status, dibuat, paid_at)
  + ringkasan {total_lunas, lunas_bulan_ini, jumlah per status}
  dari agregat SQL (`StatistikPembayaran`; "bulan ini" =
  `paid_at >= YYYY-MM-01` bulan berjalan).
- `GET /master/ringkasan` diperluas: `pendapatan {total_lunas,
  bulan_ini}`, `berakhir_7_hari` (hanya status trial/aktif dengan
  sisa ≤ 7 hari, urut berakhir menaik, maks 10), `pendaftaran_terbaru`
  (5 perusahaan terakhir), `pembayaran_terbaru` (5 transaksi).

**Migrasi 000009_users_created_at**: tabel `users` sejak 000001
ternyata tidak punya kolom waktu pembuatan, padahal panel Master
membutuhkan kolom "dibuat" untuk akun. Migrasi menambah
`created_at TEXT NOT NULL DEFAULT (CURRENT_TIMESTAMP)` mengikuti
pola tabel lain; model memaparkannya sebagai `dibuat_pada`
(hanya-baca dari sisi GORM, `<-:false`). Akun lama mendapat cap
waktu saat migrasi diterapkan — itulah nilai jujurnya (bukan
tanggal pendaftaran asli yang memang tidak pernah dicatat).

**Guard langganan diperhalus** (`middleware.SubscriptionGuard`) —
KEPUTUSAN FASE 3 yang disengaja: allowlist kini BERBEDA per status.
Kedaluwarsa tetap seperti Fase 1 (`/auth/me`, `/billing/*`,
`/tiket/*`, `/platform/*` — perusahaan boleh membayar sendiri
untuk membuka kunci). **Suspend hanya menyisakan `/auth/me` +
`/tiket/*`** — billing ikut tertutup, karena penangguhan adalah
tindakan penegakan oleh Master (sengketa/penyalahgunaan), bukan
keterlambatan bayar; jalan keluarnya menghubungi Master lewat
tiket pengaduan, bukan membayar. Pesan 402 `PERUSAHAAN_DISUSP`
diperbarui menyebut hal ini. AppShell selaras: layar kunci suspend
menjadikan tombol "Buka Tiket Pengaduan" sebagai jalan utama
(bukan lagi /langganan), dan /langganan tidak lagi dikecualikan
dari layar kunci untuk perusahaan suspend (halaman tiketnya
sendiri tiba di Fase 4).

**Frontend** — shell Master tersendiri `components/MasterShell.tsx`
+ `app/platform/layout.tsx` (BUKAN AppShell tenant): sidebar
Dashboard, Perusahaan, Akun, Paket Langganan, Pembayaran,
Pengaturan Platform; nama Master + lencana "Akun Master" + Keluar;
penjaga sesi meniru AppShell (menunggu `sesiSiap`, tanpa token →
/login, akun tenant → /dashboard). Dashboard memakai ringkasan
yang diperluas (8 kartu termasuk pendapatan bulan ini & total,
daftar berakhir ≤ 7 hari, pendaftaran & pembayaran terbaru).
Halaman perusahaan: tabel + pencarian + chip status + paginasi,
klik baris → detail (kartu info, tabel akun, dua riwayat, tombol
Suspend/Aktifkan dengan `confirm()` berpenjelasan, modal
Perpanjang dengan pilihan cepat 1/6/12 bulan atau tanggal khusus
+ catatan). Halaman akun: tabel global + saring; tombol tindakan
disembunyikan untuk akun sendiri (penjaga tercermin di tampilan,
penegakan tetap di server). Halaman paket: modal buat/edit
validasi Bahasa Indonesia pola `noValidate` yang ada + sakelar
aktif + hapus yang menampilkan pesan penjaga server apa adanya.
Halaman pembayaran: kartu ringkasan + tabel + saring status.
Halaman pengaturan: formulir di atas GET/PUT `/master/pengaturan`
Fase 2 — radio mode Sandbox/Production; Server Key, Client Key &
Google Client Secret sebagai input kata sandi (placeholder
menampilkan ekor ter-masking bila sudah diatur; kosong = tidak
berubah; centang hapus memakai kontrak `hapus_*`); Google Client
ID teks; URL webhook Midtrans dan **URL callback Google
`<origin>/api/v1/auth/google/callback`** tampil hanya-baca siap
salin untuk didaftarkan di Google Cloud Console (dipakai Fase 4).
Klien API dikumpulkan sebagai `apiMaster` di `lib/api.ts`; label
status bersama di `lib/platform.ts`.

**Verifikasi (S25, total regresi 540/540)**: matriks otorisasi 13
endpoint baru × (Owner 403, Admin 403, tanpa token 401); paket
uji dibuat Master → tampil di Owner → harga diubah → checkout
Owner membuktikan payment berjumlah harga BARU (kunci dummy,
502 terkendali) → settlement webhook S24 melunasi → ringkasan
Master memuat `total_lunas` & `bulan_ini` persis nilai itu,
perusahaan uji muncul di `pendaftaran_terbaru`, dan sesudah
berakhirnya digeser ke +3 hari (SQL) ia muncul di
`berakhir_7_hari`; paket dinonaktifkan → hilang dari Owner;
hapus paket bersejarah → 422 berpesan penjaga; paket tanpa
riwayat → terhapus; akun turunan dinonaktifkan Master → tokennya
401 → diaktifkan → pulih; nonaktifkan akun Master → 422; suspend
→ aplikasi 402 `PERUSAHAAN_DISUSP` DAN `/billing/status` +
`/billing/paket` ikut 402 sedangkan `/auth/me` tetap 200 →
diaktifkan → pulih 200; perpanjang: masukan kosong / bulan 0 /
negatif / bulan+tanggal → 422, perpanjang 1 bulan atas perusahaan
kedaluwarsa → aktif dengan riwayat teratas jenis `manual` dan
berakhir ≈ sekarang + 1 bulan, mode tanggal → berakhir persis
tanggal yang diminta; detail perusahaan 999999 → 404. Akhir seksi
semua data uji dibersihkan (perusahaan lewat
`bersih_perusahaan`, paket uji terhapus lewat API sesudah
rujukannya bersih, `platform_settings` dikosongkan) dan DB uji
dikembalikan ke seed murni oleh skrip.

### 22.9 Fase 4 (bagian A) — Login dengan Google: OAuth, provisioning otomatis, jahitan uji (2026-10-30)

Login dengan Google menutup janji Fase 2 (kredensial Google di
pengaturan platform) dan Fase 1 (tombol & katalog izinnya). Alur
penuhnya navigasi browser, bukan panggilan API dari frontend:

1. `GET /api/v1/auth/google/start` (**publik**) — kredensial
   Google (Client ID/Secret dari `platform_settings` terenkripsi,
   dibaca lewat `PlatformSettingsService.Ambil()`) belum lengkap →
   **302 ke `<APP_PUBLIC_URL>/login?error=google_belum_diatur`**.
   Lengkap → state dibuat dan **302 ke
   `https://accounts.google.com/o/oauth2/v2/auth`** dengan
   `client_id`, `redirect_uri` efektif, `response_type=code`,
   `scope=openid email profile`, `state`, `prompt=select_account`.
2. State adalah token anti-CSRF buatan sendiri: JSON
   `{mode:"login", nonce acak, exp}` + tanda tangan
   **HMAC-SHA256 memakai rahasia JWT server**, kedaluwarsa **10
   menit**, format base64url `muatan.tanda-tangan`
   (`GoogleService.BuatState/VerifikasiState`).
3. `GET /api/v1/auth/google/callback` (**publik**) — parameter
   `error` dari Google / `code` kosong → `google_gagal`; state
   tidak sah → `google_state`; selain itu kode ditukar di
   `https://oauth2.googleapis.com/token` lalu profil dibaca dari
   `https://openidconnect.googleapis.com/v1/userinfo` (timeout 10
   detik per panggilan).

**Pencocokan pengguna dari email** (unik global sejak Fase 1),
sesudah syarat mutlak **`email_verified=true`** (selain itu
`google_email_belum_terverifikasi`):

- dikenal & aktif → JWT diterbitkan dengan **pembangun klaim yang
  sama seperti login kata sandi** (`service.KlaimUntuk`), dan
  `users.google_sub` (kolom baru migrasi 000010, terindeks)
  ditautkan bila masih kosong (`UserRepo.SetGoogleSub`).
- dikenal & nonaktif → `akun_nonaktif`.
- **belum dikenal → PROVISIONING OTOMATIS** — keputusan desain
  fase ini: satu tombol "Lanjutkan dengan Google" melayani daftar
  DAN masuk, pengguna tidak memilih alur dulu. Dalam satu
  transaksi (`SaasService.DaftarkanDariGoogle`, meniru
  `Register`): perusahaan baru — nama bawaan **"<Nama Google>
  Company"** bila profil membawa nama, selain itu bagian lokal
  email; dapat diganti Owner kemudian — + `SeedTenantDefaults`
  (6 peran & matriks, organisasi, nama kop) + akun **Owner**
  dengan kata sandi **acak yang tidak pernah dipakai** (masuk
  selalu lewat Google; kata sandi dapat diatur belakangan dari
  Profil) dan `google_sub` terisi + **langganan trial 30 hari**.

Hasil akhir selalu pengalihan: sukses → **302 ke
`<APP_PUBLIC_URL>/auth/google/selesai#token=<jwt>`** — token di
*fragment* sehingga tidak dikirim ke server mana pun dan tidak
masuk log akses; kegagalan → `/login?error=<kode>` tanpa
membocorkan rincian (`google_gagal`, `google_state`,
`google_belum_diatur`, `google_email_belum_terverifikasi`,
`akun_nonaktif` — diterjemahkan halaman login menjadi kalimat
Indonesia).

**Konfigurasi baru**: env `APP_PUBLIC_URL` (origin publik web,
bawaan `http://localhost:3000`) & `GOOGLE_REDIRECT_BASE` (opsional,
bawaan = APP_PUBLIC_URL) di `config.Config`; redirect_uri efektif
= basis + `/api/v1/auth/google/callback`
(`Config.GoogleRedirectURI()`), dipasok juga ke
`docker-compose.yml` & `.env.example`. `GET /master/pengaturan`
kini memuat field terhitung **`google_redirect_uri`** (diisi
handler dari `GoogleService.Cfg`) dan panel Pengaturan Platform
menampilkannya sebagai URL callback yang harus didaftarkan —
menggantikan perkiraan dari `window.location.origin` (tetap
menjadi cadangan bila field absen).

**Jahitan uji**: pengambilan profil berada di balik field fungsi
`GoogleService.AmbilProfil` (produksi: `AmbilProfilGoogleHTTP`;
uji: profil tersimulasi). Inti pencocokan/provisioning adalah
`SelesaikanProfil(profil)` yang bebas jaringan — diuji unit
(SQLite in-memory) untuk: state sah/rusak/kedaluwarsa/rahasia
lain; pengguna lama → sesi + `google_sub` tertaut; email baru →
perusahaan "Sinta Company" + Owner + `google_sub` + trial ±30
hari + 6 peran bawaan, dan masuk kedua tidak menggandakan
perusahaan; tanpa nama → nama perusahaan dari bagian lokal
email; nonaktif → tertolak; `email_verified=false` → tertolak
tanpa membuat apa pun.

**Perubahan kontrak yang menyertai**: `GET
/platform/public-config` dipindah ke grup **publik** — tombol
Google di /login & /daftar harus tahu status konfigurasi SEBELUM
sesi ada. Semua nilainya memang publik menurut desain Fase 2
(client key Snap & client id Google; server key/secret tidak
pernah ikut), jadi tidak ada kebocoran baru. Satu asersi S24
disesuaikan (tanpa token: 401 → 200, dengan asersi negatif server
key dipertahankan) dan dikomentari sebagai penyesuaian Fase 4 di
skrip. Frontend memakai varian anonim `api.konfigurasiPublik()`.

**Frontend**: komponen `components/TombolGoogle.tsx` (memuat
konfigurasi publik; belum terkonfigurasi → tombol nonaktif +
keterangan "Login Google belum diaktifkan pengelola platform.";
terkonfigurasi → tautan navigasi ke `<API>/auth/google/start`)
di /login & /daftar; halaman **`/auth/google/selesai`** membaca
token dari fragment, segera membersihkan fragment dari riwayat
(`history.replaceState`), menukar token menjadi sesi lewat
`store.masukDenganToken` (token → `GET /auth/me`), lalu
mengarahkan Master → `/platform`, tenant → `/dashboard`.

**Batas jujur**: alur hidup penuh (memilih akun Google asli
sampai sesi terbit) TIDAK dapat dibuktikan dari VM pengembangan
ini — ia membutuhkan **Client ID & Secret asli dari Google Cloud
Console milik Zepi** dengan **redirect URI persis
`google_redirect_uri` di atas terdaftar** sebagai *Authorized
redirect URI*, dan pertukaran kode dari server produksi. Yang
dibuktikan di sini (S26): perilaku start/callback dari VM —
belum terkonfigurasi → `google_belum_diatur`; dummy terpasang →
302 ke accounts.google.com memuat client_id dummy, redirect_uri
terenkripsi-URL yang benar, scope & state; callback state rusak
→ `google_state`; callback code palsu dengan state sah → 302
`google_gagal`, **bukan 500** (penukaran ke Google gagal
terkendali apa pun sebab jaringannya). Pencocokan &
provisioningnya dibuktikan uji unit lewat jahitan profil.

### 22.10 Fase 4 (bagian B) — Tiket pengaduan Owner → Master dengan progres (2026-10-30)

Tiket adalah saluran resmi perusahaan mengadu ke Master —
sekaligus jalan keluar perusahaan yang terkunci (lihat perbaikan
allowlist di bawah).

**Model** (migrasi 000010, satu paket dengan `google_sub` di
§22.9): `tickets` (id, company_id, dibuat_oleh, kategori, prioritas,
judul, status, progres 0–100, dibuat_pada, diperbarui_pada,
ditutup_pada NULL) + `ticket_messages` (id, ticket_id,
pengirim_id NULL untuk sistem, sisi `owner|master|sistem`, isi,
dibuat_pada). Berbeda dari tabel tenant biasa, tiket dibaca dari
DUA sisi: tenant selalu tersaring `company_id` aktor (perusahaan
lain → **404**, kaidah isolasi Fase 1), Master lintas perusahaan
di bawah `RequireMaster`. `ticket_messages` adalah anak yang
selalu diakses lewat tiket induknya.

**Status & progres**: `baru → diproses → menunggu (Menunggu Info)
→ selesai → ditutup`. Kemajuan hanya diubah Master lewat
`PUT /master/tiket/:id/kemajuan {status?, progres?}`: progres
tervalidasi 0–100; **status selesai memaksa progres 100**; status
ditutup mengisi `ditutup_pada`; tiket ditutup bersifat akhir
(balas/kemajuan → 422). Perusahaan menutup tiketnya sendiri
(`POST /tiket/:id/tutup`) hanya dari status selesai. **Setiap
perubahan kemajuan yang efektif** menulis `ticket_messages` sisi
sistem berkalimat jelas (`"Status diubah menjadi Diproses •
Progres 50%"`) DAN notifikasi dalam aplikasi
(`notifications`, `RecipientRole: "Owner"`, judul "Kemajuan tiket
pengaduan") — disisipkan langsung lewat `NotificationRepo.Insert`,
bukan `NotifService.Emit`, karena Emit mensyaratkan pemicu
peristiwa inventaris yang dikenal sedangkan tiket adalah
peristiwa platform. Kemajuan yang nilainya sama dengan keadaan
tidak menulis apa pun (tanpa pesan/notifikasi hampa).

**Endpoint tenant** (izin katalog Fase 1: lihat `menu.tiket`,
buat `tiket.buat`, balas `tiket.balas`): `GET /tiket` (saring
status + paginasi + hitungan per status milik sendiri),
`POST /tiket` (kategori Teknis/Pembayaran/Akun/Lainnya, prioritas
Rendah/Sedang/Tinggi bawaan Sedang, judul & isi wajib → 201,
pesan pertama = isi, sisi owner), `GET /tiket/:id` (detail +
utas kronologis), `POST /tiket/:id/pesan`, `POST /tiket/:id/tutup`.
**Endpoint Master**: `GET /master/tiket` (saring
status/prioritas, cari judul/nama perusahaan, hitungan per
status, paginasi), `GET /master/tiket/:id` (+ info perusahaan &
pembuat), `POST /master/tiket/:id/pesan`,
`PUT /master/tiket/:id/kemajuan`, dan `GET /master/ringkasan`
kini memuat **`tiket_terbuka`** (baru+diproses+menunggu, dari
`TicketRepo.HitunganTerbuka` yang dipasang opsional ke
`SaasService`).

**Perbaikan bug laten `jalurBebas`** (middleware
SubscriptionGuard): allowlist memakai entri awalan `"/tiket/"`,
sedangkan pencocokannya awalan-TEKS terhadap path penuh —
akibatnya path persis `/api/v1/tiket` (GET daftar & **POST buat
tiket**) TIDAK cocok dan perusahaan kedaluwarsa akan terhalang
402 justru saat hendak mengadu. Entri allowlist kini `"/tiket"`
(tanpa garis miring ekor) di daftar kedaluwarsa maupun suspend;
S27 mengunci perilaku ini (Owner kedaluwarsa: `GET /items` 402,
`POST /tiket` 201). AppShell sudah mengecualikan `/tiket` dari
layar kunci untuk kedua status — terverifikasi tidak berubah.

**Frontend tenant**: menu "Tiket Pengaduan" kini tampil di
AppShell (kunci `tiket`); `/tiket` — chip saring status dengan
hitungan, tabel (chip status berwarna, bilah progres, lencana
prioritas, waktu), modal Buat Tiket validasi Indonesia;
`/tiket/[id]` — kartu kemajuan, utas gaya percakapan
(`components/tiket-ui.tsx`: owner kanan, master kiri, sistem di
tengah), kotak balas (disaring izin `tiket.balas`), tombol Tutup
Tiket saat selesai. **Frontend Master**: menu Tiket Pengaduan di
MasterShell dengan **lencana jumlah terbuka** (dari ringkasan,
disegarkan tiap pindah halaman); `/platform/tiket` — kartu
hitungan per status yang dapat diklik, pencarian & saringan,
tabel; `/platform/tiket/[id]` — utas + panel kemajuan (pilih
status, penggeser + angka progres yang saling cermin, status
selesai mencerminkan progres 100) + kotak balas Master.

**Verifikasi Fase 4 (S26 + S27)**: S26 Google HTTP (diuraikan di
§22.9) dan S27 alur tiket penuh: Owner buat tiket → Master
menemukannya lewat pencarian + `tiket_terbuka` ringkasan naik →
Master balas & kemajuan diproses/50 → Owner membaca status,
progres, pesan sistem, dan notifikasi kemajuan → Owner balas →
Master selesai (progres terpaksa 100 tanpa dikirim) → Owner
tutup (`ditutup_pada` terisi) → balas lagi 422 dari kedua sisi;
tutup tiket belum selesai → 422; validasi kategori/judul/isi →
422; progres >100 & kemajuan kosong → 422. Isolasi: perusahaan B
ke tiket A → 404 (baca & balas), Admin Inventaris tanpa izin
tiket → 403, token tenant ke `/master/tiket` → 403, tanpa token
→ 401, dan Owner perusahaan kedaluwarsa tetap `POST /tiket` 201.
Data uji dibersihkan (`bersih_perusahaan` + pesan yatim), dan
`tiket_terbuka` ringkasan kembali ke nilai awal. **Total regresi
gabungan sesudah Fase 4: 614/614 pemeriksaan lulus** (540 warisan
Fase 1–3 + S26 & S27 + penyesuaian S24), ditambah 6 uji unit Go
untuk logika Google (state & provisioning) di paket service.

### 22.11 Penutup SaaS — peta empat fase, gerbang akhir Fase 5 & yang menunggu kredensial (2026-10-30)

**Peta empat fase** (semua commit lokal, ter-push gabungan di
Fase 5):

| Fase | Commit | Isi | Migrasi | Regresi |
|---|---|---|---|---|
| 1 | `1d60c88` | Fondasi multi-tenant, Master/Owner, daftar + trial, kunci 402 | 000007 | 384/384 |
| 2 | `ff00d83` | Billing Midtrans: pengaturan terenkripsi, checkout Snap, webhook idempoten | 000008 | 432/432 |
| 3 | `55d32c3` | Panel Master penuh: perusahaan, akun, paket, pembayaran, pengaturan | 000009 | 540/540 |
| 4 | `8f4ccdf` | Login Google (OAuth + provisioning otomatis) & tiket pengaduan berprogres | 000010 | 614/614 |

**Gerbang akhir Fase 5** (tanpa fitur baru — verifikasi & kirim):

- Regresi penuh `scripts/e2e.sh` dijalankan dari bersih satu
  kali: **614/614 lulus, 0 gagal, exit 0**. `go build`, `go vet`,
  `go test ./...`, `gofmt -l` bersih; `tsc --noEmit` & `next
  build` bersih.
- **Uji browser** (Chromium asli VM 155 + puppeteer-core, masuk
  lewat redirect `file://` seperti ronde sebelumnya):
  **14/14 langkah lulus, 0 error konsol**. Alurnya: daftar
  perusahaan uji lewat UI → mendarat di dashboard dengan lencana
  "Trial • sisa 30 hari" → `/langganan` memuat kartu status trial
  + tepat 3 paket dengan tombol bayar → buat tiket lewat UI
  (status Baru) → login Master: perusahaan uji tampil di
  `/platform/perusahaan`, tiket tampil di antrean → Master
  membalas lewat UI & menyimpan kemajuan **Diproses 50%** →
  Owner masuk lagi dan melihat status Diproses, progres 50%,
  balasan Master, dan pesan sistem "Status diubah menjadi
  Diproses • Progres 50%".
- Perusahaan uji kemudian **dibersihkan menyeluruh** dari DB
  utama per `company_id` (termasuk `role_permissions` &
  `ticket_messages` lewat induknya — satu-satunya FK skema
  memang di sana). Keadaan akhir DB utama: 1 perusahaan,
  7 pengguna, 3 paket, `platform_settings` 0, `payments` 0,
  `tickets` 0 — seed SaaS bersih; stack production berjalan
  dengan build final (API skema v10).
- **Catatan alat**: Chromium 155 di VM kini menolak start tanpa
  WebGL domain policy ("Hatch WebGL domain policy is required
  for browser startup"). Solusinya switch
  `--hatch-webgl-allowed-domains-file=<berkas>` +
  `--hatch-webgl-allowed-domains-sha256=<sha256 berkas>`; format
  berkas: baris pertama `hatch-webgl-allowed-domains-v1`, lalu
  domain terurut (satu per baris, diakhiri newline, ≤ 4096 byte).
  Policy uji berisi `example.com` — alur yang diuji tidak memakai
  WebGL sama sekali.
- Dokumentasi pengguna: **PANDUAN §12** (langkah pertama Master,
  alur Owner, tabel perilaku kunci kedaluwarsa vs suspend) dan
  angka regresi di PANDUAN §6 & README_DEV diperbarui.

**Yang menunggu kredensial/tindakan Zepi** (kode selesai; ini
memang hanya bisa lahir dari akun miliknya):

1. Ganti sandi bawaan `master@inventrack.local` & keenam akun
   seed perusahaan #1. Celah yang diketahui: belum ada menu ganti
   sandi khusus Master — sementara lewat pembaruan hash bcrypt
   di DB (tercatat juga di PANDUAN §12.1).
2. **Kunci Midtrans asli** (Sandbox untuk uji, Production untuk
   live) diisi Master di `/platform/pengaturan`. Webhook sungguhan
   juga butuh URL publik HTTPS saat deploy ke VPS — daftarkan
   `<domain>/api/v1/webhooks/midtrans` di dashboard Midtrans.
3. **Client ID/Secret Google Cloud** asli + daftarkan URL
   callback yang tampil di `/platform/pengaturan` sebagai
   Authorized redirect URI — sesudah itu Login Google hidup.
4. Ganti `PLATFORM_SECRET_KEY` di production (menggantinya
   membuat token tersimpan tak terbaca — Master mengisi ulang)
   dan `JWT_SECRET`, sesuai peringatan `.env.example`.

### 22.12 Lanjutan SaaS — ganti kata sandi Master dari aplikasi (2026-10-30)

Menutup celah butir 1 di §22.11: sandi Master dulu hanya dapat
diganti lewat pembaruan hash bcrypt di DB; kini ada jalurnya di
aplikasi, atas persetujuan Zepi sesudah laporan Fase 5.

- **Endpoint** `PUT /api/v1/master/sandi` (grup `RequireMaster`)
  `{sandi_saat_ini, sandi_baru}` → handler `MasterGantiSandi` →
  `PlatformAdminService.GantiSandiMaster` (aktor dari konteks
  `AuthChecked`; service memuat ulang baris penggunanya dan
  menegaskan `is_master` sebagai pertahanan berlapis) →
  `UserRepo.UpdatePasswordHash`. Aturan: sandi saat ini
  diverifikasi **bcrypt** — keliru membalas **401** `"Kata sandi
  saat ini salah."` lewat tipe error baru `ErrSandiSalah` yang
  dipetakan `writeServiceError`; sandi baru **minimal 8 karakter**
  dan **tidak boleh sama** dengan sandi saat ini — pelanggaran
  **422** (`ErrValidasi`). Sukses: hash bcrypt baru disimpan,
  dibalas `200 {pesan: "Kata sandi berhasil diubah."}`, dicatat
  `slog` (id & email saja — nilai sandi tidak pernah dicatat),
  dan **sesi pemanggil tetap hidup** (token lama tetap berlaku;
  `AuthChecked` memuat akun per request, bukan sandinya).
- **UI**: kartu "Keamanan — Ganti Kata Sandi" di
  `/platform/pengaturan` di bawah kartu pengaturan platform —
  tiga input kata sandi + validasi klien Bahasa Indonesia
  (wajib isi, ≥ 8, konfirmasi sama, tidak sama dengan lama);
  formulir dikosongkan sesudah sukses. Klien `apiMaster.gantiSandi`
  memakai **fetch khusus, bukan `request()`**: 401 di sini berarti
  sandi lama keliru, BUKAN sesi berakhir — memanggil penangan
  `sesiBerakhir` justru akan melempar Master ke `/login` saat ia
  salah mengetik sandi lamanya.
- **Verifikasi (S28, 15 pemeriksaan)**: token tenant **403**,
  tanpa token **401**; sandi saat ini salah **401** + pesannya;
  sandi baru < 8 **422**; sandi baru == lama **422**; alur sukses
  **200** → token lama tetap berlaku → login sandi lama **401**,
  login sandi baru **200** → sandi dikembalikan ke bawaan lewat
  endpoint yang sama agar keadaan akhir tak berubah. Regresi
  gabungan sesudah penambahan ini: **629/629 lulus** (614 warisan
  SaaS + S28). PANDUAN §12.1 diperbarui mengikuti (petunjuk kartu
  Keamanan menggantikan catatan celah).

## 23. Ronde Review SaaS — Screening Error, Handling Error & Perburuan Bug di Kode Baru (2026-10-30)

Ronde ini adalah pengulangan pola §19/§21 (uji API menyeluruh →
perbaiki bug terkonfirmasi → regresi akhir) khusus untuk kode yang
lahir sesudah ronde itu: transformasi SaaS Fase 1–5 (multi-tenant,
billing Midtrans + gerbang 402, panel Master, login Google, tiket)
dan halaman ganti sandi Master (§22.12, `cae7c26`).

### 23.1 Metode

- **Regresi warisan dulu**: `scripts/e2e.sh` dari bersih pada kode
  `cae7c26` → **629/629 lulus**, persis klaim pesan commit-nya.
- **Probe tambahan** (dua skrip lepas, ±65 pemeriksaan di luar e2e)
  untuk celah yang belum dicakup S23–S28: validasi register,
  register/buat-pengguna/webhook/perpanjangan PARALEL, gerbang 402
  di 15+ endpoint, cakupan kunci saat suspend, body 27MB, kasus
  tepi `PUT /master/sandi`, kebocoran kunci platform di respons &
  log, isolasi billing/tiket antar-tenant, konsistensi kapital
  email.
- **Screening statis** seluruh handler/service/repository/middleware
  SaaS + halaman web baru (pola 500 membocorkan SQL, catch senyap,
  kunci rahasia di respons/log, jalur lolos gerbang 402).
- **Uji browser** Chromium asli VM (puppeteer-core): 25 langkah
  lintas peran + 9 langkah ulang khusus kartu ganti sandi Master.

### 23.2 Temuan & perbaikan (semua direproduksi dulu, bukan tebakan)

1. **Balapan duplikat email → 500** (register & buat pengguna).
   Pra-cek `FindByEmail` dilewati dua permintaan bersamaan; yang
   kalah menabrak indeks unik `users.email` (MySQL 1062) dan error
   mentahnya menjadi 500. Reproduksi: 6 register paralel → lima
   500; 6 buat-pengguna paralel → lima 500. Perbaikan: penerjemah
   `duplikatEmail` di paket service — `SaasService.Register`
   membalas `ErrKonflik` 409 (sama seperti jalur sekuensial),
   `MasterService.BuatPengguna` membalas `ErrValidasi` 422, dan
   provisioning Google (`DaftarkanDariGoogle`) mengambil akun
   pemenang balapan alih-alih gagal.
2. **Webhook settlement paralel menerbitkan banyak langganan.**
   Transaksi settlement membaca ulang pembayaran TANPA kunci;
   di bawah REPEATABLE READ, 8 webhook paralel untuk SATU order
   semuanya membaca status "belum lunas" dari snapshot dan
   masing-masing menerbitkan baris langganan — 8 baris untuk 1
   pembayaran (komentar pengaman lama di kode terbukti keliru).
   Perbaikan: pembayaran dibaca dengan `FindPaymentByOrderIDTerkunci`
   (SELECT … FOR UPDATE — bacaan terkini + kunci baris), sehingga
   webhook berikutnya membaca status "lunas" yang sudah ter-commit
   dan berhenti sebagai idempoten.
3. **Penumpukan langganan hilang saat paralel.** Dua order berbeda
   yang settle bersamaan, dan perpanjangan manual Master yang
   paralel, sama-sama membaca titik tumpuk yang sama lalu saling
   menimpa: dua settlement → hanya +1 bulan (seharusnya +2);
   enam perpanjangan manual → hanya +1 bulan (seharusnya +6).
   Perbaikan: `SaasRepo.KunciPerusahaan` (FOR UPDATE atas baris
   perusahaan) diambil di awal kedua jalur penerbitan, dan
   `PerpanjangManual` kini membaca-tumpuk-menerbitkan dalam SATU
   transaksi berkunci (sebelumnya tanpa transaksi sama sekali).
4. **Kata sandi hanya spasi diterima.** Semua jalur hanya memeriksa
   panjang (≥ 8), jadi `"        "` (8 spasi) sah sebagai sandi
   Master/Owner/akun baru. Perbaikan: penolakan 422 untuk sandi
   yang kosong sesudah `TrimSpace` di empat titik — register,
   buat pengguna, ubah pengguna, ganti sandi Master. Sandi yang
   MENGANDUNG spasi di antara karakter lain tetap sah.
5. **Reset regresi rapuh terhadap skema "dirty"** (perkakas uji,
   bukan aplikasi): migrasi yang terputus menandai
   `schema_migrations` dirty dan alat migrate menolak semua
   perintah tanpa `force`; siklus down/up `e2e.sh` tidak pernah
   pulih sendiri (satu run ronde ini gagal total karenanya —
   migrasi 000007 memang berat: puluhan ALTER di VM ini).
   Perbaikan: `reset_db` di `scripts/e2e.sh` kini mendeteksi
   `dirty: true` sesudah siklus biasa dan memulihkan dengan
   mengosongkan database uji lalu migrasi naik dari nol
   (`pulihkan_skema_kotor`). Jalur pemulihan ini terpakai &
   terbukti dua kali pada run final ronde ini.

### 23.3 Diperiksa dan dinyatakan BUKAN bug

- **Formulir pengaturan platform tidak bisa merusak kunci**:
  halaman `/platform/pengaturan` hanya mengirim rahasia yang
  diisi, penghapusan lewat bendera `hapus_*` eksplisit, dan
  semantik parsial server (kosong = pertahankan) terdokumentasi
  di `PlatformSettingsService.Simpan`. `simpanPengaturan` memakai
  `request()` biasa seperti panggilan Master lain — 401 di sana
  memang berarti sesi berakhir; pengecualian fetch khusus hanya
  untuk `gantiSandi`, yang 401-nya berarti "sandi saat ini salah".
- **Fragment token Google** dibaca halaman
  `/auth/google/selesai` dan SEGERA dibersihkan dari riwayat
  (`history.replaceState`) sebelum ditukar menjadi sesi;
  `KlaimUntuk` menyertakan `IsMaster`, jadi token Google akun
  Master tetap lulus `RequireMaster` dan diarahkan ke `/platform`.
- **Gerbang 402 menyeluruh**: kedaluwarsa menutup seluruh modul
  (barang, penerimaan, peminjaman, mutasi, opname, laporan,
  pengguna, peran, pengaturan, data master, dokumen, notifikasi)
  dan hanya menyisakan allowlist (`/auth/me`, `/billing/*`,
  `/tiket`); suspend menyempit ke `/auth/me` + `/tiket` sesuai
  rancangan §22. Body 27MB → 413 di endpoint baru; kategori tiket
  peka kapital dengan pesan 422 yang menyebut pilihan sahnya;
  email peka-tidak terhadap kapital (duplikat beda kapital → 409);
  kunci platform tidak muncul di respons `/master/pengaturan`,
  `/master/pembayaran`, maupun log server.
- Konsistensi lama yang dipertahankan: field JSON asing & parameter
  query tak dikenal diabaikan di endpoint lama maupun baru (butir
  §18.3 yang memang belum diputuskan Zepi).

### 23.4 Verifikasi akhir

- **Probe pasca-perbaikan**: balapan register → 201×1 + 409×5,
  0× 500; buat pengguna → 201×1 + 422×5; webhook 8× paralel →
  tepat 1 baris langganan & +1 bulan; dua settle paralel → +62
  hari (2 bulan penuh); perpanjangan manual 6× paralel → +6
  bulan; sandi spasi → 422 di semua jalur.
- **Seksi regresi baru S29** (19 pemeriksaan di `scripts/e2e.sh`)
  mengunci kelima temuan di atas dengan asersi hasil akhir yang
  deterministik (tepat-satu & penumpukan penuh), bukan sekadar
  ketiadaan 500.
- **Regresi gabungan final dari bersih: 648/648 lulus, 0 gagal**
  (629 warisan + 19 S29). `go vet` & uji unit bersih.
- **Browser: 34 langkah lulus** (25 umum + 9 ulang presisi) —
  login 7 akun (Master, Owner, 5 peran), enam halaman platform,
  halaman langganan & tiket, pendaftaran perusahaan via UI,
  muat-ulang/deep-link tanpa membuang sesi, dan kartu ganti sandi
  Master end-to-end (salah → pesan di kartu & sesi hidup; spasi →
  tertolak; pendek → validasi; benar → login API sandi lama 401 /
  baru 200; dikembalikan ke bawaan lewat UI). **0 page error**;
  error konsol yang tercatat hanyalah penolakan HTTP yang memang
  disengaja oleh langkah uji (401 login salah, 401/422 kartu
  sandi, 403 token Master menyentuh endpoint tenant).
- Keadaan akhir: DB utama kembali ke seed SaaS bersih (1
  perusahaan, 7 pengguna, 16 barang, 3 paket, `platform_settings`
  kosong); tumpukan lokal berjalan (API :8080 biner hasil
  perbaikan, web :3000).

### 23.5 Batas jujur

- OAuth Google & Snap Midtrans ASLI tetap tidak diuji end-to-end
  (tidak ada kredensial asli Zepi): yang diuji adalah alur HTTP,
  keadaan belum-terkonfigurasi, signature salah/benar atas kunci
  dummy, dan perilaku terkendali saat Snap gagal (502 ramah).
- Balapan diuji pada MySQL lokal VM ini; asersi S29 bersifat
  hasil-akhir sehingga tetap sah di mesin lain, tetapi laju
  reproduksi pra-perbaikan bisa berbeda di perangkat keras lain.
- Satu catatan screening ("ValidasiPanjangAngka") tidak ditemukan
  padanannya di kode dan tidak terproduksi pada probe — tidak
  ditindaklanjuti tanpa bukti.

## 24. Tindak Lanjut Ronde Review — Temuan Screening Statis yang Terkonfirmasi & Terbantahkan (2026-10-30)

Sesudah §23 ter-commit dan ter-push (`1035ff7`), laporan screening statis
mendalam atas kode SaaS tiba dengan daftar temuan bernomor sendiri.
Sesuai kaidah ronde ini — *reproduksi dulu, jangan menebak* — setiap
temuan diuji terhadap server uji yang terisolasi. Hasilnya beragam:
sebagian terkonfirmasi dan diperbaiki di bab ini, sebagian
**terbantahkan oleh reproduksi**, dan dua di antaranya (A2/A4 versi
screening) ternyata adalah bug yang sama dengan §23 butir 3–4.
Satu pelajaran proses: port uji sempat dipakai bersama sesi lain
di mesin yang sama, sehingga sebagian hasil probe awal mengukur
server asing (format order_id berbeda menjadi petunjuknya) —
seluruh pengukuran diulang di port tersendiri sebelum disimpulkan.

### 24.1 Terkonfirmasi & diperbaiki (dikunci S30 + uji unit)

1. **State OAuth Google tidak terikat browser (login CSRF).**
   State hanya bertanda tangan HMAC; nonce di dalamnya tidak
   pernah disimpan/dibandingkan, sehingga state dari endpoint
   publik dapat dipakai menyelesaikan login di browser korban.
   Perbaikan: `BuatState` kini mengembalikan nonce mentah;
   `GoogleStart` menanamnya sebagai cookie HttpOnly `it_gstate`
   (Path `/api/v1/auth/google`, SameSite=Lax, 10 menit);
   `VerifikasiState(state, nonceCookie)` membandingkan nonce
   secara konstan-waktu dan callback menghapus cookie-nya.
   Callback ber-state sah TANPA cookie kini `google_state`.
2. **Transisi status webhook non-lunas tanpa penjaga.** Notifikasi
   `pending` yang tiba terlambat (pengiriman ulang Midtrans)
   menghidupkan lagi pembayaran `kedaluwarsa` → `menunggu`.
   Perbaikan: transisi non-lunas hanya sah dari status `menunggu`;
   `lunas` sesudahnya tetap menang (uang masuk selalu diproses).
3. **`gross_amount` non-numerik melewati pemeriksaan jumlah.**
   `"abc"`/kosong membuat ParseFloat gagal dan pemeriksaan
   dilewati — settlement bertanda tangan sah atas string itu
   melunasi pembayaran & menerbitkan langganan pada reproduksi.
   Perbaikan: gross_amount yang tidak ter-parse kini DITOLAK
   (`ErrTandaTangan` → 403); notifikasi Midtrans yang sah selalu
   membawa angka.
4. **SubscriptionGuard fail-open untuk perusahaan yang hilang.**
   Bila baris `companies` terhapus (skema memang tanpa FK ke
   companies), pemeriksaan langganan membalas status kosong dan
   guard meloloskan semua endpoint data (reproduksi: GET /items
   200). Perbaikan terarah: `cekLangganan` kini memetakan
   perusahaan-tak-ditemukan ke `kedaluwarsa` (terkunci 402).
   Fail-open untuk *galat DB sesaat* dipertahankan sebagai desain
   (mengunci semua tenant saat DB tersendat sesaat lebih buruk)
   dan dicatat sadar di §24.3.
5. **Validasi paket kurang.** Nama >128 karakter → 500 mentah
   "Data too long" (log server membuktikannya); durasi 12000
   bulan → 201. Perbaikan: nama ≤128 karakter dan durasi ≤120
   bulan (selaras batas perpanjangan manual) → 422, di BuatPaket
   maupun UbahPaket.
6. **Masking rahasia ≤4 karakter membocorkan nilai utuh.** Ekor
   pada GET /master/pengaturan menampilkan seluruh kunci pendek
   (reproduksi: kunci `ab12` tampil sebagai ekornya sendiri).
   Perbaikan: nilai ≤4 karakter tampil tersamar penuh (`…••••`).
7. **Wildcard LIKE di pencarian Master.** `ListAkunTenant` &
   `ListSemua` (tiket) menyusun pola tanpa pelolosan —
   reproduksi `q=%` memanen seluruh 18 akun. Perbaikan: pelolosan
   `\%`/`\_`/`\\` yang sama seperti pencarian barang.
8. **Identitas Google tertaut tidak diverifikasi.** Akun yang
   sudah tertaut `google_sub` A dapat masuk lewat akun Google B
   ber-email sama (sub diabaikan). Perbaikan: sub berbeda →
   `google_gagal`; dikunci uji unit `TestGoogleSubBerbedaDitolak`.
9. **Konsistensi kecil:** email pendaftaran kini dinormalisasi
   huruf kecil (selaras jalur Google; respons register
   membuktikannya) dan pesan 401 token menjadi generik
   ("token tidak valid atau sudah kedaluwarsa") tanpa rincian
   galat parse JWT.

Penguncian: seksi **S30** (22 pemeriksaan: paket 422, masking,
transisi expire→pending→settlement, gross `abc` 403, perusahaan
hilang 402, wildcard total 0, normalisasi email, 401 generik) +
2 pemeriksaan baru di **S26** (cookie ditanam; callback tanpa
cookie → google_state) + uji unit Google yang diperluas.

### 24.2 Terbantahkan oleh reproduksi (tidak diubah)

- **Isi tiket 100.000 karakter → diduga 500.** Reproduksi
  membalas **422** — validasi panjang tiket memang sudah ada;
  kecurigaan gugur.
- **Klaim bocor SQL/serialisasi rahasia di handler SaaS** —
  sejalan dengan §23: tidak ditemukan; `writeServiceError`
  generik dan field rahasia `json:"-"` bekerja sebagaimana
  dirancang.

### 24.3 Dicatat, tidak diubah (dengan alasan)

- **Filter status tak dikenal & paginasi tak sah di endpoint
  Master** menghasilkan daftar kosong/default — perilaku yang
  sama dengan banyak endpoint lama; bukan kebocoran/kerusakan.
- **Ganti sandi Master tidak mencabut sesi JWT lain** — desain
  terdokumentasi (§22.12); pencabutan sesi butuh versi token —
  keputusan fitur, bukan perbaikan diam-diam.
- **Checkout paralel membuat beberapa pembayaran `menunggu`** —
  perilaku standar gerbang pembayaran; yang dibayar yang
  berlaku, sisanya kedaluwarsa sendiri.
- **Master dapat masuk lewat Google** — tidak pernah ada
  kebijakan Master-khusus-sandi; Master adalah akun Zepi sendiri
  dan Fase 4 merancang klaim `IsMaster` memang lolos jalur ini.
- **Catch senyap kondisional di beberapa halaman baru**
  (langganan/akun/TombolGoogle) — degradasi tampilan saat API
  gagal, bukan kehilangan data; penanganannya menyentuh pola
  §18.3 yang masih menunggu keputusan Zepi.

### 24.4 Angka akhir tindak lanjut

Regresi gabungan dari bersih: **679/679** (naik dari 648:
+22 S30, +2 S26, sisanya penyesuaian S26), `go vet` bersih, uji
unit Go lulus termasuk dua tes Google baru/diperluas. Stack
utama dibangun ulang dari biner hasil perbaikan ini.

## 25. Permintaan Master — Saklar Google, Mode Midtrans & Atur Jangka Waktu Owner (2026-10-30)

Tiga permintaan Zepi di chat utama sore 30 Oktober: (1) di
pengaturan Master, kunci Google Auth bisa dimasukkan DAN bisa
diaktifkan/dinonaktifkan; (2) Midtrans bisa dimasukkan kuncinya
dan diganti mode dev/production; (3) Master bisa MENGATUR jangka
waktu akun Owner. Audit awal menemukan permintaan (2) dan
separuh (1) sebenarnya SUDAH ada sejak Fase 2 — yang dibangun
di bab ini adalah saklar Google yang independen dan kendali
jangka waktu penuh; sisanya diverifikasi ujung-ke-ujung.

### 25.1 Yang sudah ada (diverifikasi, tidak dibangun ulang)

- **Kunci Midtrans + mode**: `PlatformSettingsService`
  (Fase 2) sudah menyimpan `midtrans_server_key`,
  `midtrans_client_key`, `midtrans_mode` (sandbox|production,
  bawaan sandbox) terenkripsi AES-256-GCM dan ter-masking di
  semua respons. Mode benar-benar mengganti host: checkout
  memakai `snapBaseURL(mode)` (app.sandbox.midtrans.com ↔
  app.midtrans.com — kini dikunci uji unit
  `TestSnapBaseURLMenurutMode`, termasuk jatuh-ke-sandbox
  untuk nilai tak dikenal), halaman Langganan memilih host
  snap.js dari `midtrans_mode` di public-config, dan verifikasi
  webhook memakai server key aktif. Perapian bab ini hanya di
  label UI: kartu kini bernama **"Pembayaran — Midtrans"**
  dengan radio **"Sandbox (pengembangan)" / "Production
  (live)"**.
- **Kunci Google**: Client ID + Client Secret sudah dapat
  dimasukkan/diubah/dihapus dari kartu yang sama sejak Fase 2/4,
  lengkap dengan URL callback siap salin.

### 25.2 Saklar aktif/nonaktif Login Google (`google_aktif`)

- Kunci platform baru `google_aktif` — baris key-value di
  `platform_settings` yang sama (TANPA migrasi skema), disimpan
  terenkripsi seperti nilai lain, berisi "1"/"0".
  `NilaiPlatform.GoogleAktif` **bawaan TRUE**: baris yang belum
  ada (atau gagal dekripsi) berarti aktif, sehingga perilaku
  instalasi lama tidak berubah sedikit pun.
- Predikat baru `GoogleBolehDipakai()` = kredensial terpasang
  DAN saklar menyala. `GoogleService.Terkonfigurasi()` kini
  memakai predikat ini, jadi SATU titik menentukan seluruh
  alur: start, callback, dan `Selesaikan`.
- Bila NONAKTIF: (a) `GET /platform/public-config` melaporkan
  `google_terkonfigurasi: false` + memaparkan `google_aktif:
  false` (tombol Google di /login & /daftar nonaktif dengan
  keterangan, lewat komponen `TombolGoogle` yang sudah ada);
  (b) start & callback menolak RAPI — 302 ke
  `/login?error=google_nonaktif` (kode baru `GoogleErrDimatikan`,
  diterjemahkan halaman login sebagai dinonaktifkan pengelola),
  dibedakan dari `google_belum_diatur` lewat
  `GoogleService.Dinonaktifkan()` (kredensial ada, saklar mati);
  (c) kredensial TIDAK disentuh — `Simpan` menulis saklar di
  jalur terpisah dari pola hapus/ganti kredensial, jadi
  menyalakan lagi langsung memulihkan alur (terbukti di S31 &
  uji browser).
- UI: kartu **"Login Google"** di `/platform/pengaturan`
  memuat Client ID, Client Secret ter-masking, URL callback,
  dan checkbox saklar "Login Google aktif" yang selalu dikirim
  `simpan()` sebagai `google_aktif`.

### 25.3 Master mengatur jangka waktu Owner

Endpoint baru `POST /master/perusahaan/:id/langganan/atur`
(`PlatformAdminService.AturJangkaWaktu`, handler
`MasterAturLanggananPerusahaan`, RequireMaster) — perluasan
kendali di samping `PerpanjangManual` yang SENGAJA tetap
hanya-menambah. Body: `{mode, hari?, bulan?, tanggal?,
konfirmasi?, catatan?}` dengan mode `tambah_hari` |
`tambah_bulan` | `kurangi_hari` | `kurangi_bulan` |
`tetapkan_tanggal` (tepat satu isian sesuai mode; hari ≤ 3650,
bulan ≤ 120).

- Hasilnya diterbitkan sebagai baris langganan jenis baru
  **`penyesuaian`** (label UI "Penyesuaian Master") dalam SATU
  transaksi dengan baris perusahaan terkunci (`KunciPerusahaan`)
  — pola anti-balapan yang sama dengan penerbitan lain; baris
  lama ditandai selesai. Berlaku SEKETIKA ke gerbang 402 karena
  `StatusLangganan` selalu membaca baris acuan terbaru.
- **Tambah** menumpuk dari berakhir berjalan bila masih berlaku
  (mulai tetap awal periode berjalan), selain itu periode baru
  mulai sekarang — semantik yang sama dengan perpanjangan.
- **Kurangi** berpenjaga dua lapis: (i) hasil TIDAK boleh
  mendahului awal periode berjalan (`mulai` baris acuan) → 422,
  dengan arahan memakai `tetapkan_tanggal` bila disengaja;
  (ii) hasil di masa lalu mewajibkan `konfirmasi: true` → 422
  tanpanya (dialog konfirmasi UI adalah pemicunya, server
  menegakkan sisanya). Dengan konfirmasi, perusahaan terkunci
  seketika (jalur langganan/tiket tetap terbuka).
- **Tetapkan tanggal**: berakhir menjadi akhir hari tanggal
  itu, termasuk tanggal lampau (kunci seketika) — satu-satunya
  mode yang boleh melangkahi awal periode berjalan.
- Status perusahaan TIDAK disentuh: menambah masa perusahaan
  suspend TIDAK mencabut suspend-nya (aturan Fase 3 menang) —
  dikunci di S31.
- Setiap penyesuaian tercatat `SUBSCRIPTION_ADJUST` di log
  aktivitas perusahaan sasaran (terlihat oleh Owner-nya)
  lengkap dengan mode, berakhir lama → baru, dan catatan
  Master; tindakan yang sama masuk log server.
- UI: tombol **"Atur Jangka Waktu"** di detail perusahaan
  /platform membuka modal dengan masa berakhir saat ini, lima
  mode, pratinjau masa berakhir baru yang dihitung di klien
  (basis tambah = berakhir berjalan bila masih di masa depan,
  selain itu hari ini), dialog `window.confirm` berpenjelasan
  untuk pengurangan & penetapan tanggal lampau, dan kolom
  catatan.

### 25.4 Verifikasi

- **Seksi e2e baru S31 (68 pemeriksaan)**: saklar Google
  (bawaan aktif tanpa baris → nonaktif: public-config mati,
  start & callback 302 `google_nonaktif`, kredensial tetap
  ada → aktif lagi: redirect Google terbentuk memuat
  client_id), mode Midtrans (production tersimpan & terbaca
  konsisten di pengaturan ter-masking + public-config, ganti
  sandbox, mode "dev" → 422), dan atur jangka waktu (otorisasi
  403/401, validasi 422, tambah hari/bulan menumpuk persis,
  kurangi 5 hari, penjaga awal periode, konfirmasi lampau
  422→200 + gerbang 402 seketika + jalur langganan tetap 200,
  tetapkan lampau/depan, suspend tak tercabut, tepat 7 log
  `SUBSCRIPTION_ADJUST` + catatan terbaca, pembersihan
  mengembalikan pengaturan kosong & saklar bawaan).
- **Regresi gabungan dari bersih: 747/747** (679 basis +
  68 S31), `go vet` bersih, uji unit Go lulus termasuk
  `TestSnapBaseURLMenurutMode` baru.
- **Uji browser Chromium VM: 28/28 langkah, 0 page error,
  0 console error** — tombol Google nonaktif→aktif→nonaktif→
  aktif mengikuti kredensial & saklar (termasuk menyalakan
  LEWAT UI pengaturan dan membuktikan public-config berubah),
  label kartu Midtrans baru, modal Atur Jangka Waktu
  (pratinjau +3 hari persis, tambah 3 hari & kurangi 1 hari
  terverifikasi silang lewat API, label "Penyesuaian Master"
  tampil di riwayat).
- Stack utama dibangun ulang dari biner & build web hasil bab
  ini; DB utama kembali ke seed SaaS bersih (`platform_settings`
  kosong, saklar pada keadaan bawaan).

### 25.5 Batas jujur

- Alur OAuth Google ASLI dan Snap Midtrans ASLI tetap belum
  teruji (butuh Client Google & kunci Midtrans asli Zepi +
  pendaftaran callback/webhook) — yang terkunci di sini adalah
  perilaku saklar/mode di kedua ujungnya: penolakan rapi,
  redirect terbentuk, host terpilih, dan konsistensi
  konfigurasi publik.
- Mengurangi masa perusahaan yang periodenya SUDAH lampau
  diperlakukan sama (hasil lampau → wajib konfirmasi);
  menetapkan tanggal untuk perusahaan tanpa baris langganan
  sama sekali memulai periode dari sekarang (jalur tepi —
  semua perusahaan terdaftar selalu punya baris trial).

## 26. Perbaikan Dua Bug Setup Perusahaan Baru (2026-10-30)

Simulasi siklus hidup ujung-ke-ujung (run utuh pertama: daftar →
trial → pantau Master → akun turunan → barang → persetujuan →
kunci 402 → tiket → perpanjang → suspend) menemukan dua bug
TINGGI yang hanya muncul pada perusahaan yang BARU mendaftar —
keduanya memblokir setup awal murni lewat UI, sehingga simulasi
terpaksa menembus dua langkah lewat API. Bab ini memperbaikinya
di akar dan menguncinya di regresi S32.

### 26.1 Bug 1 — buat pengguna tanpa unit selalu 422

- **Gejala:** formulir Tambah Pengguna (halaman Organisasi)
  menawarkan pilihan bawaan "— semua unit / tanpa unit —"
  (value 0) dan mengirim `unit_id: 0`, tetapi
  `MasterService.unitSah` mencari 0 sebagai unit sungguhan →
  422 "unit kerja tidak ditemukan: 0". Perusahaan baru belum
  memiliki unit apa pun (`SeedTenantDefaults` memang tidak
  membuat unit), jadi Owner baru tidak dapat membuat akun
  turunan SATU pun lewat jalur bawaan.
- **Perbaikan (backend, `master_service.go`):** helper baru
  `normalisasiUnit` — nilai 0/kosong dinormalisasi menjadi nil
  (tanpa unit khusus) SEBELUM validasi & penyimpanan, di kedua
  jalur yang memakai `unitSah`: `BuatPengguna` dan
  `UbahPengguna`. `unitSah` sendiri kini juga memperlakukan 0
  sama dengan nil sebagai pertahanan berlapis. Semantiknya
  memang rancangan lama: pengguna tanpa unit tidak terikat
  cakupan unit (`scopedUnit` mengembalikan nil = wilayah
  mengikuti peran), sama seperti akun Owner hasil seed.
  Invarian "cakupan unit tidak bisa dilampaui izin" tidak
  berubah — normalisasi ini tidak memberi wilayah baru kepada
  siapa pun; unit non-nol yang tidak ada tetap ditolak 422
  dengan pesan yang sama.
- **Yang dikunci S32:** perusahaan baru benar-benar tanpa unit;
  buat pengguna `unit_id: 0` → 201 dan tersimpan `unit_id`
  NULL; akun itu bisa login; tanpa kolom `unit_id` → 201;
  `unit_id: 999999` → tetap 422 (buat maupun ubah); pengguna
  dengan unit valid → 201.

### 26.2 Bug 2 — MasterSection mengirim select numerik sebagai string

- **Gejala:** komponen `MasterSection` (halaman Data Master)
  membangun payload dengan menyalin nilai formulir apa adanya;
  nilai `<select>` di DOM selalu string, sehingga field numerik
  backend menerima `"8"` atau `""` (saat tidak memilih) →
  binding JSON menolak 400 "body JSON tidak valid". Terbukti
  pada Unit Kerja pertama (`parent_id: ""` — jalan buntu karena
  belum ada induk yang bisa dipilih), Gudang (`unit_id`), dan
  berpola sama untuk Lantai & Ruangan & Zona. Seksi tanpa select
  (Kategori, Vendor, Gedung) tidak terkena.
- **Perbaikan (frontend, `web/app/master/page.tsx`):** konversi
  tipe di akar komponen menurut deklarasi field — `FieldDef`
  kini mengenal penanda `numeric`; saat menyimpan, select
  numerik dikirim sebagai `number` dan pilihan kosong sebagai
  `null`. Enam field ditandai: `parent_id` (Unit Kerja),
  `gedung_id` (Lantai), `lantai_id` + `unit_id` (Ruangan),
  `unit_id` (Gudang), `gudang_id` (Zona). Select berbasis kode
  (`gudang_kode` pada Jenis Stok) tetap string sebagaimana
  mestinya. Audit pola yang sama di formulir lain: formulir
  pengguna, barang, penerimaan, opname, dan paket Master sudah
  mengonversi dengan `Number()` — MasterSection adalah
  satu-satunya pembangun payload generik yang tersisa.
  Ketegasan binding JSON backend TIDAK dilonggarkan sama
  sekali; yang berubah hanya tipe yang dikirim frontend.
- **Yang dikunci S32:** payload PERSIS seperti frontend sesudah
  perbaikan — Unit Kerja pertama (`parent_id: null`) → 201,
  unit anak (number) → 201, Gedung → 201, Lantai → 201,
  Ruangan → 201, Gudang → 201, Zona → 201; dan muatan string
  yang salah tetap ditolak 400 (`gedung_id: "3"`,
  `parent_id: ""`, `unit_id: "0"` pada pengguna).

### 26.3 Angka & keadaan

- Regresi penuh dari bersih: **770/770 lulus, 0 gagal**
  (747 basis + 23 pemeriksaan baru S32); `go vet` bersih,
  `tsc --noEmit` bersih.
- Sesudah bab ini, simulasi browser dua Owner dijalankan ulang
  memakai build hasil perbaikan: langkah-langkah yang kemarin
  tertembus API (Unit Kerja pertama, Gudang, akun turunan tanpa
  unit) wajib murni UI sebagai bukti perbaikan (hasilnya
  dilaporkan terpisah di laporan ronde).
- Temuan kosmetik subjudul "PT Nusantara Karya" di halaman
  Organisasi TIDAK diubah di bab ini (di luar ruang lingkup
  perintah).

## 27. Nomor Dokumen Unik per Perusahaan — Migrasi 000011 (2026-10-31)

Simulasi browser 2 Owner (lanjutan §26) membuktikan satu bug
TINGGI tersisa dari migrasi multi-tenant: perusahaan KEDUA gagal
500 saat membuat dokumen transaksi pertamanya —

```
POST /loans     → Duplicate entry 'PJ-2026-001'  for key 'loans.loan_no'
POST /mutations → Duplicate entry 'MIG-2026-001' for key 'mutations.mutation_no'
POST /opname    → Duplicate entry 'OPN-2026-001' for key 'opname_sessions.opname_no'
```

### 27.1 Akar masalah

Generator nomor dokumen (`nextNo` di `internal/repository`)
menghitung urutan **ter-scope `company_id`** — setiap perusahaan
memulai dari 001, dan itu perilaku yang benar untuk nomor yang
terlihat tenant. Tetapi indeks unik pada kolom nomornya masih
**global** dari migrasi 000002–000004 (UNIQUE satu kolom).
Migrasi 000007 (SaaS Fase 1) sudah mengubah indeks kode data
master menjadi komposit `(company_id, kode)` untuk
items/categories/stocks/roles/rooms/warehouses/settings, namun
delapan indeks nomor dokumen transaksi tertinggal:

| Tabel | Kolom | Indeks sebelum | Indeks sesudah (000011) |
|---|---|---|---|
| goods_receipts | gr_no | `gr_no` (global) | `uq_goods_receipts_company_gr_no` (company_id, gr_no) |
| basts | bast_no | `bast_no` (global) | `uq_basts_company_bast_no` (company_id, bast_no) |
| loans | loan_no | `loan_no` (global) | `uq_loans_company_loan_no` (company_id, loan_no) |
| approvals | approval_no | `approval_no` (global) | `uq_approvals_company_approval_no` (company_id, approval_no) |
| mutations | mutation_no | `mutation_no` (global) | `uq_mutations_company_mutation_no` (company_id, mutation_no) |
| disposals | disposal_no | `disposal_no` (global) | `uq_disposals_company_disposal_no` (company_id, disposal_no) |
| maintenance_tickets | ticket_no | `ticket_no` (global) | `uq_mtickets_company_ticket_no` (company_id, ticket_no) |
| opname_sessions | opname_no | `opname_no` (global) | `uq_opname_company_opname_no` (company_id, opname_no) |

Catatan audit:

- **goods_receipts ikut diubah.** Pada simulasi, penerimaan
  perusahaan B tidak bertabrakan — tetapi audit generator
  membuktikan itu hanya soal urutan pembuatan: `NextGRNo`
  memakai `nextNo` yang sama dan ter-scope perusahaan, jadi
  semantik gr_no memang per perusahaan (bukan global-by-design)
  dan indeksnya disamakan.
- **Balapan nomor tidak mundur.** Mekanisme `buatBernomor`
  (coba ulang maks 5× saat insert menabrak 1062, temuan ronde
  2026-10-27) tetap utuh — kini tabrakan hanya mungkin di dalam
  perusahaan yang sama, dan di situlah coba-ulang bekerja.
- **Tidak ada pencarian dokumen berdasarkan nomor tanpa scope
  perusahaan.** Seluruh query repo memakai `company_id` (detail
  per id, daftar per tenant, scan QR per kode aset + company),
  jadi nomor yang sama lintas perusahaan tidak menimbulkan
  ambiguitas.
- **Model GORM tidak disentuh.** Skema InvenTrack murni migrasi
  SQL (AutoMigrate tidak dipakai, tidak ada tag `uniqueIndex`
  pada field nomor), jadi tidak ada tag yang perlu diselaraskan.
- Kolom nomor pendamping yang memang tidak unik sejak awal
  (loans.bast_no, mutations.bast_no/BAM, disposals.ba_no/BAH,
  opname_sessions.ba_no/BAO) tidak berubah.

### 27.2 Migrasi & kunci regresi

- `000011_nomor_dokumen_komposit.up.sql` melepas kedelapan
  indeks global dan membuat indeks komposit dengan pola nama
  yang sama seperti 000007 (`uq_<tabel>_company_<kolom>`);
  `.down.sql` mengembalikan indeks global dengan catatan yang
  sama seperti turun 000007 (akan gagal bila data multi-tenant
  bernomor sama sudah ada — ditujukan untuk DB uji/segar).
  Naik/turun terverifikasi bersih di DB uji, dan data lama
  tidak berubah (DDL indeks saja).
- **Seksi e2e baru S33 (47 pemeriksaan):** keadaan indeks
  menurut information_schema (8 komposit hadir, 0 global
  tersisa); perusahaan baru B membuat GR, pinjaman (+pengajuan
  APR dan BAST dari checkout), mutasi, opname, tiket perawatan,
  dan usulan penghapusan — nomor B **sama persis** dengan nomor
  pertama perusahaan A di run yang sama (GR/PJ/APR/MIG/OPN/SRV/
  DSP …-001 dan BAST …-0001 koeksisten); akses silang dokumen
  tetap 404; sisipan SQL duplikat `(company_id, opname_no)`
  di dalam perusahaan yang sama tetap ditolak indeks
  (Duplicate entry).
- **Regresi penuh dari bersih: 817/817** (770 basis + 47 S33);
  `go vet` & build bersih. Pemeriksaan skrip "versi skema
  terakhir" diperbarui 10 → 11.

### 27.3 Bukti browser (stack terisolasi, harness simulasi 2 Owner)

Harness simulasi §26 dijalankan ulang di atas build hasil
perbaikan: perusahaan A 23/23 + 12 pemeriksaan transaksi,
perusahaan B 23/23 + 12 pemeriksaan transaksi — langkah B yang
kemarin 500 kini tuntas lewat UI: pinjaman diajukan → disetujui
→ checkout dengan **BAST-2026-0001** (nomor yang sama dengan
BAST perusahaan A) → pengembalian; mutasi dieksekusi; opname
difinalisasi. Silang-cek API sesudahnya: A dan B sama-sama
memegang PJ-2026-001, MIG-2026-001, OPN-2026-001 secara
bersamaan; log API uji mencatat **0 respons 500**; page error
nihil (satu-satunya catatan konsol adalah 404 yang memang
disengaja pada uji scan lintas perusahaan). Fase silang isolasi
lulus pada seluruh pemeriksaan substantif (akses paksa API 404
dua arah, sapuan UI bersih, tiket terisolasi, Master melihat
kedua perusahaan). Tiga catatan harness yang bukan bug
aplikasi: token API Master pada skrip silang memakai sandi
simulasi (bukan sandi seed Master) sehingga pemeriksaannya
gagal otentikasi, dan regex pesan scan skrip tidak cocok dengan
redaksi aplikasi "kode aset tidak dikenal" — perilaku UI-nya
dibuktikan langsung: kode lawan memang ditolak dengan pesan
itu dan barang lawan tidak tampil. Tab pratinjau cetak headless
masih membuat harness CDP timeout sesudah pemeriksaan dokumen
(bukan error aplikasi; langkah scan & langganan dibuktikan
dengan skrip fokus terpisah: kode sendiri ditemukan, halaman
langganan memuat status trial & paket).

### 27.4 Keadaan rilis

Migrasi diterapkan ke database utama lewat boot API normal:
skema naik ke versi 11, kedelapan indeks terverifikasi komposit
di `inventrack_db`, data seed utuh. Tidak ada perubahan perilaku
yang terlihat pengguna selain bug yang hilang — nomor dokumen
setiap perusahaan tetap mulai dari 001 seperti sebelumnya.
Temuan kosmetik subjudul "PT Nusantara Karya" (§26) tetap
tidak diubah (di luar ruang lingkup perintah).

## 28. Branding per Perusahaan & Branding Global Master (2026-10-31)

Permintaan Zepi: setiap perusahaan dapat mengubah warna primer &
sekunder UI, favicon, logo, dan judul/title websitenya — tampil
untuk siapa pun yang masuk memakai akun perusahaan itu (bukan
hanya Owner). Master dapat mengatur branding GLOBAL platform yang
berlaku sebagai fallback: perusahaan yang sudah punya nilai sendiri
TIDAK tertimpa.

### 28.1 Model resolusi tiga lapis

Satu sumber resolusi di backend: `BrandingService.Efektif`
(`internal/service/branding_service.go`). Per elemen (judul, warna
primer, warna sekunder, logo, favicon), nilai efektif dipilih dari
lapis tertinggi yang mengaturnya:

1. **Perusahaan** — tabel `settings` milik tenant (kunci
   `branding.judul`, `branding.warna_primer`,
   `branding.warna_sekunder`, `branding.logo_path`,
   `branding.favicon_path`), pola penyimpanan yang sama dengan
   Pengaturan Dinamis (bab 16) sehingga tidak ada tabel baru.
2. **Global Master** — `platform_settings` (kunci `branding_judul`,
   `branding_warna_primer`, `branding_warna_sekunder`,
   `branding_logo_path`, `branding_favicon_path`), mengikuti pola
   Fase 2: disimpan terenkripsi di DB seperti nilai platform lain,
   walau isinya sendiri bukan rahasia (ditampilkan utuh di panel
   Master, `/auth/me`, dan public-config).
3. **Bawaan kode** — judul "InvenTrack", primer `#ea580c` (oranye
   --primary yang memang sudah menjadi identitas aplikasi),
   sekunder `#7c3aed`, tanpa logo/favicon khusus.

Mengosongkan nilai perusahaan (atau global) berarti membuang
barisnya — resolusi otomatis turun ke lapis berikutnya. Itulah
mekanisme tombol "Kembalikan ke Bawaan Platform" di formulir Owner
dan pengosongan kolom di panel Master.

### 28.2 Endpoint & berkas

- Tenant: `GET /pengaturan/branding` (izin `settings.view`) membalas
  `{efektif, perusahaan, global}` agar formulir tahu elemen mana
  yang sedang diwarisi; `PUT /pengaturan/branding` (izin
  `settings.update`) dengan semantik per field: tidak dikirim =
  tidak diubah, `""` = buang nilai perusahaan, nilai = validasi
  (judul 1–60 karakter; warna wajib hex `#RRGGBB`, dinormalkan
  huruf kecil) lalu simpan. Perubahan tercatat di log aktivitas
  (`BRANDING_UPDATE` / `BRANDING_UPLOAD`).
- Berkas mengikuti pola EvidenceService: disimpan di
  `uploads/branding/` di luar database (nama tetap per pemilik:
  `company-<id>-logo.<ext>`, `global-logo.<ext>`, dst.), database
  hanya menyimpan path relatif. Logo: PNG/JPG/WebP/SVG maks 1 MB;
  favicon: PNG/ICO maks 256 KB. Isi berkas diperiksa dari *magic
  bytes*-nya terhadap format yang diklaim ekstensi (teks berganti
  nama ditolak 422). Unggah/hapus perusahaan:
  `POST|DELETE /pengaturan/branding/logo|favicon` (`settings.update`);
  global: `POST|DELETE /master/pengaturan/branding/logo|favicon`
  (RequireMaster); nilai teks global lewat `PUT /master/pengaturan`
  yang diperluas (semantik branding sengaja berbeda dari kredensial:
  `""` = buang, karena panel perlu cara mengosongkan global).
- Penyajian: `GET /branding/logo|favicon` (ber-token, tenant dari
  konteks — berkas efektif perusahaan → global, 404 anggun bila
  tidak ada) dan `GET /platform/branding/logo|favicon` (publik,
  global saja). Semua berkas branding disajikan dengan
  `Content-Security-Policy: script-src 'none'; sandbox` agar logo
  SVG unggahan tidak menjadi vektor skrip di origin API.
- Middleware `WajibJSON` diperhalus: pengecualian 415 tidak lagi
  menunjuk path `/evidence` secara khusus, melainkan membebaskan
  `multipart/form-data` secara umum — unggahan branding adalah
  jalur multipart kedua, dan maksud middleware ini menangkap JSON
  salah label, bukan multipart.

### 28.3 Paparan ke frontend

- `/auth/me` & login kini memuat `branding` efektif (ditempel
  `SaasService.PerkayaUser` lewat `SaasService.Branding`): tenant
  menerima branding perusahaannya, Master menerima branding global.
- `GET /platform/public-config` memuat `branding` lapisan global
  saja (lihat keputusan di 28.4).
- `lib/branding.ts` menerapkan: variabel CSS `--primary` &
  `--secondary` di akar dokumen, `document.title`, dan favicon
  (diambil sebagai blob ber-token → object URL). AppShell &
  MasterShell menampilkan logo efektif di sidebar (diambil sebagai
  blob) atau lencana inisial judul; judul efektif menjadi nama
  merek sidebar, nama perusahaan tetap tampil sebagai konteks.
- Formulir: kartu **Branding Aplikasi** di Pengaturan tenant
  (`components/BrandingCard.tsx`) — pratinjau langsung dari draf
  (logo, judul, contoh tombol primer & aksen sekunder), pemilih
  warna + teks hex, unggah/hapus logo & favicon, keterangan
  warisan per elemen; kartu **Branding Global** di Pengaturan
  Platform Master dengan catatan tegas bahwa global tidak menimpa
  perusahaan.

### 28.4 Keputusan: halaman pra-login memakai branding global

Halaman masuk & daftar menerapkan branding dari public-config —
hanya lapisan global. Perusahaan pengguna belum diketahui sebelum
ia masuk, jadi tidak ada cara sah menampilkan branding perusahaan
di sana; sesudah login, `/auth/me` mengambil alih dengan branding
perusahaannya. Keputusan ini juga berarti halaman login adalah
wajah platform (Master), bukan wajah tenant.

### 28.5 Verifikasi

- Seksi e2e **S34 (53 pemeriksaan)**: bawaan kode; Owner A mengatur
  judul+warna → `/auth/me` A berubah, B tidak; **akun turunan A
  melihat branding yang sama** (bukan hanya Owner); validasi hex &
  judul → 422; Pegawai tanpa `settings.update`/`settings.view` →
  403; Master mengatur global → B mewarisi, **A tidak tertimpa**
  (judul & warna dibuktikan terpisah); A mengosongkan nilainya →
  A ikut global; unggah logo & favicon PNG → tersaji `image/png`
  dari jalur tenant, warisan global tersaji di jalur tenant B dan
  jalur publik, hapus → 404; berkas bukan gambar → 422; token
  tenant ke endpoint branding Master → 403. Regresi gabungan
  **870/870** (817 warisan + 53 baru).
- Uji browser Chromium lokal (16/16 langkah, 0 error konsol):
  Owner mengatur judul "UjiBrowser Co" + primer `#db2777` lewat UI
  dan mengunggah logo → sesudah muat ulang, `--primary` terhitung
  `#db2777`, gaya tombol primer `rgb(219, 39, 119)`, judul tab &
  merek sidebar "UjiBrowser Co", logo tampil di sidebar; Master
  mengatur global "Global Berbeda" + `#dc2626` → perusahaan uji
  tetap pada nilainya sendiri, perusahaan polos berubah mengikuti
  global. Data & berkas uji dibersihkan; database utama kembali
  ke seed bersih.

## 29. Restyle "Playful Bubble Flow" (2026-10-31)

Permintaan Zepi: rasa visual KESELURUHAN aplikasi (tenant, panel
Master, halaman auth) diubah menjadi *playful bubble flow* — tetap
profesional & terbaca. Restyle ini dikerjakan TERPUSAT di
`web/app/globals.css` dan variabel branding; tidak ada halaman yang
dirombak satu-satu, dan tidak ada teks/label/struktur yang berubah
(uji browser yang mengandalkan teks tombol & label tetap berlaku).

### 29.1 Bahasa bentuk

- **Sudut sangat membulat**: kartu memakai `--radius: 24px`, modal
  28px, tombol & item navigasi berbentuk *pill* (999px), input 14px.
- **Bayangan lembut berwarna**: `--shadow-card` & `--shadow-pop`
  dihitung dari warna primer/sekunder branding pada alpha rendah
  (`color-mix`), jadi bayangan ikut berubah mengikuti branding
  perusahaan yang sedang masuk.
- **Gelembung/flow organik**: dua gradasi radial berwarna branding
  di sudut latar body (menempel/fixed), dan gelembung besar khusus
  di halaman masuk/daftar (`.login-wrap::before/::after`).
  Lencana merek menjadi gradasi primer → sekunder.
- **Interaksi mengambang**: tombol naik 1px saat hover dengan
  bayangan yang membesar, transisi warna pada item navigasi &
  baris tabel, dan *focus ring* tebal lembut berwarna primer pada
  semua input.
- **Turunan warna otomatis**: `--primary-soft` & `--secondary-soft`
  kini `color-mix` dari variabel branding — aksen lembut selalu
  selaras dengan warna yang diatur perusahaan/Master, tanpa
  konstanta oranye yang menempel seperti sebelumnya.

### 29.2 Yang sengaja TIDAK diubah

- **Dokumen resmi tetap formal.** BAST, berita acara, dan laporan
  dirender server sebagai HTML mandiri (kop dari pengaturan org) —
  stylesheet ini tidak menyentuhnya. Untuk cetakan dari halaman web
  sendiri (label), blok `@media print` mematikan bayangan,
  gelembung, dan gradasi latar.
- **Kepadatan tabel data** dipertahankan: ukuran huruf, padding
  sel, dan indikator geser tabel tidak berubah; satu-satunya
  tambahan adalah latar hover tipis pada baris.
- **Kontras teks** dijaga: teks tetap gelap (`--ink`) di atas
  permukaan putih; warna branding hanya menjadi latar tombol/teks
  aksen seperti sebelumnya.
- Struktur, teks tombol, label formulir, dan aria tidak berubah —
  perubahan murni presentasi di lapisan CSS bersama.

## 30. Audit Penutup Branding & Restyle (2026-10-31)

Pemeriksaan menyeluruh sesudah bab 28–29 masuk, atas perintah
Zepi ("pastikan setelah perubahan gak ada bug atau error"):

- **Regresi** `scripts/e2e.sh` dari bersih: **870/870 lulus,
  0 gagal** (exit 0), dijalankan dua kali — sebelum & sesudah
  perbaikan kecil di bawah — dengan hasil sama.
- **Statis**: `go build`, `go vet`, `go test ./...`,
  `tsc --noEmit`, `next build` semua bersih. Satu temuan:
  `gofmt -l` menandai `internal/service/saas_service.go` —
  perataan kolom struct `AuthService` bergeser satu spasi sejak
  field `Branding` ditambahkan di bab 28. Diperbaiki dengan
  `gofmt -w` (murni spasi, tanpa perubahan perilaku) dan
  dikunci oleh lari regresi ulang di atas.
- **Log runtime** stack utama sejak start: 0 respons 5xx,
  0 panic/fatal. Dua catatan bukan-error: peringatan `SLOW SQL`
  GORM (≥200 ms) pada `UPDATE platform_settings` saat uji
  branding (ambang catat GORM, bukan kegagalan), dan `web.log`
  hanya berisi satu percobaan start ganda yang gagal
  (`EADDRINUSE` port 3000) — artefak operasional saat menyalakan
  ulang stack, proses web yang hidup melayani normal.
- **Sapuan endpoint** di stack utama (token Owner & Master):
  seluruh endpoint baca utama kedua sisi membalas 200. Yang
  membalas 404 hanya yang memang dirancang begitu:
  `/branding/logo` & `/branding/favicon` (belum ada berkas —
  bawaan kode tanpa logo/favicon) dan `/scan` untuk kode yang
  tidak ada (kode contoh yang benar membalas 200).
- **Konsol browser** (Chromium lokal + puppeteer-core, hanya
  baca): /dashboard, /inventaris, /pengaturan (kartu Branding
  termuat), /langganan, /tiket sebagai Owner; /platform &
  /platform/pengaturan (kartu Branding Global termuat) sebagai
  Master — **0 error konsol & 0 respons ≥400 di semua halaman**.
  Catatan kejujuran proses: lari pertama audit ini memakai
  jalur `/barang` yang tidak ada (menu Data Inventaris berada
  di `/inventaris`) sehingga memanen satu "error" 404 dari
  halaman not-found — bukan temuan aplikasi; jalur yang benar
  bersih 0 error.
- **README_DEV.md diperbarui**: paragraf fitur branding +
  Playful Bubble Flow & endpoint-nya, angka regresi 343/629 →
  870, versi skema 10 → 11, dan catatan pembuktian Compose
  diluruskan sebagai pembuktian pada skema v6 (skema kini v11,
  migrasi otomatis saat API start).
- Keadaan akhir: DB utama seed bersih (branding perusahaan &
  global kosong/bawaan), stack production berjalan build final.

## 31. Audit Akun & Sapuan Statis (2026-11-02)

Perintah Zepi: "Apakah fitur kelola user, ubah password dan
semisalnya sudah tersedia? Pastikan tidak ada fitur yang statis."
Inventarisasi dibuktikan dengan pengujian, bukan ingatan:

### 31.1 Fitur akun — status per item

- **Kelola pengguna perusahaan (SUDAH ADA, kini terkunci tuntas).**
  API `GET|POST /users`, `PUT /users/:id` (izin `users.manage`,
  tersaring per perusahaan) sejak M4: buat (dengan/tanpa unit —
  perbaikan S32), peran + peran tambahan, nonaktifkan/aktifkan,
  anti-terkunci Owner terakhir. E2E lama (S7) baru mengunci buat +
  nonaktifkan → login tertolak. Ronde ini menambah di S35: ubah
  profil/peran/peran tambahan/unit, **token yang sudah terbit
  langsung mati saat akun dinonaktifkan** (AuthChecked memuat akun
  per request) dan pulih saat diaktifkan, serta isolasi ubah lintas
  perusahaan → 404. **Hapus pengguna memang TIDAK ada — keputusan
  desain, bukan kekurangan**: riwayat (log aktivitas, pengajuan,
  BAST) menunjuk ke akun; penonaktifan adalah jalur pensiunnya.
- **Reset sandi akun turunan oleh Owner (API sudah ada, UI DIBANGUN
  ronde ini).** `UbahPengguna` sudah lama menerima `kata_sandi`
  opsional (kosong = tidak diganti, ≥8, tercatat USER_UPDATE),
  tetapi halaman Organisasi & Unit hanya punya formulir BUAT —
  komentar berkasnya bahkan mengklaim "dan ganti kata sandi" yang
  tidak ada wujudnya. Kini ada tombol **Ubah** per baris →
  formulir ubah (nama, peran, peran tambahan, unit, kata sandi
  baru opsional berlabel reset). Semantik PUT yang perlu dicatat:
  ia adalah **formulir lengkap** — field yang tidak dikirim
  diperlakukan sebagai nilai kosong (peran tambahan/unit ikut
  ditulis ulang), jadi pemanggil API mentah wajib mengirim profil
  lengkap; formulir UI selalu mengirim lengkap. S35 mengunci:
  reset → sandi lama 401, sandi baru 200, reset <8 karakter 422.
- **Ganti sandi MANDIRI pengguna tenant (DIBANGUN ronde ini).**
  Sebelumnya hanya Master yang bisa (`PUT /master/sandi`, S28).
  Kini `PUT /auth/sandi` (`AuthService.GantiSandiSendiri`) meniru
  kontrak yang sama persis: verifikasi bcrypt sandi saat ini →
  `ErrSandiSalah` 401 "Kata sandi saat ini salah."; sandi baru
  ≥8, bukan hanya spasi, ≠ lama → 422; sukses 200 {pesan}, sesi
  tetap hidup, tercatat `PASSWORD_CHANGE` di log aktivitas (tanpa
  nilai sandi). Route ditaruh di grup `api` di samping `/auth/me`
  — BUKAN grup tenant — agar tetap dapat dipakai saat langganan
  kedaluwarsa/disuspend (memulihkan akun tidak boleh ikut
  terkunci). UI: halaman **`/profil` (Profil & Keamanan)** yang
  selalu terjangkau dari tautan di kartu pengguna sidebar (tidak
  terikat menu RBAC — layanan mandiri, sejajar /auth/me; AppShell
  mengecualikannya dari layar kunci seperti /auth/me di server),
  memakai fetch KHUSUS di `api.gantiSandiSendiri` — 401 sandi-salah
  tidak memanggil `sesiBerakhir` (jebakan yang sama yang dulu
  ditangani untuk Master; terbukti di uji browser langkah A7:
  pesan tampil, pengguna tetap di /profil).
- **Ubah nama tampil mandiri (DIBANGUN ronde ini).** `PUT
  /auth/profil {nama}` di halaman yang sama (kosong → 422, maks
  120), tercatat `PROFILE_UPDATE`; email/peran/unit tetap wewenang
  admin. Sesudah simpan, halaman memanggil `refreshMe()` agar
  sidebar langsung memakai nama baru.
- **Ganti sandi Master (SUDAH ADA)** — S28 dijalankan ulang dalam
  regresi gabungan ronde ini, tetap hijau.
- **Lupa sandi mandiri via email (BELUM ADA — batas jujur, tidak
  dikarang).** Pengiriman email/WA nyata memang belum tersambung
  (notifikasi model outbox), jadi tautan pemulihan email akan
  menjadi alur palsu. Jalur pemulihan yang nyata: reset oleh
  Owner (di atas) atau penonaktifan oleh Master. Tercatat juga di
  PANDUAN §5 dan di halaman /profil itu sendiri.

### 31.2 Sapuan "tidak ada yang statis"

- **(b) DIPERBAIKI — subjudul Organisasi & Unit.** Dulu tertanam
  "PT Nusantara Karya — struktur unit kerja, …" untuk SEMUA
  tenant. Kini memakai `user.perusahaan.nama` dari /auth/me
  (cadangan "Perusahaan Anda"). Dibuktikan uji browser A2 pada
  perusahaan uji bernama lain.
- **(b) DIPERBAIKI — resolusi `org.nama` (kop cetak & Pengaturan).**
  Tiga lapis hardcode nama perusahaan pertama ditemukan:
  (1) bawaan registri `org.nama` = "PT Nusantara Karya" menjadi
  nilai efektif tenant mana pun yang belum menyimpan barisnya;
  (2) `kopHTML` menjadikan nama itu cadangan terakhir saat profil
  kosong; (3) pratinjau kop di halaman Pengaturan memakai fallback
  yang sama di sisi klien. Pola seed memang menulis org.nama =
  nama perusahaan saat pendaftaran, jadi paparan praktisnya:
  tenant yang **mengosongkan** org.nama (nilai teks kosong sah)
  akan mencetak kop perusahaan pertama, dan kolom "nilai bawaan"
  Pengaturan menampilkan nama perusahaan pertama ke semua tenant.
  Perbaikan satu sumber di `SettingsService`: field resolver
  `NamaPerusahaan` (dipasang `cmd/server` dari
  `SaasRepo.FindCompany`); `Nilai("org.nama")` kini berurutan
  baris DB bernilai → **nama perusahaan sendiri** → bawaan
  registri (yang hanya berlaku konteks tanpa tenant);
  `Semua()` menampilkan resolusi yang sama sebagai nilai &
  bawaannya; `kopHTML` membuang hardcode-nya (cadangan terakhir
  kini nama produk); pratinjau kop klien memakai
  `user.perusahaan.nama`. Dikunci S35 terhadap perusahaan baru:
  /settings memuat namanya sendiri sebagai nilai & bawaan, cetak
  KIB memuat namanya dan TIDAK memuat "PT Nusantara Karya" —
  sebelum maupun sesudah org.nama dikosongkan — dan mengikuti
  perubahan org.nama berikutnya. (Cetak yang dinamis untuk tenant
  pertama memang sudah terkunci S18 sejak Paket Dinamis.)
- **(a) Statis yang BENAR (bukan temuan):** label menu & teks
  bantuan; enam peran bawaan + deskripsinya di halaman Organisasi
  (daftar peran yang dapat dipilih tetap dibaca dari API RBAC);
  nilai bawaan branding lapis ketiga ("InvenTrack", #ea580c,
  #7c3aed); paket & akun seed; angka bawaan registri pengaturan
  selain org.nama (ambang/jenjang/template memiliki makna produk,
  dan nilai efektifnya tetap dapat diubah per tenant).
- **(a) Terbukti dinamis tanpa perubahan:** statistik dashboard
  (API /dashboard), angka panel Master (S23 membuktikan
  total_perusahaan berubah 1→2 saat perusahaan baru mendaftar),
  template notifikasi (dibaca dari pengaturan per tenant oleh
  NotifService lewat `KunciTemplateNotif`/`RenderTemplate`),
  ambang & jenjang persetujuan (Paket Dinamis, S18), kop dokumen
  (S18 + perbaikan di atas). Penelusuran href mati / onClick
  kosong / teks "segera hadir" di seluruh frontend: nihil.
- **(c) Batas nyata:** notifikasi WA/email masih outbox (belum
  ada kredensial pengiriman) — konsekuensinya lupa sandi mandiri
  belum ada (31.1); pembayaran Midtrans & Login Google live
  menunggu kredensial asli pemilik platform (bab 22/28).

### 31.3 Verifikasi ronde ini

- Baseline sebelum perubahan: 870/870. Sesudah: **regresi penuh
  917/917 lulus, 0 gagal** (S35 = 47 pemeriksaan baru). `go build`,
  `go vet`, `go test ./...`, `gofmt -l` bersih; `tsc --noEmit` &
  `next build` bersih.
- **Uji browser** (Chromium lokal + puppeteer-core, harness
  `akun35.js`): 10/10 langkah — daftar perusahaan uji → subjudul
  Organisasi memuat nama perusahaan itu → Owner membuat pengguna
  lewat UI → Owner mereset sandinya lewat formulir Ubah → sandi
  lama ditolak → masuk dengan sandi reset → sandi saat ini salah
  di /profil tampil sebagai pesan TANPA menendang sesi → ganti
  sandi mandiri berhasil → nama tampil berubah & sidebar mengikuti
  → keluar & masuk dengan sandi mandiri baru. **0 error konsol
  aplikasi**; 2 log resource 401 yang muncul adalah respons yang
  memang disengaja diuji (login sandi lama & sandi saat ini
  salah), dicatat terpisah oleh harness. Perusahaan uji dihapus
  dari DB utama sesudahnya; DB kembali seed bersih (1 perusahaan,
  7 pengguna, 16 barang, 3 paket, 0 pembayaran, 0 tiket).
- PANDUAN §5 diperbarui (reset oleh Owner, ganti sandi & nama
  mandiri, batas lupa sandi) dan §6 (angka regresi 917 + S35).
## 32. Ronde UX — Responsif HP/Tablet/PC, Pagination Preventif, Loading Konsisten & Bukti Branding (2026-11-04)

Perintah Zepi (chat utama, 2026-11-04): (1) UI/UX responsif di HP,
tablet, dan PC; (2) semua proses secara UX lebih cepat; (3) Master/
Owner bisa mengatur logo, title, dan favicon per perusahaan. Ronde
ini menutup dua butir polish yang lama terparkir: header mobile
ringkas (butir 7) dan pagination preventif (butir 8); standardisasi
keadaan loading yang tercantum di §18.3 kini tercakup oleh perintah
(2) — tiga butir §18.3 lain tidak disentuh.

### 32.1 Bagian 3 — branding dibuktikan, satu celah diperbaiki

Sistem branding §28 diverifikasi ulang end-to-end di browser
(bukan dibangun ulang): Owner perusahaan uji mengganti judul, logo,
favicon → sidebar, judul tab, dan favicon tab berganti; perusahaan
baru yang mendaftar TIDAK mewarisi branding tenant lain; Master
menetapkan branding global; Owner mengosongkan brandingnya →
fallback global berlaku. Satu celah nyata ditemukan & diperbaiki
di `web/lib/branding.ts`: `terapkanFavicon` sebelumnya berhenti
dini bila `favicon_url` efektif kosong, sehingga favicon blob
perusahaan yang dihapus tetap menempel di tab sampai reload penuh.
Kini href ikon bawaan dokumen ditangkap sekali (`faviconBawaan`)
saat pertama kali diganti, dan dipulihkan (blob di-revoke) saat
branding efektif tak lagi punya favicon. Langkah & hasil uji
browser: 15/15 pemeriksaan lulus, 0 error konsol (naskah uji branding-e2e.mjs di stack isolasi)

Dua celah nyata lain ditemukan oleh uji yang sama dan diperbaiki
di tempat:

- **Formulir BrandingCard membuang ketikan yang belum disimpan.**
  Semua aksi kartu (simpan/unggah/hapus) lewat `jalankan()` →
  `terapkanView()` yang menimpa state formulir dari respons.
  Akibatnya: ketik judul baru → unggah logo → judul yang belum
  disimpan diam-diam kembali ke nilai lama. Kini `terapkanView`
  menerima `sinkronForm`: aksi berkas (unggah/hapus logo &
  favicon) hanya menyegarkan `view`, tidak menyentuh formulir;
  sinkronisasi formulir hanya pada muat awal, simpan, dan
  pengosongan eksplisit. (Formulir Branding Global Master tidak
  punya celah ini — unggah berkasnya memang tidak menyentuh
  state teks.)
- **Shell Master tidak menyegarkan brandingnya sendiri.**
  Branding kedua shell dibaca dari `user.branding` (/auth/me).
  Sisi tenant menyegarkan lewat `refreshMe()` di BrandingCard,
  tetapi halaman Pengaturan Platform tidak memanggilnya:
  sesudah Master menyimpan judul global, shell Master tetap
  menampilkan judul lama sampai masuk ulang (nilai tersimpan
  terbukti benar — halaman masuk & fallback tenant langsung
  memakainya). Kini `simpanPengaturan` dan unggah/hapus berkas
  branding global memanggil `await refreshMe()` sesudah sukses..

### 32.2 Bagian 2a — pagination server opt-in (S36)

Pola mengikuti pagination yang sudah ada untuk daftar Master &
tiket (envelope `Halaman<T>`), diterapkan sebagai OPT-IN agar
konsumen lama tidak berubah:

- `backend/internal/handler/paginasi_halaman.go`: `modeHalaman`
  (aktif hanya bila parameter `halaman`/`per_halaman` hadir),
  `offsetHalaman`, `hasilHalaman[T]`, `bungkusHalaman`.
- Bila parameter hadir → SQL COUNT + LIMIT/OFFSET yang selalu
  tersaring `company_id`; respons `{daftar, total, halaman,
  per_halaman}` dengan `daftar: []` (bukan null) di luar jangkauan.
  Bila absen → array utuh persis seperti sebelumnya (dropdown &
  pemilih yang mengonsumsi /items, /users, /maintenance, /opname,
  /approvals tidak berubah perilakunya).
- Endpoint: /items, /logs, /goods-receipts, /basts, /loans,
  /approvals, /mutations, /disposals, /maintenance, /opname,
  /users. Pengayaan (nama petugas, ringkasan sesi, dst.) hanya
  berjalan atas irisan halaman, bukan seluruh daftar — di situlah
  penghematan servernya. /logs lawas tetap dibatasi bawaan 100
  baris (parameter `limit`, dibatasi repo maksimum 500); mode
  halaman menghitung total sebenarnya.
- Frontend: komponen bersama `web/components/Pager.tsx` (`Pager`
  + `BarisMemuat`) & klien `*Halaman` di `web/lib/api.ts`. Halaman
  yang berpindah: inventaris, peminjaman, bast, gudang (tabel
  penerimaan), migrasi, penghapusan, perawatan, opname,
  persetujuan, organisasi (tabel pengguna), @25 baris/halaman.
  Dokumen memakai Pager yang sama secara SISI KLIEN (daftarnya
  agregat lintas tabel yang disusun server per permintaan —
  yang dicegah adalah render DOM utuh). Organisasi tetap memuat
  daftar utuh KHUSUS untuk kartu hierarki (nama pengguna per
  unit); tabel manajemennya yang terpaginasi.
- Kontrak dikunci S36 di scripts/e2e.sh: untuk 11 endpoint —
  total envelope == jumlah array utuh, ukuran halaman benar,
  halaman 2 mulai dari baris berbeda, halaman 999 → `[]`, filter
  tetap menyempitkan total, dan perusahaan baru mulai dari
  total 0 (isolasi tenant pada angka total).

### 32.3 Bagian 2b — loading konsisten & langkah yang dikurangi

- Semua daftar yang berpindah kini menampilkan pola yang sama:
  baris `Memuat…` di badan tabel selama memuat, lalu data atau
  baris kosong yang sebenarnya — tidak ada lagi halaman yang
  menampilkan "Belum ada X" sesaat padahal data sedang diambil.
  Notifikasi & dokumen memakai pola baris yang sama.
- Pencarian inventaris sebelumnya menembakkan 2 request per
  ketikan (React strict-mode effect ganda atas 1 request per
  ketikan): terukur 18 request untuk 9 huruf. Kini ada debounce
  300 ms (`web/lib/useDebounce.ts`) — terukur 2
  request untuk ketikan yang sama. Debounce yang sama diterapkan
  ke pencarian daftar Master (perusahaan, akun, tiket).
- Pengukuran kasar di stack isolasi (316 barang, 150 peminjaman;
  Chromium lokal, angka apa adanya): inventaris sebelum
  963 ms/316 baris → sesudah 461 ms/25 baris; peminjaman sebelum
  198 ms/150 baris → sesudah 108 ms/25 baris. Tujuan ronde ini
  bukan angka render mentah per halaman — DOM yang dirender
  turun 316→25 baris — melainkan beban yang tidak lagi tumbuh
  bersama jumlah data.

### 32.4 Bagian 1 — responsif & header mobile ringkas

- Header mobile (globals.css ≤860px): blok sidebar sebelum ronde
  316px di lebar 390px; kini padding/jarak dipadatkan dan kartu
  pengguna menjadi baris mengalir (nama • peran • lencana •
  tombol sebaris/membungkus) → terukur 195px.
  Tidak ada informasi yang dibuang.
- Tabel tiket tenant sebelumnya di dalam kartu `overflow:hidden`
  TANPA `.table-wrap` — di HP kolomnya terpotong tanpa bisa
  digeser; kini terbungkus `.table-wrap`. Tabel dashboard (aset
  per kategori) juga kini terbungkus.
- Audit browser: 84 pemeriksaan halaman×lebar
  (HP 390, tablet 820, PC 1366; tenant 20 halaman, Master 6
  halaman, publik 2 halaman), overflow horizontal halaman,
  tabel liar di luar .table-wrap, dan error konsol: 83 bersih; 1 temuan nyata (tabel /platform/tiket di 390px belum terbungkus .table-wrap — diperbaiki & diverifikasi ulang: tabel liar 0, bungkus bisa digeser) dan 0 error konsol di semua halaman.

### 32.5 Verifikasi ronde ini

- Baseline sebelum perubahan: 917/917. Sesudah: **regresi penuh
  987/987 lulus, 0 gagal** (S36 = 70 pemeriksaan
  baru). `go build`, `go vet`, `go test ./...`, `tsc --noEmit`,
  dan `next build` bersih. Tanpa perubahan skema DB (terakhir
  tetap 000011) dan tanpa perubahan alur bisnis.
- **(Batas nyata):** /logs tidak punya konsumen frontend (hanya
  disebut sebagai teks di Pengaturan) — pagination backend-nya
  ditambahkan demi konsistensi kontrak, belum ada UI halamannya.
  Angka waktu muat adalah pengukuran kasar satu mesin lokal,
  bukan patokan produksi.
