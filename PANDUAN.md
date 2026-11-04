# Panduan InvenTrack — Menjalankan Aplikasi

Panduan praktis memakai & menjalankan **InvenTrack** (aplikasi manajemen
inventaris nyata dari prototipe UI/UX): backend **Go + Gin + GORM**,
database **MySQL 8**, frontend **Next.js + zustand**.

Dokumen pendamping:

- **PENJELASAN_KODE.md** — arsitektur & penjelasan kode per milestone.
- **README_DEV.md** — ringkasan teknis + daftar endpoint untuk pengembang.

---

## 1. Akun contoh (seed) — WAJIB diganti sandinya

Setelah seed, ada 6 akun contoh. Semua memakai kata sandi default yang
sama: **`inventrack123`** — ini contoh publik di repo, **ganti sebelum
aplikasi dipakai sungguhan** (lihat §5).

| Email | Peran | Cakupan |
|---|---|---|
| `superadmin@inventrack.local` | Owner (dulu Super Admin) | Semua unit, semua aksi, kelola pengguna |
| `bagas@inventrack.local` | Admin Inventaris | Semua unit (petugas pencatat pusat) |
| `dewi@inventrack.local` | Pimpinan / Kepala Unit | Persetujuan berjenjang |
| `andi@inventrack.local` | Auditor | Semua unit, read-only (+ memimpin opname) |
| `sari@inventrack.local` | Admin Unit | Hanya unit Keuangan & Umum |
| `rizky@inventrack.local` | Pegawai | Hanya unit Operasional, baca + ajukan pinjam |

Data contoh: 16 aset prototipe (nilai perolehan total Rp258.950.000,
nilai buku Rp115.343.750), 7 stok habis pakai, 5 unit kerja, 7 ruangan
+ 2 gudang, 5 kategori, 5 vendor. Untuk mulai dari kosong, cukup
jangan jalankan seeder pada database production Anda sendiri — seed
memang hanya untuk contoh/demo.

## 2. Cara A — Menjalankan lokal (tanpa Docker)

Prasyarat: Go ≥ 1.25, Node ≥ 20, MySQL 8 berjalan.

**Langkah 1 — siapkan database & user** (sekali saja, sebagai root MySQL):

```sql
CREATE DATABASE inventrack_db CHARACTER SET utf8mb4;
CREATE USER 'inventrack'@'localhost' IDENTIFIED BY 'inventrack';
GRANT ALL PRIVILEGES ON inventrack_db.* TO 'inventrack'@'localhost';
-- untuk skrip uji regresi (opsional):
CREATE DATABASE inventrack_test CHARACTER SET utf8mb4;
GRANT ALL PRIVILEGES ON inventrack_test.* TO 'inventrack'@'localhost';
FLUSH PRIVILEGES;
```

**Langkah 2 — backend** (terminal 1):

```bash
cd backend
go run ./cmd/migrate up   # terapkan migrasi skema berversi (saat ini v11)
go run ./cmd/seed         # isi data contoh (idempoten — aman diulang)
go run ./cmd/server       # API di http://localhost:8080
```

Konfigurasi backend lewat environment (lihat `.env.example`):
`DB_DSN` (default `inventrack:inventrack@tcp(localhost:3306)/inventrack_db`),
`JWT_SECRET` (**ganti di production**), `PORT`, `UPLOAD_DIR`, `CORS_ORIGIN`,
`PLATFORM_SECRET_KEY` (kunci enkripsi token platform SaaS — **ganti di
production**), serta `APP_PUBLIC_URL` & `GOOGLE_REDIRECT_BASE` untuk
Login Google (lihat §12.1).

**Langkah 3 — frontend** (terminal 2):

```bash
cd web
npm install
npm run dev               # http://localhost:3000
```

Untuk mode production lokal: `npm run build && npm start`.
Alamat API yang dipakai browser diatur lewat `web/.env.local`:
`NEXT_PUBLIC_API_URL=http://localhost:8080`.

Makefile di akar repo menyediakan pintasan: `make migrate`, `make seed`,
`make run-api`, `make run-web`, `make test`, `make build`.

## 3. Cara B — Docker Compose (laptop / VPS)

Prasyarat: Docker + Docker Compose terpasang.

```bash
cp .env.example .env
# EDIT .env: ganti JWT_SECRET (acak & panjang), MYSQL_PASSWORD,
# MYSQL_ROOT_PASSWORD. Untuk VPS, sesuaikan juga API_PUBLIC_URL
# dan CORS_ORIGIN dengan domain/IP publik (lihat catatan di bawah).
docker compose up -d --build
```

Yang terjadi saat `up`: MySQL menyala → API menunggu MySQL **sehat**
(healthcheck) → **migrasi berjalan otomatis → seeder idempoten →
server** → web menyala setelah API **sehat** (healthcheck
`/api/v1/health`). Buka **http://localhost:3000**, API di
**http://localhost:8080**, MySQL di port 3306 (untuk debug; boleh
ditutup dari publik). Ketiga port host bisa digeser dari `.env`
(`WEB_PORT`/`API_PORT`/`MYSQL_PORT`) bila bertabrakan dengan layanan
lain di mesin Anda.

**Variabel `.env` yang dipakai Compose** (daftar lengkap berkomentar
ada di `.env.example`):

| Variabel | Guna | Bawaan |
|---|---|---|
| `MYSQL_DATABASE` / `MYSQL_USER` | nama DB & pengguna aplikasi | `inventrack_db` / `inventrack` |
| `MYSQL_PASSWORD` / `MYSQL_ROOT_PASSWORD` | kata sandi MySQL | **wajib diganti** |
| `JWT_SECRET` | kunci tanda tangan token login | **wajib diganti** (acak & panjang) |
| `JWT_TTL_HOURS` | masa berlaku token login (jam) | `12` |
| `API_PUBLIC_URL` | alamat API yang dijangkau **browser**; tertanam ke web saat build | `http://localhost:8080/api/v1` |
| `CORS_ORIGIN` | origin web yang diizinkan memanggil API | `http://localhost:3000` |
| `PLATFORM_SECRET_KEY` | kunci enkripsi token platform (Midtrans/Google) yang diatur Master dari panel | **wajib diganti** (acak & panjang) |
| `APP_PUBLIC_URL` | origin publik web; tujuan kembali seusai Login Google | `http://localhost:3000` |
| `GOOGLE_REDIRECT_BASE` | basis URL callback Google bila API beda origin dari web | kosong = sama dengan `APP_PUBLIC_URL` |
| `WEB_PORT` / `API_PORT` / `MYSQL_PORT` | port terbit di host | `3000` / `8080` / `3306` |

**Wajib diganti sebelum production:** `JWT_SECRET`,
`PLATFORM_SECRET_KEY`, `MYSQL_PASSWORD`, `MYSQL_ROOT_PASSWORD`
— dan kata sandi bawaan
semua akun contoh (`inventrack123`, lihat §5) segera setelah login
pertama.

Data persisten di volume Docker: `mysql_data` (database) dan
`uploads_data` (berkas bukti unggahan). Menghentikan: `docker compose
down` (data tetap); `docker compose down -v` menghapus data juga —
hati-hati.

**Catatan VPS/domain:** `API_PUBLIC_URL` dibaca browser pengguna
(Compose meneruskannya sebagai argumen build `NEXT_PUBLIC_API_URL`),
jadi nilainya harus alamat API yang bisa dijangkau browser (mis.
`https://api.domainanda.com/api/v1`), dan `CORS_ORIGIN` harus origin
web (mis. `https://domainanda.com`). Karena nilai itu tertanam saat
build web, ubah `.env` **sebelum** `docker compose up --build`
pertama; mengubahnya kemudian wajib diikuti
`docker compose up -d --build web`.

> Status pengujian: paket Compose ini **dijalankan ulang dan
> dibuktikan pada 2026-10-28 (ketika itu skema v6, RBAC dinamis)**
> — di VM pengembangan lewat Podman + podman-compose
> (daemon Docker murni tidak dapat berjalan di VM itu; di laptop/VPS
> Anda Docker Compose biasa yang dipakai, tanpa penyesuaian apa pun).
> Bukti dari volume kosong: MySQL siap → API bermigrasi ke skema 6
> (dirty 0) + seed → health 200 → login Super Admin → dashboard
> kanonik (16 aset, Rp258.950.000, nilai buku Rp115.343.750) →
> endpoint peran memuat 6 peran + matriks izin persis bawaan → web
> 200 dengan alamat API tertanam sesuai `API_PUBLIC_URL` → API
> di-restart & `up` diulang: hitungan data **tetap** (16 aset,
> 6 pengguna, 6 peran, 181 baris izin) — seed terbukti idempoten.
> Rincian & batas jujur pengujian sandbox: PENJELASAN_KODE.md §21.
> Skema kini sudah v11 — migrasi diterapkan otomatis saat API
> start, sehingga urutan boot yang terbukti itu tetap berlaku.
> Saat `up` pertama kali, pantau `docker compose logs -f api` untuk
> memastikan urutan yang sama.

## 4. Mengakses dari HP (satu jaringan / Tailscale)

Aplikasi web responsif dan menu Scan QR memang dirancang untuk HP.

- **Satu jaringan Wi-Fi yang sama:** jalankan stack di laptop, lalu di
  HP buka `http://<IP-LAN-laptop>:3000`. Agar API ikut terjangkau,
  set `API_PUBLIC_URL=http://<IP-LAN-laptop>:8080/api/v1` dan
  `CORS_ORIGIN=http://<IP-LAN-laptop>:3000` di `.env`, lalu build
  ulang web (`docker compose up -d --build web`).
- **Lewat Tailscale** (pola yang sama seperti proyek-proyek sebelumnya):
  laptop & HP masuk tailnet yang sama; pakai IP Tailscale laptop
  menggantikan IP LAN pada langkah di atas. Kamera untuk Scan QR
  membutuhkan konteks aman — akses lewat `localhost` di perangkat itu
  sendiri atau HTTPS; bila kamera tidak tersedia, halaman Scan tetap
  menyediakan jalur ketik/tempel kode aset.

## 5. Mengganti kata sandi & membuat Super Admin kedua

1. Login sebagai Super Admin → menu **Organisasi & Unit** (manajemen
   pengguna hanya untuk Super Admin).
2. Ganti kata sandi semua akun contoh (tombol **Ubah** pada baris
   pengguna → isi kata sandi baru), terutama Super Admin.
3. **Buat akun Super Admin kedua.** Ini penting secara desain: aturan
   pemisahan tugas melarang pengusul menyetujui usulannya sendiri —
   usulan milik satu-satunya Super Admin (mis. penghapusan jenjang
   akhir) hanya bisa difinalkan Super Admin **lain**.
4. Di Docker, ganti juga `JWT_SECRET` di `.env` lalu
   `docker compose up -d --build` — semua token lama otomatis gugur.

**Reset & ganti sandi sehari-hari (sejak 2026-11-02):**

- **Reset oleh Owner**: pengguna lupa sandi → Owner membukanya dari
  Organisasi & Unit → tombol **Ubah** → isi "Kata sandi baru" →
  Simpan. Sandi lama langsung tidak berlaku; sampaikan sandi baru
  ke pengguna lewat jalur aman di luar aplikasi.
- **Ganti sandi mandiri**: SETIAP pengguna dapat mengganti sandinya
  sendiri lewat tautan **Profil & Keamanan** di kartu pengguna
  sidebar (isi sandi saat ini + sandi baru ≥ 8 karakter; sesi tetap
  aktif sesudahnya). Di halaman yang sama pengguna dapat mengubah
  **nama tampilnya** sendiri — email, peran, dan unit tetap
  wewenang Owner.
- **Lupa sandi mandiri lewat email BELUM tersedia**: pengiriman
  email/WA nyata belum tersambung (notifikasi masih outbox), jadi
  tidak ada tautan "lupa kata sandi" yang dikirim sistem. Jalur
  pemulihannya adalah reset oleh Owner di atas (atau Master
  menonaktifkan akun bermasalah dari panel platform).

## 6. Menjalankan uji regresi gabungan (E2E)

Satu skrip menjalankan 987 pemeriksaan atas seluruh alur M1–M5 +
Paket Dinamis + RBAC dinamis + Ronde Review (S21) + Probe API (S22)
+ SaaS multi-tenant & billing (S23–S25) + Google & tiket (S26–S27)
+ ganti sandi Master (S28) + ronde-ronde lanjutan (S29–S34)
+ audit akun & statis: kelola pengguna tuntas, reset sandi Owner,
ganti sandi & nama mandiri, kop per tenant (S35) + kontrak
pagination server opt-in untuk 11 endpoint daftar (S36) terhadap
database **uji** (`inventrack_test`) — database utama tidak
disentuh, dan DB uji dikembalikan ke seed murni sesudahnya:

```bash
bash scripts/e2e.sh
# opsi: TEST_PORT=18099  TEST_DSN="..."  KEEP=1 (debug, tanpa reset)
```

Prasyarat: Go, curl, jq, python3, MySQL berjalan dengan database
`inventrack_test` (lihat §2 langkah 1). Skrip membangun biner sendiri,
mereset skema DB uji ke versi terakhir, mengisi seed, menyalakan
server uji di port sendiri, dan melaporkan ringkasan lulus/gagal.

## 7. Menambah migrasi skema baru

Skema dikelola berkas `.sql` berversi di `backend/migrations/`
(gaya golang-migrate, versi tercatat di tabel `schema_migrations`):

1. Buat pasangan berkas bernomor berikutnya, mis.
   `000012_tambah_kolom_x.up.sql` dan `000012_tambah_kolom_x.down.sql`
   (down = pembatalan persis dari up). Versi terakhir saat ini: 11
   (`000011_nomor_dokumen_komposit` — indeks unik nomor dokumen
   menjadi komposit per perusahaan).
2. **Jangan pernah mengedit berkas migrasi yang sudah diterapkan** di
   database mana pun — buat migrasi baru.
3. **Aturan berkas:** komentar di dalam berkas migrasi **tidak boleh
   mengandung titik koma (`;`)** — runner memisah pernyataan pada `;`,
   komentar bertitik-koma akan memotong pernyataan di tengah.
4. Terapkan & periksa: `go run ./cmd/migrate up`,
   `go run ./cmd/migrate version`; turun satu langkah:
   `go run ./cmd/migrate down`.
5. Perubahan data contoh adalah urusan **seeder** (`cmd/seed`),
   bukan migrasi.

## 8. Backup sederhana

Dua hal yang perlu dibackup: **database** dan **folder uploads**
(berkas bukti foto/dokumen hidup di luar database).

```bash
# Database (lokal maupun di dalam container MySQL):
mysqldump -u root -p inventrack_db > backup-inventrack-$(date +%F).sql

# Uploads lokal:
tar czf backup-uploads-$(date +%F).tgz backend/uploads

# Docker: salin isi volume uploads_data, atau bind-mount-kan folder
# host ke /app/uploads pada service api di docker-compose.yml.
```

Restore database: `mysql -u root -p inventrack_db < backup-....sql`,
lalu jalankan `go run ./cmd/migrate version` untuk memastikan versi
skema sesuai kode.

## 9. Pengaturan dinamis (halaman Pengaturan)

Sejumlah aturan yang dulu menempel di kode kini diubah dari aplikasi:
menu **Pengaturan** di sidebar. Yang dapat diatur:

- **Persetujuan** — ambang nilai tinggi (bawaan Rp25.000.000: mutasi
  bernilai buku ≥ ambang naik satu jenjang) dan jumlah jenjang per
  jenis (peminjaman bawaan 1, mutasi 1, penghapusan 2; rentang 1–3).
  Penghapusan selalu berakhir di Super Admin, bahkan pada 1 jenjang.
  **Penting:** perubahan hanya berlaku untuk pengajuan yang dibuat
  SESUDAHNYA — pengajuan yang sedang berjalan tetap memakai rencana
  jenjang yang tersimpan saat ia dibuat.
- **Organisasi & Kop Dokumen** — nama, baris kop, alamat, telepon,
  email. Profil ini menjadi kop SEMUA dokumen cetak (BAST, BA Mutasi,
  BA Penghapusan, BA Opname, KIB, DBR, Semesteran, Penyusutan);
  halaman Pengaturan menampilkan pratinjau kopnya.
- **Template Notifikasi** — teks isi notifikasi untuk empat pemicu
  (persetujuan menunggu, peminjaman terlambat, stok menipis, garansi
  mendekati). Pakai placeholder seperti `{barang}`, `{kode}`,
  `{jumlah}`, `{tanggal}`, `{unit}` (daftar lengkap tampil di
  halaman); placeholder yang tidak dikenal ditolak saat menyimpan.
- **Garansi** — daftar ambang hari pengelompokan pengingat garansi
  (bawaan `90,30,7`).
- **Branding Aplikasi** — judul aplikasi, warna primer & sekunder
  UI, logo, dan favicon perusahaan Anda (kartu teratas halaman
  Pengaturan, lengkap dengan pratinjau langsung). Berlaku untuk
  SEMUA akun perusahaan begitu disimpan. Lihat §12.4 untuk aturan
  warisannya dari branding global Master.

Hak akses: halaman dapat DIBACA Super Admin, Admin Inventaris, dan
Pimpinan; **mengubahnya hanya Super Admin** — peran lain melihat
nilai dalam keadaan terkunci, dan setiap perubahan tercatat di Log
Aktivitas (kunci: nilai lama → nilai baru). Nilai bawaan persis sama
dengan perilaku aplikasi sebelum fitur ini ada, jadi membiarkan semua
pengaturan apa adanya adalah pilihan yang sah.

## 10. Peran & hak akses dinamis (RBAC)

Sejak migrasi skema 000006, **siapa boleh melihat menu apa dan
melakukan aksi apa diatur dari aplikasi** — bukan lagi menempel di
kode. Di menu **Pengaturan → Peran & Hak Akses** (hanya Super Admin):

- Setiap **peran** punya *cakupan* (semua unit / unit sendiri) dan
  daftar **izin** (menu yang terlihat + aksi yang boleh dilakukan).
  Centang/uncentang izin lalu simpan — perubahan berlaku **seketika**
  untuk semua pengguna peran itu, tanpa mereka login ulang.
- **Buat peran baru**: beri nama & cakupan (mulai tanpa izin),
  centang izinnya, lalu tetapkan ke pengguna lewat menu Organisasi
  & Unit — pilihan perannya membaca daftar ini.
- **Pengaman anti-terkunci**: peran Super Admin tidak dapat dicabut
  izin intinya (kelola peran, kelola pengguna, ubah pengaturan),
  tidak dapat diubah cakupannya, dan tidak dapat dihapus; peran
  bawaan lain tidak dapat dihapus; peran yang sedang dipakai
  pengguna tidak dapat dihapus. Upaya melanggar ditolak dengan
  alasan yang jelas.
- Yang **selalu berlaku** dan tidak dapat dimatikan dari sini:
  pemisahan tugas (pengusul tidak boleh menyetujui usulannya
  sendiri) dan cakupan unit (izin membuka aksi, cakupan membatasi
  wilayah — peran tambahan menambah izin, tidak memperluas wilayah).
- Tampilan mengikuti hak: menu di luar hak tidak muncul di sidebar,
  tombol aksi yang tidak diizinkan disembunyikan, dan membuka alamat
  menu terlarang mengarahkan ke Dashboard dengan pemberitahuan.
  Server tetap penegak sesungguhnya (403) — tampilan hanya cermin.
- Setiap perubahan peran tercatat di Log Aktivitas.

Enam peran bawaan terpasang dengan pembagian yang sama seperti
perilaku aplikasi sebelumnya; membiarkannya apa adanya adalah
pilihan yang sah.

## 11. Batas jujur aplikasi saat ini

- **Notifikasi WhatsApp/Email BELUM terkirim nyata.** Mesin notifikasi
  bekerja sebagai *outbox tercatat*: kanal internal langsung tampil di
  aplikasi; kanal WhatsApp/Email berstatus "Menunggu Pengiriman" —
  antrean yang siap diambil pengirim sungguhan begitu kredensial
  Fonnte/SMTP tersedia. Jangan membaca status itu sebagai "terkirim".
- **Belum ada mode offline/sinkronisasi** — pekerjaan lapangan
  membutuhkan koneksi ke server (draf opname tersimpan di server,
  bukan di perangkat).
- Watermark bukti foto berupa **label metadata** (kode aset, petugas,
  waktu), belum digambar visual ke piksel foto.
- Kata sandi & JWT contoh di repo adalah nilai pengembangan — ikuti §5
  sebelum pemakaian nyata.

## 12. Mode SaaS — Master platform, Owner perusahaan & langganan

Sejak transformasi SaaS, satu instalasi InvenTrack melayani **banyak
perusahaan (tenant)** yang datanya terisolasi penuh satu sama lain.
Data contoh §1 (PT Nusantara Karya) adalah **perusahaan #1**; peran
puncak di dalam perusahaan kini bernama **Owner** (dulu "Super
Admin" — akun `superadmin@inventrack.local` adalah Owner-nya).
Di atas semua perusahaan ada satu akun **Master** milik pengelola
platform (Anda):

| Email | Jenis | Sandi bawaan |
|---|---|---|
| `master@inventrack.local` | Master platform | `inventrack123` — **wajib diganti** |

### 12.1 Langkah pertama Master

1. **Masuk sebagai Master** di halaman login — Anda diarahkan ke
   panel Master di `/platform` (bukan dashboard perusahaan).
   Ganti sandi bawaannya segera lewat kartu **Keamanan — Ganti
   Kata Sandi** di `/platform/pengaturan` (halaman yang sama
   dengan langkah 2–3 di bawah): isi sandi saat ini, sandi baru
   (minimal 8 karakter, tidak boleh sama dengan sandi saat ini,
   dan tidak boleh hanya berisi spasi — kaidah yang sama berlaku
   untuk pendaftaran perusahaan & pembuatan akun oleh Owner),
   dan konfirmasinya. Sesi Anda tetap aktif sesudahnya — tidak
   perlu masuk ulang. Sandi akun perusahaan diganti Owner lewat
   menu Organisasi & Unit (§5). Catatan kecil: di halaman yang
   sama, kunci Midtrans/Google yang tersimpan hanya pernah
   ditampilkan 4 karakter terakhirnya — dan kunci yang sangat
   pendek ditampilkan tersamar penuh.
2. **Isi kunci Midtrans** di kartu **Pembayaran — Midtrans**
   pada `/platform/pengaturan`: Server Key + Client Key, lalu
   pilih mode **Sandbox (pengembangan)** atau **Production
   (live)**. Mode yang tersimpan menentukan host Snap & alamat
   verifikasi webhook yang dipakai semua checkout. Tanpa kunci
   ini tombol bayar Owner nonaktif dengan keterangan yang sopan
   — tidak ada error mentah. Token tersimpan **terenkripsi** di
   database dan tidak pernah ditampilkan penuh. Saat production
   memakai domain sendiri, daftarkan juga **URL webhook** yang
   tampil di kartu yang sama (bentuknya
   `<domain>/api/v1/webhooks/midtrans`) di dashboard Midtrans
   (Settings → Configuration) — tanpa itu status pembayaran
   tidak terkonfirmasi otomatis ke server.
3. **Aktifkan Login Google** (opsional): buat OAuth Client di
   Google Cloud Console, daftarkan **URL callback yang tampil di
   kartu **Login Google** pada halaman `/platform/pengaturan`
   yang sama** sebagai Authorized redirect URI, lalu isi Client
   ID + Client Secret di sana. Selama belum diisi, tombol
   "Lanjutkan dengan Google" nonaktif. Kartu yang sama memuat
   saklar **Login Google aktif**: matikan untuk menyembunyikan
   tombol Google & menolak alurnya sementara TANPA menghapus
   Client ID/Secret — menyalakan lagi langsung memulihkannya.
   Alur login Google harus **diselesaikan di browser yang sama**
   dengan yang memulainya (ada cookie pengaman anti-CSRF) — jangan
   membuka tautan mulainya di satu browser lalu menyelesaikan
   masuknya di browser lain.
4. **Kelola paket langganan** di `/platform/paket` — bawaan:
   1 bulan Rp79.000, 6 bulan Rp399.000, 1 tahun Rp649.000.
   Harga/nama/durasi dapat diubah; paket yang sudah punya riwayat
   pembayaran hanya dapat **dinonaktifkan**, tidak dihapus.
   Batas isian: nama paket maksimal 128 karakter dan durasi
   maksimal 120 bulan — pelanggaran ditolak dengan pesan 422.
5. Sisanya di panel yang sama: **Perusahaan** (monitoring, suspend/
   aktifkan, perpanjang manual beralasan, dan **Atur Jangka
   Waktu** — tambah hari/bulan, KURANGI masa, atau tetapkan
   tanggal berakhir langsung dari halaman detail perusahaan;
   pengurangan yang membuat masa berakhir lampau meminta
   konfirmasi dan mengunci perusahaan seketika, dan menambah
   masa perusahaan yang ditangguhkan TIDAK mencabut
   penangguhannya), **Akun** (nonaktifkan akun bermasalah
   lintas perusahaan), **Pembayaran** (pendapatan platform),
   **Tiket Pengaduan** (antrean aduan Owner). Setiap pengaturan
   jangka waktu tercatat sebagai langganan jenis "Penyesuaian
   Master" dan muncul di log aktivitas perusahaan bersangkutan.

### 12.2 Alur Owner perusahaan

1. **Daftar** di `/daftar` (atau tombol Google): perusahaan +
   akun Owner dibuat sekaligus dan **trial 30 hari** langsung
   berjalan — tidak perlu kartu pembayaran.
2. **Pakai aplikasi** seperti biasa; Owner membuat akun tim lewat
   Organisasi & Unit dan mengatur hak akses lewat Pengaturan →
   Peran & Hak Akses (§10).
3. **Perpanjang** di menu **Langganan**: pilih paket → bayar lewat
   popup Midtrans Snap. Perpanjangan **menumpuk** dari tanggal
   berakhir yang berjalan (bukan dari tanggal bayar). Status resmi
   berubah begitu webhook Midtrans terkonfirmasi di server.
4. **Ada kendala?** Buat **Tiket Pengaduan** (menu Tiket) ke Master
   dan pantau status + persentase progres pengerjaannya di sana.

### 12.3 Perilaku kunci langganan (402)

| Keadaan | Yang tertutup | Yang tetap terbuka |
|---|---|---|
| **Kedaluwarsa** (trial/berbayar habis) | Seluruh data & fitur aplikasi | Profil (`/auth/me`), **Langganan** (untuk membayar), **Tiket** (untuk mengadu) |
| **Suspend oleh Master** | Seluruhnya, **termasuk halaman langganan & pembayaran** | Profil & **Tiket** saja — perusahaan harus mengadu ke Master untuk pulih |

Data tidak pernah dihapus oleh kunci langganan; begitu langganan
diperpanjang (oleh Owner lewat pembayaran, atau manual oleh
Master), akses pulih persis seperti sebelumnya.

### 12.4 Branding — tampilan per perusahaan & global Master

Setiap perusahaan dapat membuat tampilan aplikasinya terasa milik
sendiri: **judul aplikasi, warna primer & sekunder, logo, dan
favicon**. Tampilan itu muncul untuk siapa pun yang masuk memakai
akun perusahaan tersebut — bukan hanya Owner.

- **Owner mengatur branding perusahaannya** di menu **Pengaturan →
  kartu Branding Aplikasi**: isi judul (maks 60 karakter), pilih
  warna lewat pemilih warna atau ketik hex `#RRGGBB`, unggah logo
  (PNG/JPG/WebP/SVG, maks 1 MB) dan favicon (PNG/ICO, maks 256 KB).
  Pratinjau langsung menunjukkan hasil sebelum disimpan. Mengubah
  branding adalah hak pemegang izin ubah pengaturan (bawaan:
  Owner); peran lain melihatnya saja.
- **Master mengatur branding GLOBAL** di **Pengaturan Platform →
  kartu Branding Global** — judul, dua warna, logo & favicon
  bawaan platform, sekaligus tampilan halaman masuk & daftar.
- **Aturan warisan (yang terpenting):** nilai perusahaan selalu
  menang. Global Master hanya mengisi elemen yang BELUM diatur
  perusahaan — perusahaan yang sudah punya warna/judul/logo sendiri
  **tidak pernah tertimpa** oleh perubahan global. Bila perusahaan
  mengosongkan nilainya (tombol "Kembalikan ke Bawaan Platform"),
  ia kembali mewarisi global; bila global pun kosong, berlaku
  bawaan InvenTrack (judul "InvenTrack", oranye `#ea580c`, ungu
  `#7c3aed`).
- Halaman **masuk & daftar** memakai branding global saja, karena
  perusahaan pengguna memang belum diketahui sebelum ia masuk;
  sesudah masuk, branding perusahaannya yang mengambil alih.

## 13. Ronde UX — daftar terpaginasi, keadaan memuat & tampilan mobile

Sejak ronde UX (2026-11-04, PENJELASAN_KODE §32):

- **Daftar panjang terpaginasi 25 baris per halaman** dengan
  pemindah halaman "← Sebelumnya / Berikutnya →" dan keterangan
  "Halaman X dari Y • N data": inventaris, peminjaman, BAST,
  penerimaan gudang, migrasi, penghapusan, perawatan, opname,
  persetujuan, dan tabel pengguna di Organisasi. Daftar Dokumen
  memakai pemindah yang sama (disusun per halaman di perangkat).
  Di API, pagination bersifat *opt-in*: permintaan tanpa parameter
  `halaman`/`per_halaman` tetap menerima daftar utuh seperti
  sebelumnya (dipakai daftar pilihan/dropdown), permintaan dengan
  parameter menerima `{daftar, total, halaman, per_halaman}`.
- **Keadaan memuat seragam**: semua daftar menampilkan baris
  "Memuat…" selama data diambil — teks "Belum ada…" hanya muncul
  bila daftar memang kosong.
- **Pencarian tidak lagi menembak server per ketikan** (tunda
  300 ms) di inventaris dan daftar-daftar panel Master.
- **Tampilan HP lebih ringkas**: blok merek + menu + pengguna di
  atas halaman kini ±195px di lebar 390px (sebelumnya 316px);
  semua tabel dapat digeser horizontal di dalam kartunya
  (termasuk tabel tiket tenant & Master yang sebelumnya terpotong
  di HP).
- **Branding (terverifikasi ulang + 3 perbaikan)**: favicon
  perusahaan yang dihapus kini langsung kembali ke ikon bawaan
  tanpa muat ulang; ketikan judul/warna yang belum disimpan di
  kartu Branding Aplikasi tidak lagi terhapus saat mengunggah/
  menghapus logo atau favicon; judul global baru langsung tampil
  di shell Master sesudah disimpan (sebelumnya baru sesudah
  masuk ulang).
