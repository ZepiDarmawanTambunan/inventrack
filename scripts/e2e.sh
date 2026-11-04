#!/usr/bin/env bash
# =============================================================================
# InvenTrack — Skrip Regresi Gabungan E2E (Milestone 1–4, disatukan di M5)
# =============================================================================
# Menjalankan SELURUH skenario kunci terhadap database UJI (default
# inventrack_test) di MySQL lokal: reset skema ke versi terakhir → seed
# murni → nyalakan server uji di port sendiri → ~120 pemeriksaan HTTP →
# matikan server → database uji dikembalikan ke seed murni.
#
# Database inventrack_db (utama) TIDAK disentuh skrip ini.
#
# Cara menjalankan:
#   bash scripts/e2e.sh
# Timpa lewat environment bila perlu:
#   TEST_DSN="inventrack:inventrack@tcp(localhost:3306)/inventrack_test?parseTime=true"
#   TEST_PORT=18099
#   KEEP=1            # jangan reset ulang di akhir (untuk debug)
#
# Prasyarat: Go, curl, jq, python3, MySQL berjalan & DSN uji valid.
# Keluar dengan kode 1 bila ada pemeriksaan yang gagal.
# =============================================================================
set -u
cd "$(dirname "$0")/.."
ROOT="$(pwd)"
BACKEND="$ROOT/backend"

[ -d "$HOME/go-dist/bin" ] && export PATH="$HOME/go-dist/bin:$PATH"

TEST_DSN="${TEST_DSN:-inventrack:inventrack@tcp(localhost:3306)/inventrack_test?parseTime=true}"
TEST_PORT="${TEST_PORT:-18099}"
API="http://localhost:$TEST_PORT/api/v1"
JWT_SECRET_E2E="e2e-rahasia-uji-regrasi"
PASS_SEED="inventrack123"

TMP="$(mktemp -d)"
UPLOADS="$TMP/uploads"
mkdir -p "$UPLOADS"
PASS=0
FAIL=0
GAGAL_LIST=""

# ---------- utilitas pemeriksaan ----------
section() { echo; echo "== $* =="; }
ok()   { PASS=$((PASS+1)); echo "  [OK]   $1"; }
fail() { FAIL=$((FAIL+1)); GAGAL_LIST="$GAGAL_LIST
  - $1"; echo "  [FAIL] $1"; }
check_eq() { # deskripsi, diharapkan, aktual
  if [ "$2" = "$3" ]; then ok "$1"; else fail "$1 — diharapkan [$2], aktual [$3]"; fi
}
check_contains() { # deskripsi, teks, potongan
  case "$2" in *"$3"*) ok "$1";; *) fail "$1 — tidak memuat [$3]";; esac
}
check_not_contains() { # deskripsi, teks, potongan
  case "$2" in *"$3"*) fail "$1 — seharusnya TIDAK memuat [$3]";; *) ok "$1";; esac
}

BODY=""; CODE=""
req() { # method path token [json]
  local method="$1" path="$2" token="${3:-}" data="${4:-}"
  local args=(-s -w '\n%{http_code}' -X "$method" "$API$path")
  [ -n "$token" ] && args+=(-H "Authorization: Bearer $token")
  [ -n "$data" ] && args+=(-H "Content-Type: application/json" -d "$data")
  local out
  out="$(curl "${args[@]}")"
  CODE="$(printf '%s' "$out" | tail -n 1)"
  BODY="$(printf '%s' "$out" | sed '$d')"
}
jqget() { printf '%s' "$BODY" | jq -r "$1" 2>/dev/null; }

login() { # email -> token (kosong bila gagal)
  req POST /auth/login "" "{\"email\":\"$1\",\"kata_sandi\":\"$PASS_SEED\"}"
  jqget '.data.token // empty'
}

upload() { # token ref_tipe ref_id jenis kode_aset berkas
  local token="$1" rt="$2" rid="$3" jenis="$4" kode="$5" file="$6"
  local out
  out="$(curl -s -w '\n%{http_code}' -X POST "$API/evidence" \
    -H "Authorization: Bearer $token" \
    -F "berkas=@$file" -F "ref_tipe=$rt" -F "ref_id=$rid" \
    -F "jenis=$jenis" -F "kode_aset=$kode")"
  CODE="$(printf '%s' "$out" | tail -n 1)"
  BODY="$(printf '%s' "$out" | sed '$d')"
}

# ---------- persiapan: build, reset DB uji, nyalakan server ----------
echo "Membangun biner backend…"
(cd "$BACKEND" && go build -o "$TMP/api" ./cmd/server && \
  go build -o "$TMP/migrate" ./cmd/migrate && \
  go build -o "$TMP/seed" ./cmd/seed) || { echo "BUILD GAGAL"; exit 1; }

export DB_DRIVER=mysql DB_DSN="$TEST_DSN"
schema_version() { "$TMP/migrate" version 2>/dev/null | grep -o 'versi skema: [0-9]*' | grep -o '[0-9]*$'; }
# Pemulihan skema "dirty" (ronde review 2026-10-30): sebuah migrasi
# yang terputus di tengah (mis. DDL kehabisan waktu kunci saat mesin
# sedang terbebani) menandai schema_migrations dirty, dan alat
# migrate menolak SEMUA perintah sesudahnya — siklus down/up biasa
# tidak akan pernah pulih sendiri dan seluruh run gagal total.
# Satu-satunya jalan bersih tanpa 'force': kosongkan seluruh tabel
# database UJI (kredensial & nama DB sama dengan DSN uji bawaan),
# lalu migrasi naik dari nol.
pulihkan_skema_kotor() {
  local mb="$HOME/mysql/bin/mysql"
  [ -x "$mb" ] || mb="$(command -v mysql || true)"
  [ -n "$mb" ] || return 0
  local tbls
  tbls="$("$mb" -h127.0.0.1 -uinventrack -pinventrack inventrack_test -N -e \
    "SELECT CONCAT('DROP TABLE IF EXISTS \`', table_name, '\`;') FROM information_schema.tables WHERE table_schema = 'inventrack_test'" 2>/dev/null)"
  [ -z "$tbls" ] && return 0
  { echo "SET FOREIGN_KEY_CHECKS=0;"; printf '%s\n' "$tbls"; echo "SET FOREIGN_KEY_CHECKS=1;"; } | \
    "$mb" -h127.0.0.1 -uinventrack -pinventrack inventrack_test >/dev/null 2>&1
}
reset_db() {
  local i v
  for i in 1 2 3 4 5 6 7 8 9 10 11 12; do
    v="$(schema_version)"
    [ "$v" = "0" ] && break
    "$TMP/migrate" down >/dev/null 2>&1
  done
  "$TMP/migrate" up >/dev/null 2>&1
  if "$TMP/migrate" version 2>/dev/null | grep -q "dirty: true"; then
    echo "Skema uji dirty — memulihkan dengan mengosongkan database uji…"
    pulihkan_skema_kotor
    "$TMP/migrate" up >/dev/null 2>&1
  fi
  "$TMP/seed" >/dev/null 2>&1
}

echo "Reset database uji ke seed murni…"
reset_db
check_eq "skema database uji di versi terakhir (11)" "11" "$(schema_version)"

PORT="$TEST_PORT" JWT_SECRET="$JWT_SECRET_E2E" UPLOAD_DIR="$UPLOADS" \
  CORS_ORIGIN="http://localhost:3000" SEED=false \
  PLATFORM_SECRET_KEY="e2e-kunci-platform-uji" \
  "$TMP/api" >"$TMP/server.log" 2>&1 &
SRVPID=$!
cleanup() {
  kill "$SRVPID" 2>/dev/null
  if [ "${KEEP:-0}" = "1" ]; then
    echo "KEEP=1: folder sementara dipertahankan di $TMP (DB uji TIDAK direset)."
    return
  fi
  echo "Mengembalikan database uji ke seed murni…"
  reset_db
  rm -rf "$TMP"
}
trap cleanup EXIT

for i in $(seq 1 60); do
  curl -s "$API/health" >/dev/null 2>&1 && break
  sleep 0.3
done
echo "Server uji berjalan di port $TEST_PORT (folder sementara: $TMP)"

# Berkas contoh untuk unggahan bukti.
# Berkas bukti contoh harus BERISI format yang sah (header JPEG/PDF asli):
# sejak perbaikan Fase B, server memeriksa isi berkas (magic bytes) —
# berkas teks yang diganti nama memang ditolak.
printf '\xff\xd8\xff\xe0\x00\x10JFIF\x00\x01\x01\x00\x00\x01\x00\x01\x00\x00' > "$TMP/foto.jpg"
head -c 512 /dev/zero >> "$TMP/foto.jpg"
printf '%%PDF-1.4 dokumen-contoh\n' > "$TMP/dok.pdf"
head -c 256 /dev/zero >> "$TMP/dok.pdf"
printf 'teks-biasa' > "$TMP/berkas.txt"
dd if=/dev/zero of="$TMP/besar.jpg" bs=1M count=11 2>/dev/null

# =============================================================================
section "S1 — Keamanan dasar & autentikasi (M5-d)"
# =============================================================================
for p in /items /goods-receipts /approvals /opname /reports/kib /master /users; do
  req GET "$p" ""
  check_eq "tanpa token: GET $p → 401" "401" "$CODE"
done
req POST /auth/login "" '{"email":"bagas@inventrack.local","kata_sandi":"salah-total"}'
check_eq "login kata sandi salah → 401" "401" "$CODE"

SA="$(login superadmin@inventrack.local)"
BAGAS="$(login bagas@inventrack.local)"
DEWI="$(login dewi@inventrack.local)"
ANDI="$(login andi@inventrack.local)"
SARI="$(login sari@inventrack.local)"
RIZKY="$(login rizky@inventrack.local)"
if [ -n "$SA" ] && [ -n "$BAGAS" ] && [ -n "$DEWI" ] && [ -n "$ANDI" ] && [ -n "$SARI" ] && [ -n "$RIZKY" ]; then
  ok "enam akun seed (semua peran) berhasil login"
else
  fail "enam akun seed (semua peran) berhasil login"
fi

req GET /auth/me "$BAGAS"
check_eq "/auth/me mengembalikan profil Bagas" "bagas@inventrack.local" "$(jqget '.data.email')"

RUSAK="${BAGAS%????}XXXX"
req GET /items "$RUSAK"
check_eq "token dirusak (tanda tangan salah) → 401" "401" "$CODE"

EXPIRED="$(python3 - "$JWT_SECRET_E2E" <<'PY'
import sys, json, base64, hmac, hashlib, time
secret = sys.argv[1].encode()
def b64(b): return base64.urlsafe_b64encode(b).rstrip(b'=').decode()
h = b64(json.dumps({"alg":"HS256","typ":"JWT"}).encode())
now = int(time.time())
p = b64(json.dumps({"sub":2,"name":"Uji","email":"bagas@inventrack.local",
  "role":"Admin Inventaris","exp":now-3600,"iat":now-7200}).encode())
s = b64(hmac.new(secret, f"{h}.{p}".encode(), hashlib.sha256).digest())
print(f"{h}.{p}.{s}")
PY
)"
req GET /items "$EXPIRED"
check_eq "token kedaluwarsa (tanda tangan sah, exp lewat) → 401" "401" "$CODE"

HDR="$(curl -s -D - -o /dev/null -H 'Origin: http://localhost:3000' "$API/health")"
check_contains "CORS: origin terkonfigurasi diizinkan" "$HDR" "Access-Control-Allow-Origin: http://localhost:3000"
HDR2="$(curl -s -D - -o /dev/null -H 'Origin: https://jahat.example' "$API/health")"
check_not_contains "CORS: origin asing tidak dipantulkan" "$HDR2" "Access-Control-Allow-Origin: https://jahat.example"

# =============================================================================
section "S2 — Kanonik M1: inventaris, dashboard, cakupan unit"
# =============================================================================
req GET /items "$BAGAS"
check_eq "daftar inventaris = 16 aset kanonik" "16" "$(jqget '.data | length')"
req GET /dashboard "$BAGAS"
check_eq "dashboard total_aset = 16" "16" "$(jqget '.data.total_aset')"
check_eq "dashboard total nilai perolehan kanonik" "258950000" "$(jqget '.data.total_nilai_perolehan')"
check_eq "dashboard total nilai buku kanonik" "115343750" "$(jqget '.data.total_nilai_buku')"
req GET /items "$SARI"
check_eq "Admin Unit (Sari) hanya melihat 5 barang unitnya" "5" "$(jqget '.data | length')"
req GET /items/1 "$SARI"
check_eq "Admin Unit membuka barang unit lain → 403" "403" "$CODE"
req GET /items "$RIZKY"
check_eq "Pegawai (Rizky) hanya melihat 1 barang unitnya" "1" "$(jqget '.data | length')"
req POST /items "$ANDI" '{"nama":"X"}'
check_eq "Auditor menulis inventaris → 403 (read-only)" "403" "$CODE"
req POST /items "$RIZKY" '{"nama":"X"}'
check_eq "Pegawai menulis inventaris → 403" "403" "$CODE"

ITEM_BARU='{"nama":"Scanner Barcode Uji","kategori":"Elektronik & IT","merk":"UjiScan","lokasi_kode":"gudang-pusat","penanggung_jawab":"Bagas Saputra","kondisi":"Baik","nilai_perolehan":2500000,"tahun_perolehan":2026,"sumber_perolehan":"Pembelian 2026","nomor_seri":"SN-UJI-001","keadaan_seri":"ya","foto_keseluruhan":true,"foto_nameplate":false,"status_faktur":"kemudian"}'
req POST /items "$BAGAS" "$ITEM_BARU"
check_eq "tambah barang bernomor seri tanpa foto nameplate → 422 (gerbang bukti)" "422" "$CODE"
req POST /items "$BAGAS" "$(printf '%s' "$ITEM_BARU" | jq -c '.foto_nameplate = true')"
check_eq "tambah barang lengkap → 201" "201" "$CODE"
check_eq "kode otomatis barang baru INV-ELK-0017" "INV-ELK-0017" "$(jqget '.data.kode')"
check_eq "status awal Menunggu Pelabelan" "Menunggu Pelabelan" "$(jqget '.data.status')"

# --- Perbaikan M5 (a): field tak terkirim tidak dianggap berubah ---
req GET /items/17 "$BAGAS"
PAYLOAD_EDIT="$(printf '%s' "$BODY" | jq -c '.data | {nama:"Scanner Barcode Uji (Revisi)", kategori, merk, lokasi_kode, penanggung_jawab, kondisi, nilai_perolehan, tahun_perolehan, sumber_perolehan, nomor_seri, keadaan_seri, foto_keseluruhan, foto_nameplate, status_faktur}')"
req PUT /items/17 "$BAGAS" "$PAYLOAD_EDIT"
check_eq "edit tanpa alasan → 422" "422" "$CODE"
req PUT /items/17 "$BAGAS" "$(printf '%s' "$PAYLOAD_EDIT" | jq -c '. + {alasan:"Koreksi nama uji regresi"}')"
check_eq "edit beralasan TANPA field status → 200" "200" "$CODE"
req GET "/logs?limit=50" "$BAGAS"
LOG_EDIT="$(printf '%s' "$BODY" | jq -r '[.data[] | select(.entitas_id=="INV-ELK-0017" and .aksi=="UPDATE")][0].perubahan // ""')"
check_contains "log UPDATE memuat perubahan nama" "$LOG_EDIT" "nama:"
check_not_contains "PERBAIKAN (a): log tidak memuat baris hantu status → (kosong)" "$LOG_EDIT" "(kosong)"
check_not_contains "PERBAIKAN (a): status tak terkirim tidak tercatat berubah" "$LOG_EDIT" "status:"
req PUT /items/17 "$BAGAS" "$(printf '%s' "$PAYLOAD_EDIT" | jq -c '. + {alasan:"Ubah status eksplisit", status:"Disimpan"}')"
check_eq "edit dengan status eksplisit → 200" "200" "$CODE"
req GET "/logs?limit=50" "$BAGAS"
LOG_EDIT2="$(printf '%s' "$BODY" | jq -r '[.data[] | select(.entitas_id=="INV-ELK-0017" and .aksi=="UPDATE")][0].perubahan // ""')"
check_contains "status yang DIKIRIM eksplisit tetap tercatat di log" "$LOG_EDIT2" "status: Menunggu Pelabelan → Disimpan"

# =============================================================================
section "S3 — Keamanan unggahan bukti (M5-d)"
# =============================================================================
upload "$BAGAS" items INV-ELK-0017 foto_master INV-ELK-0017 "$TMP/berkas.txt"
check_eq "unggah tipe berkas tidak didukung (.txt) → 422" "422" "$CODE"
upload "$BAGAS" items INV-ELK-0017 foto_master INV-ELK-0017 "$TMP/besar.jpg"
check_eq "unggah foto 11 MB (di atas batas 10 MB) → 422" "422" "$CODE"
upload "$BAGAS" items INV-ELK-0017 foto_master INV-ELK-0017 "$TMP/foto.jpg"
check_eq "unggah foto sah → 201" "201" "$CODE"

# =============================================================================
section "S4 — Penerimaan barang masuk & draf registrasi (M2)"
# =============================================================================
GR_HP='{"no_po":"PO-E2E-000","pengirim":"PT Uji","nama_barang":"Kertas A4 80 gsm","kategori":"ATK & Habis Pakai","jenis":"habis_pakai","kode_stok":"HP-ATK-001","gudang_kode":"gudang-pusat","jumlah_dipesan":10,"jumlah_diterima":6,"jumlah_ditolak":1,"catatan":"uji"}'
req POST /goods-receipts "$BAGAS" "$GR_HP"
check_eq "penerimaan tanpa bukti terunggah → 422" "422" "$CODE"
upload "$BAGAS" goods_receipts PO-E2E-001 foto_penerimaan "" "$TMP/foto.jpg" >/dev/null
upload "$BAGAS" goods_receipts PO-E2E-001 surat_jalan "" "$TMP/dok.pdf" >/dev/null
upload "$BAGAS" goods_receipts PO-E2E-001 foto_kerusakan "" "$TMP/foto.jpg" >/dev/null
req POST /goods-receipts "$BAGAS" "${GR_HP/PO-E2E-000/PO-E2E-001}"
check_eq "penerimaan habis pakai sebagian → 201" "201" "$CODE"
check_eq "status PO Belum Tuntas (diterima 6 + ditolak 1 dari 10)" "Belum Tuntas" "$(jqget '.data.status_po')"
check_eq "sisa menyusul = 3" "3" "$(jqget '.data.jumlah_sisa')"
req GET /stocks "$BAGAS"
check_eq "stok Kertas A4 naik tepat +6 (42 → 48)" "48" "$(jqget '.data[] | select(.kode=="HP-ATK-001") | .jumlah')"

upload "$BAGAS" goods_receipts PO-E2E-002 foto_penerimaan "" "$TMP/foto.jpg" >/dev/null
upload "$BAGAS" goods_receipts PO-E2E-002 surat_jalan "" "$TMP/dok.pdf" >/dev/null
GR_ASET='{"no_po":"PO-E2E-002","pengirim":"CV Uji","nama_barang":"Mesin Scanner Uji","kategori":"Elektronik & IT","jenis":"aset_baru","gudang_kode":"gudang-pusat","jumlah_dipesan":1,"jumlah_diterima":1,"jumlah_ditolak":0,"catatan":"uji"}'
req POST /goods-receipts "$BAGAS" "$GR_ASET"
check_eq "penerimaan aset baru → 201 (draf registrasi)" "201" "$CODE"
GR2_ID="$(jqget '.data.id')"
GR2_NO="$(jqget '.data.no_gr')"
REG='{"nama":"Mesin Scanner Uji","kategori":"Elektronik & IT","merk":"UjiScan","lokasi_kode":"gudang-pusat","penanggung_jawab":"Bagas Saputra","kondisi":"Baik","nilai_perolehan":3200000,"tahun_perolehan":2026,"sumber_perolehan":"CV Uji (PO-E2E-002)","nomor_seri":"SN-UJI-002","keadaan_seri":"ya","foto_keseluruhan":true,"foto_nameplate":true,"status_faktur":"kemudian"}'
req POST "/goods-receipts/$GR2_ID/register" "$BAGAS" "$REG"
check_eq "lanjutkan draf registrasi → 201" "201" "$CODE"
check_eq "aset hasil draf berkode INV-ELK-0018" "INV-ELK-0018" "$(jqget '.data.kode')"
check_eq "nomor GR tersimpan sebagai gr_ref (benang merah)" "$GR2_NO" "$(jqget '.data.gr_ref')"

# =============================================================================
section "S5 — Pelabelan & verifikasi (M2)"
# =============================================================================
req POST /items/13/label/verify "$BAGAS" '{}'
check_eq "verifikasi label tanpa foto label → 422" "422" "$CODE"
req POST /items/13/label/temp "$BAGAS" '{"catatan":"printer rusak — label tulis tangan"}'
check_eq "label sementara tulis tangan → 200" "200" "$CODE"
check_eq "penanda label_sementara aktif" "true" "$(jqget '.data.label_sementara')"
upload "$BAGAS" items INV-ELK-0013 foto_label INV-ELK-0013 "$TMP/foto.jpg" >/dev/null
req POST /items/13/label/verify "$BAGAS" '{}'
check_eq "verifikasi foto label tertempel → 200" "200" "$CODE"
check_eq "status menjadi Siap Digunakan" "Siap Digunakan" "$(jqget '.data.status')"

# =============================================================================
section "S6 — Serah terima / BAST (M2)"
# =============================================================================
req POST /basts "$BAGAS" '{"item_id":18,"jenis":"penyerahan","dari":"Bagas Saputra","kepada":"Petugas Uji","tanggal":"2026-10-24","catatan":"uji"}'
check_eq "BAST tanpa foto kondisi & seri → 422" "422" "$CODE"
upload "$BAGAS" items INV-ELK-0013 foto_kondisi_bast INV-ELK-0013 "$TMP/foto.jpg" >/dev/null
upload "$BAGAS" items INV-ELK-0013 foto_seri_bast INV-ELK-0013 "$TMP/foto.jpg" >/dev/null
req POST /basts "$BAGAS" '{"item_id":13,"jenis":"penyerahan","dari":"Bagas Saputra","kepada":"Petugas Uji","tanggal":"2026-10-24","catatan":"uji regresi"}'
check_eq "BAST dengan bukti lengkap → 201" "201" "$CODE"
BAST_ID="$(jqget '.data.id')"
BAST_NO="$(jqget '.data.no_bast')"
case "$BAST_NO" in BAST-*) ok "nomor BAST otomatis terbit ($BAST_NO)";; *) fail "nomor BAST otomatis terbit — aktual [$BAST_NO]";; esac
req GET "/basts/$BAST_ID/print" "$BAGAS"
check_contains "halaman cetak BAST memuat nomornya" "$BODY" "$BAST_NO"

# =============================================================================
section "S7 — Manajemen pengguna & Owner kedua (M4)"
# =============================================================================
req POST /users "$BAGAS" '{"nama":"X","email":"x@inventrack.local","kata_sandi":"inventrack123","peran":"Pegawai"}'
check_eq "membuat pengguna oleh non-Owner → 403" "403" "$CODE"
req POST /users "$SA" '{"nama":"Owner Kedua","email":"sa2@inventrack.local","kata_sandi":"inventrack123","peran":"Owner"}'
check_eq "Owner membuat Owner kedua → 201" "201" "$CODE"
check_eq "PERBAIKAN (c): POST /users memakai 201" "201" "$CODE"
SA2="$(login sa2@inventrack.local)"
req GET /users "$SA2"
check_eq "Owner kedua bisa login & membaca pengguna" "200" "$CODE"
req POST /users "$SA" '{"nama":"Pegawai Sementara","email":"sementara@inventrack.local","kata_sandi":"inventrack123","peran":"Pegawai","unit_id":5}'
TEMP_UID="$(jqget '.data.id')"
req PUT "/users/$TEMP_UID" "$SA" '{"nama":"Pegawai Sementara","peran":"Pegawai","unit_id":5,"aktif":false}'
check_eq "PERBAIKAN (c): PUT /users memakai 200" "200" "$CODE"
req POST /auth/login "" '{"email":"sementara@inventrack.local","kata_sandi":"inventrack123"}'
check_eq "akun dinonaktifkan → login ditolak 401" "401" "$CODE"

# =============================================================================
section "S8 — Peminjaman penuh lewat mesin persetujuan (M2+M3)"
# =============================================================================
req POST /loans "$RIZKY" '{"item_id":10,"peminjam":"Rizky Pratama","unit_peminjam":"Operasional","tanggal_kembali":"2026-10-20","keperluan":"Uji regresi gabungan"}'
check_eq "Pegawai mengajukan peminjaman → 201" "201" "$CODE"
LOAN_ID="$(jqget '.data.id')"
check_eq "status awal Menunggu Persetujuan" "Menunggu Persetujuan" "$(jqget '.data.status')"
check_eq "pengajuan generik terbit (pengajuan_id ada)" "true" "$(jqget '.data.pengajuan_id != null')"
req POST "/loans/$LOAN_ID/checkout" "$BAGAS" '{}'
check_eq "checkout sebelum disetujui → 422" "422" "$CODE"
req POST "/loans/$LOAN_ID/approve" "$DEWI" '{"setuju":true,"catatan":"silakan"}'
check_eq "Pimpinan menyetujui → 200, status Disetujui" "Disetujui" "$(jqget '.data.status')"
req POST "/loans/$LOAN_ID/checkout" "$BAGAS" '{}'
check_eq "checkout tanpa foto keluar → 422" "422" "$CODE"
upload "$BAGAS" items INV-ELK-0010 foto_keluar INV-ELK-0010 "$TMP/foto.jpg" >/dev/null
req POST "/loans/$LOAN_ID/checkout" "$BAGAS" '{}'
check_eq "checkout dengan foto keluar → 200 Dipinjam" "Dipinjam" "$(jqget '.data.status')"
check_eq "BAST peminjaman terbit otomatis" "true" "$(jqget '.data.no_bast != null and .data.no_bast != ""')"
req GET /items/10 "$BAGAS"
check_eq "status barang menjadi Dipinjam" "Dipinjam" "$(jqget '.data.status')"
req POST "/loans/$LOAN_ID/return" "$BAGAS" '{}'
check_eq "pengembalian tanpa foto masuk → 422" "422" "$CODE"
upload "$BAGAS" items INV-ELK-0010 foto_masuk INV-ELK-0010 "$TMP/foto.jpg" >/dev/null
req POST "/loans/$LOAN_ID/return" "$BAGAS" '{}'
check_eq "pengembalian dengan foto masuk → 200 Kembali" "Kembali" "$(jqget '.data.status')"
HARI_TELAT="$(jqget '.data.hari_terlambat')"
if [ "${HARI_TELAT:-0}" -ge 1 ] 2>/dev/null; then ok "keterlambatan terhitung ($HARI_TELAT hari)"; else fail "keterlambatan terhitung — aktual [$HARI_TELAT]"; fi
req GET /items/10 "$BAGAS"
check_eq "status barang kembali Tersedia" "Tersedia" "$(jqget '.data.status')"
req GET "/loans/$LOAN_ID" "$BAGAS"
check_eq "detail peminjaman memuat bukti keluar & masuk (banding sebelum/sesudah)" "true" "$(jqget '.data.foto_keluar.jenis == "foto_keluar" and .data.foto_masuk.jenis == "foto_masuk"')"

# =============================================================================
section "S9 — Mutasi bergerbang persetujuan (M3)"
# =============================================================================
req POST /mutations "$BAGAS" '{"judul":"Mutasi uji regresi","lokasi_tujuan_kode":"r-keuangan","jadwal":"2026-10-25","item_ids":[11],"catatan":"uji"}'
check_eq "membuat batch mutasi → 201" "201" "$CODE"
MUT_ID="$(jqget '.data.id')"
MUT_NO="$(jqget '.data.no_mutasi')"
MUT_APR="$(jqget '.data.pengajuan_id')"
req POST "/mutations/$MUT_ID/execute" "$BAGAS" '{}'
check_eq "eksekusi sebelum persetujuan → 422" "422" "$CODE"
req POST "/approvals/$MUT_APR/decide" "$DEWI" '{"setuju":true,"catatan":"ok"}'
check_eq "mutasi nilai buku < Rp25 jt cukup 1 jenjang → Disetujui" "Disetujui" "$(jqget '.data.status')"
req POST "/mutations/$MUT_ID/execute" "$BAGAS" '{}'
check_eq "eksekusi tanpa foto verifikasi penempatan → 422" "422" "$CODE"
upload "$BAGAS" mutations "$MUT_NO" foto_verifikasi_mutasi INV-ELK-0011 "$TMP/foto.jpg" >/dev/null
req POST "/mutations/$MUT_ID/execute" "$BAGAS" '{}'
check_eq "eksekusi dengan foto verifikasi → 200" "200" "$CODE"
req GET /items/11 "$BAGAS"
check_eq "lokasi barang berpindah ke r-keuangan" "r-keuangan" "$(jqget '.data.lokasi_kode')"
req GET "/mutations/$MUT_ID/print" "$BAGAS"
check_contains "cetak BA Mutasi memuat nomor BAM" "$BODY" "BAM-"

# =============================================================================
section "S10 — Penghapusan dua jenjang + pemisahan tugas (M3)"
# =============================================================================
req GET /dashboard "$BAGAS"
DASH_SEBELUM="$(jqget '.data.total_aset')"
upload "$SA" items INV-ELK-0018 foto_kondisi_terakhir INV-ELK-0018 "$TMP/foto.jpg" >/dev/null
req POST /disposals "$SA" '{"item_id":18,"alasan":"Usang","keterangan":"usulan milik Owner sendiri"}'
check_eq "Owner mengusulkan penghapusan → 201" "201" "$CODE"
DSP_SA_APR="$(jqget '.data.pengajuan_id')"
req POST "/approvals/$DSP_SA_APR/decide" "$SA" '{"setuju":true,"catatan":"setuju"}'
check_eq "PEMISAHAN TUGAS: pengusul memutuskan usulannya sendiri → 403" "403" "$CODE"

upload "$BAGAS" items INV-FUR-0012 foto_kondisi_terakhir INV-FUR-0012 "$TMP/foto.jpg" >/dev/null
req POST /disposals "$BAGAS" '{"item_id":12,"alasan":"Rusak Berat","keterangan":"hidrolik jebol — uji regresi"}'
check_eq "mengusulkan penghapusan (foto kondisi terakhir ada) → 201" "201" "$CODE"
DSP_ID="$(jqget '.data.id')"
DSP_NO="$(jqget '.data.no_usulan')"
DSP_APR="$(jqget '.data.pengajuan_id')"
req POST "/approvals/$DSP_APR/decide" "$DEWI" '{"setuju":true,"catatan":"jenjang 1 ok"}'
check_eq "jenjang 1 (Pimpinan) selesai, status masih Menunggu" "Menunggu" "$(jqget '.data.status')"
req GET /items/12 "$BAGAS"
check_eq "barang belum berubah sebelum jenjang akhir" "Disimpan" "$(jqget '.data.status')"
req POST "/approvals/$DSP_APR/decide" "$SA2" '{"setuju":true,"catatan":"final"}'
check_eq "jenjang akhir tanpa foto pemusnahan (Rusak Berat) → 422" "422" "$CODE"
upload "$BAGAS" disposals "$DSP_NO" foto_pemusnahan INV-FUR-0012 "$TMP/foto.jpg" >/dev/null
req POST "/approvals/$DSP_APR/decide" "$SA2" '{"setuju":true,"catatan":"final — difinalkan Owner kedua"}'
check_eq "jenjang akhir oleh Owner KEDUA → Disetujui" "Disetujui" "$(jqget '.data.status')"
req GET "/disposals" "$BAGAS"
DSP_BA="$(printf '%s' "$BODY" | jq -r --argjson id "$DSP_ID" '.data[] | select(.id==$id) | .no_ba_penghapusan // ""')"
case "$DSP_BA" in BAH-*) ok "Berita Acara Penghapusan terbit ($DSP_BA)";; *) fail "Berita Acara Penghapusan terbit — aktual [$DSP_BA]";; esac
req GET /items/12 "$BAGAS"
check_eq "status barang menjadi Dihapuskan" "Dihapuskan" "$(jqget '.data.status')"
req GET /dashboard "$BAGAS"
check_eq "dashboard total aset turun tepat 1 setelah penghapusan" "$((DASH_SEBELUM-1))" "$(jqget '.data.total_aset')"

# =============================================================================
section "S11 — Perawatan/servis & garansi (M3)"
# =============================================================================
req POST /maintenance "$BAGAS" '{"item_id":7,"jenis":"servis_berkala","vendor_id":1,"deskripsi":"servis uji","jadwal":"2026-10-24"}'
check_eq "buka tiket tanpa foto sebelum → 422" "422" "$CODE"
upload "$BAGAS" items INV-ELK-0007 foto_sebelum INV-ELK-0007 "$TMP/foto.jpg" >/dev/null
req POST /maintenance "$BAGAS" '{"item_id":7,"jenis":"servis_berkala","vendor_id":1,"deskripsi":"servis uji","jadwal":"2026-10-24"}'
check_eq "buka tiket dengan foto sebelum → 201" "201" "$CODE"
TKT_ID="$(jqget '.data.id')"
TKT_NO="$(jqget '.data.no_tiket')"
req GET /items/7 "$BAGAS"
check_eq "status barang Dalam Perbaikan selama tiket aktif" "Dalam Perbaikan" "$(jqget '.data.status')"
req POST "/maintenance/$TKT_ID/close" "$BAGAS" '{"biaya":350000}'
check_eq "tutup tiket tanpa foto sesudah → 422" "422" "$CODE"
upload "$BAGAS" maintenance "$TKT_NO" foto_sesudah INV-ELK-0007 "$TMP/foto.jpg" >/dev/null
upload "$BAGAS" maintenance "$TKT_NO" invoice_vendor INV-ELK-0007 "$TMP/dok.pdf" >/dev/null
req POST "/maintenance/$TKT_ID/close" "$BAGAS" '{"biaya":350000}'
check_eq "tutup tiket lengkap → 200, biaya tercatat" "350000" "$(jqget '.data.biaya')"
req GET /items/7 "$BAGAS"
check_eq "status barang pulih persis seperti semula (Digunakan)" "Digunakan" "$(jqget '.data.status')"
upload "$BAGAS" items INV-FUR-0005 foto_sebelum INV-FUR-0005 "$TMP/foto.jpg" >/dev/null
req POST /maintenance "$BAGAS" '{"item_id":5,"jenis":"kalibrasi","vendor_id":5,"deskripsi":"kalibrasi uji","jadwal":"2026-10-24"}'
KTKT_ID="$(jqget '.data.id')"
KTKT_NO="$(jqget '.data.no_tiket')"
upload "$BAGAS" maintenance "$KTKT_NO" foto_sesudah INV-FUR-0005 "$TMP/foto.jpg" >/dev/null
upload "$BAGAS" maintenance "$KTKT_NO" invoice_vendor INV-FUR-0005 "$TMP/dok.pdf" >/dev/null
req POST "/maintenance/$KTKT_ID/close" "$BAGAS" '{"biaya":150000}'
check_eq "tutup kalibrasi tanpa sertifikat kalibrasi → 422" "422" "$CODE"
upload "$BAGAS" maintenance "$KTKT_NO" sertifikat_kalibrasi INV-FUR-0005 "$TMP/dok.pdf" >/dev/null
req POST "/maintenance/$KTKT_ID/close" "$BAGAS" '{"biaya":150000}'
check_eq "tutup kalibrasi dengan sertifikat → 200 Selesai" "Selesai" "$(jqget '.data.status')"
req GET /maintenance/warranty "$BAGAS"
check_eq "pengingat garansi menjawab 200" "200" "$CODE"
if [ "$(jqget '.data | length')" -ge 1 ] 2>/dev/null; then ok "daftar garansi habis/mendekati terisi dari seed"; else fail "daftar garansi habis/mendekati terisi dari seed"; fi
req GET /maintenance/costs "$BAGAS"
check_contains "ringkasan biaya memuat biaya tiket uji Rp350.000" "$BODY" "350000"

# =============================================================================
section "S12 — Stock opname & tindak lanjut selisih (M4)"
# =============================================================================
req POST /opname "$ANDI" '{"judul":"Opname R. Rapat — uji regresi","cakupan_tipe":"lokasi","cakupan_lokasi_kode":"r-rapat","tanggal":"2026-10-24"}'
check_eq "Auditor membuat sesi opname → 201" "201" "$CODE"
OPN_ID="$(jqget '.data.id')"
OPN_NO="$(jqget '.data.no_opname')"
check_eq "daftar periksa = 4 barang R. Rapat" "4" "$(jqget '.data.daftar_periksa | length')"
req POST "/opname/$OPN_ID/finalize" "$ANDI" '{}'
check_eq "finalisasi sebelum semua diperiksa → 422" "422" "$CODE"
req POST "/opname/$OPN_ID/mark" "$ANDI" '{"item_id":14,"hasil":"Tidak Ditemukan","catatan":"tidak ada di tempat"}'
check_eq "klaim tidak ditemukan tanpa foto lokasi kosong → 422" "422" "$CODE"
upload "$ANDI" opname "$OPN_NO" foto_lokasi_kosong INV-ELK-0014 "$TMP/foto.jpg"
check_eq "Auditor boleh mengunggah bukti KHUSUS opname → 201" "201" "$CODE"
req POST "/opname/$OPN_ID/mark" "$ANDI" '{"item_id":14,"hasil":"Tidak Ditemukan","catatan":"tidak ada di tempat"}'
check_eq "tandai tidak ditemukan dengan bukti → 200" "200" "$CODE"
req POST "/opname/$OPN_ID/mark" "$ANDI" '{"item_id":3,"hasil":"Selisih Kondisi","kondisi_ditemukan":"Rusak Berat","catatan":"lensa pecah"}'
check_eq "tandai selisih kondisi → 200" "200" "$CODE"
req GET /items/3 "$BAGAS"
check_eq "kondisi barang diperbarui dari temuan fisik" "Rusak Berat" "$(jqget '.data.kondisi')"
req POST "/opname/$OPN_ID/mark" "$ANDI" '{"item_id":6,"hasil":"Ditemukan"}'
check_eq "tandai ditemukan (barang 6) → 200" "200" "$CODE"
req POST "/opname/$OPN_ID/mark" "$ANDI" '{"item_id":9,"hasil":"Ditemukan"}'
check_eq "tandai ditemukan (barang 9) → 200" "200" "$CODE"
req POST "/opname/$OPN_ID/finalize" "$BAGAS" '{}'
check_eq "finalisasi oleh petugas LAIN (draf lintas shift) → 200" "200" "$CODE"
OPN_BA="$(jqget '.data.no_ba_opname')"
case "$OPN_BA" in BAO-*) ok "Berita Acara Opname terbit ($OPN_BA)";; *) fail "Berita Acara Opname terbit — aktual [$OPN_BA]";; esac
req GET /disposals "$BAGAS"
check_eq "tindak lanjut = 2 usulan penghapusan lewat mesin persetujuan" "2" "$(jqget '[.data[] | select(.kode_barang=="INV-ELK-0014" or .kode_barang=="INV-ELK-0003")] | length')"
req GET "/opname/$OPN_ID/print" "$BAGAS"
check_contains "cetak BA Opname memuat nomornya" "$BODY" "$OPN_BA"

# =============================================================================
section "S13 — Laporan resmi (M4)"
# =============================================================================
req GET /dashboard "$BAGAS"
DASH_KINI="$(jqget '.data.total_nilai_perolehan')"
req GET /reports/kib "$BAGAS"
check_eq "total KIB identik dengan agregat dashboard" "$DASH_KINI" "$(jqget '.data.total_nilai_perolehan')"
req GET /reports/dbr "$BAGAS"
check_eq "DBR R. Rapat memuat 4 barang + penanggung jawab" "4" "$(jqget '.data[] | select(.lokasi.kode=="r-rapat") | .jumlah_barang')"
req GET /reports/penyusutan "$BAGAS"
check_eq "laporan penyusutan menjawab 200" "200" "$CODE"
check_contains "penyusutan memuat rincian INV-ELK-0001" "$BODY" "INV-ELK-0001"
req GET "/reports/semester?tahun=2026&semester=2" "$BAGAS"
check_eq "laporan semesteran menjawab 200" "200" "$CODE"
req GET /reports/kib/print "$BAGAS"
check_contains "cetak KIB memuat kop PT Nusantara Karya" "$BODY" "PT Nusantara Karya"

# =============================================================================
section "S14 — Notifikasi outbox (M4)"
# =============================================================================
req GET /notifications/settings "$BAGAS"
check_contains "pengaturan notifikasi memuat pemicu stok_menipis" "$BODY" "stok_menipis"
req PUT /notifications/settings "$BAGAS" '{"jenis_peristiwa":"stok_menipis","kanal":"whatsapp","aktif":false}'
check_eq "matikan pemicu stok_menipis → aktif false" "false" "$(jqget '.data.aktif')"
req POST /notifications/check "$BAGAS" '{}'
req GET /notifications "$BAGAS"
check_eq "pemicu mati → tidak ada baris stok_menipis di outbox" "0" "$(jqget '[.data[] | select(.jenis_peristiwa=="stok_menipis")] | length')"
req PUT /notifications/settings "$BAGAS" '{"jenis_peristiwa":"stok_menipis","kanal":"whatsapp","aktif":true}'
req POST /notifications/check "$BAGAS" '{}'
req GET /notifications "$BAGAS"
check_eq "pemicu menyala → baris whatsapp Menunggu Pengiriman untuk Admin Inventaris" "true" "$(jqget '[.data[] | select(.jenis_peristiwa=="stok_menipis" and .kanal=="whatsapp" and .status=="Menunggu Pengiriman")] | length >= 1')"
req GET /notifications "$DEWI"
check_eq "notifikasi persetujuan menunggu terkirim ke peran Pimpinan" "true" "$(jqget '[.data[] | select(.jenis_peristiwa=="persetujuan_menunggu")] | length >= 1')"

# =============================================================================
section "S15 — Scan QR (M4)"
# =============================================================================
req GET "/scan?kode=INV-ELK-0001" "$RIZKY"
check_eq "Pegawai memindai barang unitnya → barang benar" "INV-ELK-0001" "$(jqget '.data.barang.kode')"
AKSI_SCAN="$(jqget '.data.aksi | join(",")')"
check_contains "aksi scan Pegawai memuat ajukan_pinjam" "$AKSI_SCAN" "ajukan_pinjam"
check_contains "aksi scan Pegawai memuat lapor_rusak" "$AKSI_SCAN" "lapor_rusak"
check_not_contains "aksi scan Pegawai TANPA aksi admin (verifikasi_label)" "$AKSI_SCAN" "verifikasi_label"
req GET "/scan?kode=INV-ELK-0002" "$RIZKY"
check_eq "memindai barang luar unit → ditolak cakupan (403)" "403" "$CODE"
req POST /scan/lapor-rusak "$RIZKY" '{"kode":"INV-ELK-0001","catatan":"layar berkedip — uji regresi"}'
check_eq "lapor rusak lewat scan → 201" "201" "$CODE"
req GET /notifications "$BAGAS"
check_eq "laporan rusak menjadi notifikasi internal Tercatat" "true" "$(jqget '[.data[] | select(.jenis_peristiwa=="laporan_rusak" and .status=="Tercatat")] | length >= 1')"

# =============================================================================
section "S16 — Data master, denah, dokumen & konsistensi status (M4 + M5-c)"
# =============================================================================
req GET /master "$BAGAS"
check_eq "data master memuat 5 kategori" "5" "$(jqget '.data.kategori | length')"
FLOOR_ID="$(jqget '.data.lantai[0].id')"
req POST /master/categories "$BAGAS" '{"nama":"Kategori Uji E2E","prefiks_kode":"UJI","umur_ekonomis_tahun":5}'
check_eq "PERBAIKAN (c): POST master kategori → 201" "201" "$CODE"
CAT_ID="$(jqget '.data.id')"
req PUT "/master/categories/$CAT_ID" "$BAGAS" '{"nama":"Kategori Uji E2E Revisi","prefiks_kode":"UJI","umur_ekonomis_tahun":6}'
check_eq "PERBAIKAN (c): PUT master kategori → 200" "200" "$CODE"
req POST /master/rooms "$BAGAS" "{\"lantai_id\":$FLOOR_ID,\"kode\":\"r-uji-e2e\",\"nama\":\"Ruang Uji E2E\",\"unit_id\":2}"
check_eq "tambah ruangan kosong → 201" "201" "$CODE"
ROOM_BARU="$(jqget '.data.id')"
ROOM_RAPAT_ID="$(printf '%s' "$BODY" | jq -r '.data.id // empty')"
req GET /master "$BAGAS"
ROOM_RAPAT_ID="$(jqget '.data.ruangan[] | select(.kode=="r-rapat") | .id')"
req DELETE "/master/rooms/$ROOM_RAPAT_ID" "$BAGAS"
check_eq "hapus ruangan BERISI barang → 422 berpengaman" "422" "$CODE"
req DELETE "/master/rooms/$ROOM_BARU" "$BAGAS"
check_eq "hapus ruangan kosong → 200" "200" "$CODE"
req POST /master/categories "$SARI" '{"nama":"X","prefiks_kode":"XX","umur_ekonomis_tahun":1}'
check_eq "Admin Unit menulis data master → 403" "403" "$CODE"
req GET /floorplan "$BAGAS"
check_contains "denah menyusun lokasi nyata (gudang-pusat)" "$BODY" "gudang-pusat"
req GET /documents "$BAGAS"
DOK_N="$(jqget '.data | length')"
if [ "${DOK_N:-0}" -ge 4 ] 2>/dev/null; then ok "registry dokumen menyusun dokumen terbit (BAST/BA/BAO/laporan = $DOK_N)"; else fail "registry dokumen menyusun dokumen terbit — aktual [$DOK_N]"; fi
req GET "/logs?limit=5" "$BAGAS"
check_eq "log aktivitas dapat dibaca (fondasi audit trail)" "200" "$CODE"

# =============================================================================
section "S17 — Regresi perbaikan uji manual Fase B (QA manual eksploratif)"
# =============================================================================
# Setiap pemeriksaan di bawah mengunci satu bug yang ditemukan pengujian
# manual eksploratif (di luar skenario bahagia) agar tidak kambuh.
SERI17=0
mkitem() { # $1=nilai $2=tahun -> POST /items, hasil di CODE/BODY
  req POST /items "$BAGAS" "{\"nama\":\"Barang Uji S17\",\"kategori\":\"Elektronik & IT\",\"merk\":\"X\",\"lokasi_kode\":\"gudang-pusat\",\"penanggung_jawab\":\"Bagas\",\"kondisi\":\"Baik\",\"sumber_perolehan\":\"Pembelian\",\"nomor_seri\":\"SN-S17-$((++SERI17))\",\"keadaan_seri\":\"ya\",\"foto_keseluruhan\":true,\"foto_nameplate\":true,\"status_faktur\":\"kemudian\",\"nilai_perolehan\":$1,\"tahun_perolehan\":$2}"
}
siap() { # $1=item_id $2=kode — unggah foto label & verifikasi agar barang dapat dipinjam
  upload "$BAGAS" items "$2" foto_label "$2" "$TMP/foto.jpg" >/dev/null
  req POST "/items/$1/label/verify" "$BAGAS" '{}'
}
mkitem -1000 2024
check_eq "nilai perolehan negatif → 422" "422" "$CODE"
mkitem 1000 2099
check_eq "tahun perolehan masa depan (2099) → 422" "422" "$CODE"
mkitem 1000 2024
check_eq "barang uji S17 sah → 201" "201" "$CODE"
IT17="$(jqget '.data.id')"; CD17="$(jqget '.data.kode')"
siap "$IT17" "$CD17"
# Over-receipt kumulatif per PO: dipesan 4 — terima 4, lalu terima lagi 1.
upload "$BAGAS" goods_receipts PO-E2E-OVR foto_penerimaan "" "$TMP/foto.jpg" >/dev/null
upload "$BAGAS" goods_receipts PO-E2E-OVR surat_jalan "" "$TMP/dok.pdf" >/dev/null
req POST /goods-receipts "$BAGAS" '{"no_po":"PO-E2E-OVR","pengirim":"PT Uji","nama_barang":"Kertas A4 80 gsm","kategori":"ATK & Habis Pakai","jenis":"habis_pakai","kode_stok":"HP-ATK-001","gudang_kode":"gudang-pusat","jumlah_dipesan":4,"jumlah_diterima":4,"jumlah_ditolak":0}'
check_eq "penerimaan pertama PO uji over-receipt → 201" "201" "$CODE"
req POST /goods-receipts "$BAGAS" '{"no_po":"PO-E2E-OVR","pengirim":"PT Uji","nama_barang":"Kertas A4 80 gsm","kategori":"ATK & Habis Pakai","jenis":"habis_pakai","kode_stok":"HP-ATK-001","gudang_kode":"gudang-pusat","jumlah_dipesan":4,"jumlah_diterima":1,"jumlah_ditolak":0}'
check_eq "penerimaan lanjutan melebihi sisa PO yang sama → 422" "422" "$CODE"
# Peminjaman: tanggal lampau & bukan tanggal.
req POST /loans "$RIZKY" "{\"item_id\":$IT17,\"peminjam\":\"Uji\",\"unit_peminjam\":\"Operasional\",\"tanggal_kembali\":\"besok\",\"keperluan\":\"uji\"}"
check_eq "tanggal kembali bukan format tanggal → 422" "422" "$CODE"
req POST /loans "$RIZKY" "{\"item_id\":$IT17,\"peminjam\":\"Uji\",\"unit_peminjam\":\"Operasional\",\"tanggal_kembali\":\"2027-13-45\",\"keperluan\":\"uji\"}"
check_eq "tanggal kembali mustahil (bulan 13) → 422" "422" "$CODE"
# Satu peminjaman aktif per barang + bukti basi antar-siklus.
req POST /loans "$RIZKY" "{\"item_id\":$IT17,\"peminjam\":\"Siklus Satu\",\"unit_peminjam\":\"Operasional\",\"tanggal_kembali\":\"2027-01-01\",\"keperluan\":\"uji\"}"
check_eq "pengajuan siklus 1 → 201" "201" "$CODE"
LN1="$(jqget '.data.id')"; AP1="$(jqget '.data.pengajuan_id')"
req POST /loans "$RIZKY" "{\"item_id\":$IT17,\"peminjam\":\"Siklus Dua\",\"unit_peminjam\":\"Operasional\",\"tanggal_kembali\":\"2027-01-01\",\"keperluan\":\"uji\"}"
check_eq "pengajuan kedua selagi ada peminjaman aktif → 422" "422" "$CODE"
req POST "/approvals/$AP1/decide" "$DEWI" '{"setuju":true,"catatan":"ok"}'
upload "$BAGAS" items "$CD17" foto_keluar "$CD17" "$TMP/foto.jpg" >/dev/null
req POST "/loans/$LN1/checkout" "$BAGAS" '{}'
check_eq "checkout siklus 1 dengan foto segar → 200" "200" "$CODE"
upload "$BAGAS" items "$CD17" foto_masuk "$CD17" "$TMP/foto.jpg" >/dev/null
req POST "/loans/$LN1/return" "$BAGAS" '{}'
check_eq "pengembalian siklus 1 → 200" "200" "$CODE"
req POST /loans "$RIZKY" "{\"item_id\":$IT17,\"peminjam\":\"Siklus Dua\",\"unit_peminjam\":\"Operasional\",\"tanggal_kembali\":\"2027-01-01\",\"keperluan\":\"uji bukti basi\"}"
LN2="$(jqget '.data.id')"; AP2="$(jqget '.data.pengajuan_id')"
req POST "/approvals/$AP2/decide" "$DEWI" '{"setuju":true,"catatan":"ok"}'
req POST "/loans/$LN2/checkout" "$BAGAS" '{}'
check_eq "checkout siklus 2 TANPA foto keluar baru (bukti basi) → 422" "422" "$CODE"
# Pinjam barang dalam perbaikan.
upload "$BAGAS" items "$CD17" foto_sebelum "$CD17" "$TMP/foto.jpg" >/dev/null
req POST /maintenance "$BAGAS" "{\"item_id\":$IT17,\"jenis\":\"perbaikan\",\"vendor_id\":1,\"deskripsi\":\"uji pinjam saat servis\",\"jadwal\":\"2026-10-25\"}"
check_eq "buka tiket perbaikan atas barang uji → 201" "201" "$CODE"
req POST /loans "$RIZKY" "{\"item_id\":$IT17,\"peminjam\":\"Uji\",\"unit_peminjam\":\"Operasional\",\"tanggal_kembali\":\"2027-01-01\",\"keperluan\":\"uji\"}"
check_eq "pinjam barang DALAM PERBAIKAN → 422" "422" "$CODE"
# Bukti: 0 byte & isi menyamar.
: > "$TMP/nol.jpg"
code_up="$(curl -s -o /dev/null -w '%{http_code}' -X POST "$API/evidence" -H "Authorization: Bearer $BAGAS" -F "berkas=@$TMP/nol.jpg;type=image/jpeg" -F "ref_tipe=items" -F "ref_id=$CD17" -F "jenis=foto_keluar" -F "kode_aset=$CD17")"
check_eq "berkas bukti 0 byte → 422" "422" "$code_up"
printf 'ini teks biasa' > "$TMP/samar.jpg"
code_up="$(curl -s -o /dev/null -w '%{http_code}' -X POST "$API/evidence" -H "Authorization: Bearer $BAGAS" -F "berkas=@$TMP/samar.jpg;type=image/jpeg" -F "ref_tipe=items" -F "ref_id=$CD17" -F "jenis=foto_keluar" -F "kode_aset=$CD17")"
check_eq "berkas teks menyamar .jpg → 422 (pemeriksaan isi)" "422" "$code_up"
# Persetujuan: pimpinan lintas unit (pengajuan Sari unit Keuangan diputus
# Pimpinan unit Operasional → 403 cakupan) — barang bebas lain dipakai.
mkitem 2000 2024; IT17B="$(jqget '.data.id')"; CD17B="$(jqget '.data.kode')"
siap "$IT17B" "$CD17B"
req POST /loans "$SARI" "{\"item_id\":$IT17B,\"peminjam\":\"Uji Lintas\",\"unit_peminjam\":\"Keuangan & Umum\",\"tanggal_kembali\":\"2027-01-01\",\"keperluan\":\"uji lintas unit\"}"
APB="$(jqget '.data.pengajuan_id')"
req POST /users "$SA" '{"nama":"Pimpinan Ops Uji","email":"pimops-e2e@inventrack.local","kata_sandi":"inventrack123","peran":"Pimpinan / Kepala Unit","unit_id":5}'
check_eq "SA membuat pimpinan terikat unit Operasional → 201" "201" "$CODE"
PIMOPS="$(login pimops-e2e@inventrack.local)"
req POST "/approvals/$APB/decide" "$PIMOPS" '{"setuju":true,"catatan":"saya pimpinan unit lain"}'
check_eq "pimpinan unit LAIN memutus pengajuan unit Keuangan → 403" "403" "$CODE"
req POST "/approvals/$APB/decide" "$DEWI" '{"setuju":false,"catatan":"bersihkan antrean uji"}'
check_eq "pimpinan tanpa ikatan unit tetap dapat memutus → 200" "200" "$CODE"
# Persetujuan: orang yang sama tidak boleh menuntaskan dua jenjang.
mkitem 3000 2024; IT17C="$(jqget '.data.id')"; CD17C="$(jqget '.data.kode')"
siap "$IT17C" "$CD17C"
upload "$BAGAS" items "$CD17C" foto_kondisi_terakhir "$CD17C" "$TMP/foto.jpg" >/dev/null
req POST /disposals "$BAGAS" "{\"item_id\":$IT17C,\"alasan\":\"Usang\",\"keterangan\":\"uji satu orang dua jenjang\"}"
APC="$(jqget '.data.pengajuan_id')"
req POST "/approvals/$APC/decide" "$SA" '{"setuju":true,"catatan":"SA jenjang 1"}'
check_eq "SA memutus jenjang 1 (bukan pengusul) → 200" "200" "$CODE"
req POST "/approvals/$APC/decide" "$SA" '{"setuju":true,"catatan":"SA jenjang 2 juga"}'
check_eq "orang yang SAMA memutus jenjang 2 → 403" "403" "$CODE"
req POST "/approvals/$APC/decide" "$DEWI" '{"setuju":false,"catatan":"jenjang akhir oleh orang berbeda (tolak untuk membersihkan)"}'
# Pengguna nonaktif: token lama harus mati.
req GET /users "$SA"
USR_UJI_ID="$(printf '%s' "$BODY" | jq -r '.data[] | select(.email=="pimops-e2e@inventrack.local") | .id')"
req PUT "/users/$USR_UJI_ID" "$SA" '{"nama":"Pimpinan Ops Uji","peran":"Pimpinan / Kepala Unit","aktif":false}'
req GET /items "$PIMOPS"
check_eq "token pengguna yang dinonaktifkan → 401" "401" "$CODE"

# =============================================================================
section "S18 — Pengaturan dinamis (Paket Dinamis)"
# =============================================================================
# Ambang, jenjang, kop dokumen, template notifikasi & ambang garansi kini
# PENGATURAN (tabel settings + registri) — bukan lagi konstanta. S1–S17 di
# atas hijau pada nilai BAWAAAN (bukti perilaku lama tidak berubah); seksi
# ini membuktikan nilai yang diubah benar-benar menggerakkan sistem, dan
# di akhir semua pengaturan dikembalikan ke bawaan.
req GET /settings "$SA"
check_eq "GET /settings oleh Owner → 200" "200" "$CODE"
check_eq "ambang bawaan dari registri sebelum ada baris DB" "25000000" "$(jqget '.data[] | select(.kunci=="approval.threshold_nilai_tinggi") | .nilai')"
req GET /settings "$RIZKY"
check_eq "GET /settings oleh Pegawai (di luar peran baca) → 403" "403" "$CODE"
req GET /settings "$DEWI"
check_eq "GET /settings oleh Pimpinan (peran baca) → 200" "200" "$CODE"
req PUT /settings "$BAGAS" '{"approval.jenjang_peminjaman":"2"}'
check_eq "PUT /settings oleh Admin Inventaris → 403 (hanya Owner)" "403" "$CODE"
req PUT /settings "$SA" '{"approval.jenjang_peminjaman":"9"}'
check_eq "jenjang di luar rentang 1–3 → 422" "422" "$CODE"
req PUT /settings "$SA" '{"approval.threshold_nilai_tinggi":"-5"}'
check_eq "ambang negatif → 422" "422" "$CODE"
req PUT /settings "$SA" '{"kunci.asing":"x"}'
check_eq "kunci tak dikenal → 422" "422" "$CODE"
req PUT /settings "$SA" '{"notif.template_stok_menipis":"Halo {siapa} apa kabar"}'
check_eq "placeholder tak dikenal pada template → 422" "422" "$CODE"

# --- Snapshot rencana jenjang: ambang mutasi ---
mkitem 5000000 2024; IT18A="$(jqget '.data.id')"
req POST /mutations "$BAGAS" "{\"judul\":\"Mutasi S18 ambang bawaan\",\"lokasi_tujuan_kode\":\"r-keuangan\",\"jadwal\":\"2026-10-26\",\"item_ids\":[$IT18A]}"
check_eq "mutasi S18 pada ambang bawaan → 201" "201" "$CODE"
APR18A="$(jqget '.data.pengajuan_id')"
req GET "/approvals/$APR18A" "$BAGAS"
check_eq "ambang bawaan Rp25 jt: mutasi nilai buku < ambang = 1 jenjang" "1" "$(jqget '.data.jenjang_total')"
req PUT /settings "$SA" '{"approval.threshold_nilai_tinggi":"1000"}'
check_eq "PUT ambang → 200" "200" "$CODE"
mkitem 5000000 2024; IT18B="$(jqget '.data.id')"
req POST /mutations "$BAGAS" "{\"judul\":\"Mutasi S18 ambang rendah\",\"lokasi_tujuan_kode\":\"r-keuangan\",\"jadwal\":\"2026-10-26\",\"item_ids\":[$IT18B]}"
APR18B="$(jqget '.data.pengajuan_id')"
req GET "/approvals/$APR18B" "$BAGAS"
check_eq "ambang Rp1.000: mutasi yang sama kini = 2 jenjang (dasar + ambang)" "2" "$(jqget '.data.jenjang_total')"
req GET "/approvals/$APR18A" "$BAGAS"
check_eq "SNAPSHOT: pengajuan lama tetap 1 jenjang setelah ambang berubah" "1" "$(jqget '.data.jenjang_total')"

# --- Snapshot rencana jenjang: jenjang penghapusan ---
mkitem 1000 2024; IT18C="$(jqget '.data.id')"; CD18C="$(jqget '.data.kode')"
upload "$BAGAS" items "$CD18C" foto_kondisi_terakhir "$CD18C" "$TMP/foto.jpg" >/dev/null
req POST /disposals "$BAGAS" "{\"item_id\":$IT18C,\"alasan\":\"Usang\",\"keterangan\":\"uji jenjang S18\"}"
check_eq "usulan penghapusan S18 (jenjang bawaan) → 201" "201" "$CODE"
APR18C="$(jqget '.data.pengajuan_id')"
req GET "/approvals/$APR18C" "$BAGAS"
check_eq "jenjang penghapusan bawaan = 2" "2" "$(jqget '.data.jenjang_total')"
req PUT /settings "$SA" '{"approval.jenjang_penghapusan":"3"}'
mkitem 1000 2024; IT18D="$(jqget '.data.id')"; CD18D="$(jqget '.data.kode')"
upload "$BAGAS" items "$CD18D" foto_kondisi_terakhir "$CD18D" "$TMP/foto.jpg" >/dev/null
req POST /disposals "$BAGAS" "{\"item_id\":$IT18D,\"alasan\":\"Usang\",\"keterangan\":\"uji jenjang S18 baru\"}"
APR18D="$(jqget '.data.pengajuan_id')"
req GET "/approvals/$APR18D" "$BAGAS"
check_eq "jenjang penghapusan diubah ke 3: usulan BARU = 3 jenjang" "3" "$(jqget '.data.jenjang_total')"
req GET "/approvals/$APR18C" "$BAGAS"
check_eq "SNAPSHOT: usulan lama tetap 2 jenjang" "2" "$(jqget '.data.jenjang_total')"

# --- Profil organisasi menggerakkan kop semua dokumen cetak ---
req GET /basts "$BAGAS"
BAST18="$(jqget '.data[0].id')"
req GET "/basts/$BAST18/print" "$BAGAS"
check_contains "cetak BAST memuat kop bawaan sebelum diubah" "$BODY" "PT Nusantara Karya"
req PUT /settings "$SA" '{"org.nama":"PT Uji Dinamis Sejahtera","org.kop_teks":"Unit Pelaksana Inventaris dan Aset","org.alamat":"Jl. Pengujian No. 18","org.telepon":"0741-180018"}'
check_eq "PUT profil organisasi → 200" "200" "$CODE"
req GET "/basts/$BAST18/print" "$BAGAS"
check_contains "cetak BAST memakai org.nama baru" "$BODY" "PT Uji Dinamis Sejahtera"
check_contains "cetak BAST memuat kop_teks baru" "$BODY" "Unit Pelaksana Inventaris dan Aset"
check_contains "cetak BAST memuat alamat baru" "$BODY" "Jl. Pengujian No. 18"
req GET /reports/kib/print "$BAGAS"
check_contains "cetak KIB memakai org.nama baru" "$BODY" "PT Uji Dinamis Sejahtera"

# --- Template notifikasi dirender dari pengaturan ---
req PUT /settings "$SA" '{"notif.template_persetujuan_menunggu":"DINAMIS18 {nomor} dari {pemohon} menunggu jenjang {jenjang}/{total}"}'
mkitem 1000 2024; IT18E="$(jqget '.data.id')"; CD18E="$(jqget '.data.kode')"
siap "$IT18E" "$CD18E"
req POST /loans "$RIZKY" "{\"item_id\":$IT18E,\"peminjam\":\"Uji Dinamis\",\"unit_peminjam\":\"Operasional\",\"tanggal_kembali\":\"2027-01-01\",\"keperluan\":\"uji template S18\"}"
check_eq "peminjaman pemicu template → 201" "201" "$CODE"
req GET /notifications "$DEWI"
check_eq "outbox persetujuan memakai template baru (DINAMIS18)" "true" "$(jqget '[.data[] | select(.jenis_peristiwa=="persetujuan_menunggu" and (.isi | contains("DINAMIS18")))] | length >= 1')"
req PUT /settings "$SA" '{"notif.template_stok_menipis":"STOKDINAMIS {barang} sisa {jumlah} {unit} (min {minimum})"}'
req POST /master/stocks "$BAGAS" '{"kode":"HP-S18","nama":"Stok Uji Dinamis","satuan":"rim","minimum":5,"gudang_kode":"gudang-pusat"}'
check_eq "stok uji baru di bawah minimum → 201" "201" "$CODE"
req POST /notifications/check "$BAGAS" '{}'
req GET /notifications "$BAGAS"
check_eq "outbox stok menipis memakai template baru (STOKDINAMIS)" "true" "$(jqget '[.data[] | select(.jenis_peristiwa=="stok_menipis" and (.isi | contains("STOKDINAMIS")))] | length >= 1')"

# --- Ambang garansi menggerakkan pengelompokan pengingat ---
req GET /maintenance/warranty "$BAGAS"
check_eq "pengingat garansi bawaan memuat kelompok 90 hari (fikstur seed)" "true" "$(jqget '[.data[] | select(.kelompok=="90 hari")] | length >= 1')"
req PUT /settings "$SA" '{"garansi.ambang_hari":"30,7"}'
req GET /maintenance/warranty "$BAGAS"
check_eq "ambang 30,7: kelompok 90 hari hilang" "0" "$(jqget '[.data[] | select(.kelompok=="90 hari")] | length')"
req PUT /settings "$SA" '{"garansi.ambang_hari":"365"}'
req GET /maintenance/warranty "$BAGAS"
check_eq "ambang tunggal 365: pengingat jauh masuk kelompok 365 hari" "true" "$(jqget '[.data[] | select(.kelompok=="365 hari")] | length >= 1')"

# --- Kembalikan SEMUA pengaturan ke bawaan + bukti log aktivitas ---
req PUT /settings "$SA" '{"approval.threshold_nilai_tinggi":"25000000","approval.jenjang_penghapusan":"2","org.nama":"PT Nusantara Karya","org.kop_teks":"","org.alamat":"","org.telepon":"","notif.template_persetujuan_menunggu":"{judul} ({nomor}) diajukan {pemohon} — menunggu keputusan jenjang {jenjang} dari {total}.","notif.template_stok_menipis":"Stok {barang} ({kode}) tersisa {jumlah} {unit}, di bawah minimum {minimum} — perlu pengadaan.","garansi.ambang_hari":"90,30,7"}'
check_eq "PUT kembalikan semua pengaturan ke bawaan → 200" "200" "$CODE"
req GET /settings "$SA"
check_eq "ambang kembali ke bawaan 25000000" "25000000" "$(jqget '.data[] | select(.kunci=="approval.threshold_nilai_tinggi") | .nilai')"
check_eq "org.nama kembali ke bawaan" "PT Nusantara Karya" "$(jqget '.data[] | select(.kunci=="org.nama") | .nilai')"
check_eq "ambang garansi kembali ke bawaan 90,30,7" "90,30,7" "$(jqget '.data[] | select(.kunci=="garansi.ambang_hari") | .nilai')"
req GET /reports/kib/print "$BAGAS"
check_contains "cetak KIB kembali memakai kop bawaan" "$BODY" "PT Nusantara Karya"
req GET /logs "$SA"
check_eq "perubahan pengaturan tercatat di log aktivitas (SETTINGS_UPDATE)" "true" "$(jqget '[.data[] | select(.aksi=="SETTINGS_UPDATE")] | length >= 1')"

# =============================================================================
section "S19 — Hak akses per peran di /auth/me (tampilan per role)"
# =============================================================================
me_menu() { req GET /auth/me "$1"; jqget '.data.hak_akses.menu | join(",")'; }
me_aksi() { req GET /auth/me "$1"; jqget '.data.hak_akses.aksi | join(",")'; }

check_eq "S19 menu Pegawai tersempit (6 menu)" "dashboard,inventaris,denah,scan,peminjaman,notifikasi" "$(me_menu "$RIZKY")"
check_contains "S19 aksi Pegawai memuat loans.create" "$(me_aksi "$RIZKY")" "loans.create"
check_not_contains "S19 aksi Pegawai tanpa approvals.decide" "$(me_aksi "$RIZKY")" "approvals.decide"
check_not_contains "S19 aksi Pegawai tanpa items.create" "$(me_aksi "$RIZKY")" "items.create"

check_eq "S19 menu Auditor 17 (tanpa master & pengaturan)" "17" "$(req GET /auth/me "$ANDI"; jqget '.data.hak_akses.menu | length')"
check_not_contains "S19 aksi Auditor tanpa items.create" "$(me_aksi "$ANDI")" "items.create"
check_not_contains "S19 aksi Auditor tanpa loans.create" "$(me_aksi "$ANDI")" "loans.create"
check_not_contains "S19 aksi Auditor tanpa maintenance.create" "$(me_aksi "$ANDI")" "maintenance.create"
check_contains "S19 aksi Auditor memuat opname.finalize" "$(me_aksi "$ANDI")" "opname.finalize"

check_contains "S19 aksi Admin Unit memuat items.create" "$(me_aksi "$SARI")" "items.create"
check_not_contains "S19 aksi Admin Unit tanpa settings.update" "$(me_aksi "$SARI")" "settings.update"
check_not_contains "S19 aksi Admin Unit tanpa users.manage" "$(me_aksi "$SARI")" "users.manage"

check_not_contains "S19 menu Pimpinan tanpa master" "$(me_menu "$DEWI")" "master"
check_not_contains "S19 menu Pimpinan tanpa pengaturan" "$(me_menu "$DEWI")" "pengaturan"
check_contains "S19 aksi Pimpinan memuat approvals.decide" "$(me_aksi "$DEWI")" "approvals.decide"
check_not_contains "S19 aksi Pimpinan tanpa approvals.decide_final" "$(me_aksi "$DEWI")" "approvals.decide_final"

check_eq "S19 menu Admin Inventaris lengkap 19" "19" "$(req GET /auth/me "$BAGAS"; jqget '.data.hak_akses.menu | length')"
check_contains "S19 aksi Admin Inventaris memuat master.manage" "$(me_aksi "$BAGAS")" "master.manage"
check_not_contains "S19 aksi Admin Inventaris tanpa settings.update" "$(me_aksi "$BAGAS")" "settings.update"
check_not_contains "S19 aksi Admin Inventaris tanpa roles.manage" "$(me_aksi "$BAGAS")" "roles.manage"

check_eq "S19 menu Owner lengkap 21 (19 lama + langganan + tiket)" "21" "$(req GET /auth/me "$SA"; jqget '.data.hak_akses.menu | length')"
check_contains "S19 aksi Owner memuat roles.manage" "$(me_aksi "$SA")" "roles.manage"
check_contains "S19 aksi Owner memuat settings.update" "$(me_aksi "$SA")" "settings.update"
check_contains "S19 aksi Owner memuat billing.kelola" "$(me_aksi "$SA")" "billing.kelola"

# Peran tambahan = gabungan: Sari + Pimpinan → izin memutus muncul.
req GET /users "$SA"
SARI_ID="$(jqget '.data[] | select(.email=="sari@inventrack.local") | .id')"
SARI_UNIT="$(jqget '.data[] | select(.email=="sari@inventrack.local") | .unit_id')"
req PUT "/users/$SARI_ID" "$SA" "{\"nama\":\"Sari Wulandari\",\"peran\":\"Admin Unit\",\"peran_tambahan\":\"Pimpinan / Kepala Unit\",\"unit_id\":$SARI_UNIT,\"aktif\":true}"
check_eq "S19 beri peran tambahan Pimpinan ke Sari → 200" "200" "$CODE"
check_contains "S19 /me Sari kini memuat approvals.decide (gabungan)" "$(me_aksi "$SARI")" "approvals.decide"
req PUT "/users/$SARI_ID" "$SA" "{\"nama\":\"Sari Wulandari\",\"peran\":\"Admin Unit\",\"peran_tambahan\":\"\",\"unit_id\":$SARI_UNIT,\"aktif\":true}"
check_eq "S19 kembalikan peran tambahan Sari → 200" "200" "$CODE"
check_not_contains "S19 /me Sari kembali tanpa approvals.decide" "$(me_aksi "$SARI")" "approvals.decide"

# =============================================================================
section "S20 — RBAC dinamis: matriks diubah dari API, berlaku seketika"
# =============================================================================
req GET /roles "$SA"
check_eq "S20 GET /roles untuk Owner → 200" "200" "$CODE"
check_eq "S20 enam peran bawaan terdaftar" "6" "$(jqget '.data.peran | length')"
check_contains "S20 katalog izin memuat items.create" "$BODY" "items.create"
AU_MATRIKS="$(jqget '.data.peran[] | select(.nama=="Admin Unit") | .izin')"
req GET /roles "$BAGAS"
check_eq "S20 GET /roles untuk non-Super-Admin → 403" "403" "$CODE"

# (b) Cabut items.create dari Admin Unit → Sari langsung tertolak.
AU_TANPA_CREATE="$(printf '%s' "$AU_MATRIKS" | jq -c '[.[] | select(. != "items.create")]')"
req PUT "/roles/Admin%20Unit/permissions" "$SA" "{\"izin\":$AU_TANPA_CREATE}"
check_eq "S20 cabut items.create Admin Unit → 200" "200" "$CODE"
req POST /items "$SARI" '{"nama":"X"}'
check_eq "S20 POST /items Sari setelah izin dicabut → 403 (tanpa login ulang)" "403" "$CODE"
check_not_contains "S20 /me Sari menyusut (tanpa items.create)" "$(me_aksi "$SARI")" "items.create"
req PUT "/roles/Admin%20Unit/permissions" "$SA" "{\"izin\":$AU_MATRIKS}"
check_eq "S20 kembalikan matriks Admin Unit → 200" "200" "$CODE"
req GET /items "$SARI"
SARI_LOK="$(jqget '.data[0].lokasi_kode')"
ITEM_SARI="{\"nama\":\"Barang Uji S20 Sari\",\"kategori\":\"Elektronik & IT\",\"merk\":\"Uji\",\"lokasi_kode\":\"$SARI_LOK\",\"penanggung_jawab\":\"Sari Wulandari\",\"kondisi\":\"Baik\",\"nilai_perolehan\":100000,\"tahun_perolehan\":2026,\"sumber_perolehan\":\"Pembelian 2026\",\"nomor_seri\":\"SN-S20-001\",\"keadaan_seri\":\"ya\",\"foto_keseluruhan\":true,\"foto_nameplate\":true,\"status_faktur\":\"ada\"}"
req POST /items "$SARI" "$ITEM_SARI"
check_eq "S20 POST /items Sari pulih setelah izin dikembalikan → 201" "201" "$CODE"

# (c) Beri Pegawai menu laporan → endpoint laporan lolos; cabut → tertolak.
req GET /roles "$SA"
PG_MATRIKS="$(jqget '.data.peran[] | select(.nama=="Pegawai") | .izin')"
PG_TAMBAH="$(printf '%s' "$PG_MATRIKS" | jq -c '. + ["menu.laporan"]')"
req PUT "/roles/Pegawai/permissions" "$SA" "{\"izin\":$PG_TAMBAH}"
check_eq "S20 beri Pegawai menu.laporan → 200" "200" "$CODE"
req GET /reports/kib "$RIZKY"
check_eq "S20 GET /reports/kib Rizky setelah diberi menu → 200" "200" "$CODE"
req PUT "/roles/Pegawai/permissions" "$SA" "{\"izin\":$PG_MATRIKS}"
check_eq "S20 cabut lagi menu.laporan Pegawai → 200" "200" "$CODE"
req GET /reports/kib "$RIZKY"
check_eq "S20 GET /reports/kib Rizky setelah dicabut → 403" "403" "$CODE"

# (d) Peran baru Kepala Gudang + pengguna uji → hanya izinnya yang berlaku.
req POST /roles "$SA" '{"nama":"Kepala Gudang","label":"Kepala Gudang","cakupan":"semua_unit","izin":["menu.dashboard","menu.inventaris","menu.gudang","receipts.create","receipts.register"]}'
check_eq "S20 buat peran Kepala Gudang → 201" "201" "$CODE"
req POST /users "$SA" '{"nama":"Uji Kepala Gudang","email":"kg@inventrack.local","kata_sandi":"inventrack123","peran":"Kepala Gudang","unit_id":2}'
check_eq "S20 buat pengguna berperan Kepala Gudang → 201" "201" "$CODE"
KG_ID="$(jqget '.data.id')"
req DELETE "/roles/Kepala%20Gudang" "$SA"
check_eq "S20 hapus peran yang sedang dipakai → 422 berpengaman" "422" "$CODE"
KG="$(login kg@inventrack.local)"
check_eq "S20 menu Kepala Gudang hanya bagiannya" "dashboard,inventaris,gudang" "$(me_menu "$KG")"
req GET /goods-receipts "$KG"
check_eq "S20 Kepala Gudang membaca penerimaan → 200" "200" "$CODE"
req GET /settings "$KG"
check_eq "S20 Kepala Gudang membaca pengaturan → 403" "403" "$CODE"
req POST /items "$KG" '{"nama":"X"}'
check_eq "S20 Kepala Gudang membuat barang → 403" "403" "$CODE"
req PUT "/users/$KG_ID" "$SA" '{"nama":"Uji Kepala Gudang","peran":"Pegawai","unit_id":2,"aktif":false}'
check_eq "S20 pindahkan & nonaktifkan pengguna uji → 200" "200" "$CODE"
req DELETE "/roles/Kepala%20Gudang" "$SA"
check_eq "S20 hapus peran setelah tak terpakai → 200" "200" "$CODE"

# (e) Pengaman anti-terkunci & peran sistem.
req GET /roles "$SA"
SA_TANPA_INTI="$(jqget '.data.peran[] | select(.nama=="Owner") | .izin' | jq -c '[.[] | select(. != "roles.manage")]')"
req PUT "/roles/Owner/permissions" "$SA" "{\"izin\":$SA_TANPA_INTI}"
check_eq "S20 cabut izin inti Owner → 422 anti-terkunci" "422" "$CODE"
req PUT "/roles/Owner" "$SA" '{"label":"Owner","cakupan":"unit_sendiri"}'
check_eq "S20 ubah cakupan Owner → 422 terkunci" "422" "$CODE"
req DELETE "/roles/Auditor" "$SA"
check_eq "S20 hapus peran sistem → 422 berpengaman" "422" "$CODE"

# (f) Perubahan matriks tercatat di log aktivitas.
req GET /logs "$SA"
check_eq "S20 perubahan matriks tercatat (ROLE_PERMISSIONS)" "true" "$(jqget '[.data[] | select(.aksi=="ROLE_PERMISSIONS")] | length >= 1')"
check_eq "S20 pembuatan peran tercatat (ROLE_CREATE)" "true" "$(jqget '[.data[] | select(.aksi=="ROLE_CREATE")] | length >= 1')"

# =============================================================================
section "S21 — Ronde Review UI/UX, Error Handling & Perburuan Bug (2026-10-27)"
# =============================================================================
# Mengunci perbaikan ronde review: kebocoran error SQL mentah,
# balapan putusan/checkout paralel, validasi tepi yang lolos, batas
# ukuran body, header keamanan, dan kejujuran parameter.

# --- Kebocoran error mentah & duplikat master ---
req POST /master/categories "$BAGAS" '{"nama":"Elektronik & IT","prefiks_kode":"ELK","umur_ekonomis_tahun":4}'
check_eq "S21 kategori duplikat → 422 (bukan 500)" "422" "$CODE"
check_not_contains "S21 respons kategori duplikat tanpa error SQL mentah" "$BODY" "1062"
check_not_contains "S21 respons kategori duplikat tanpa 'Duplicate entry'" "$BODY" "Duplicate entry"
req POST /master/stocks "$BAGAS" '{"kode":"S21-STOK","nama":"Stok Uji S21","satuan":"pcs","jumlah":5,"minimum":1,"gudang_kode":"gudang-pusat"}'
check_eq "S21 buat stok uji → 201" "201" "$CODE"
req POST /master/stocks "$BAGAS" '{"kode":"S21-STOK","nama":"Stok Duplikat","satuan":"pcs","jumlah":1,"minimum":0,"gudang_kode":"gudang-pusat"}'
check_eq "S21 stok kode duplikat → 422 (bukan 500)" "422" "$CODE"
check_not_contains "S21 respons stok duplikat tanpa error SQL mentah" "$BODY" "Duplicate entry"
# (Jumlah stok tidak dapat disetel lewat master — DTO handler memang
# tidak menerima field jumlah; kuantitas hanya bergerak lewat
# penerimaan GR yang memvalidasi >= 0. Pemeriksaan jumlah negatif
# di SimpanStok tetap ada sebagai pertahanan service.)
req POST /master/stocks "$BAGAS" '{"kode":"S21-NEG2","nama":"Stok Minimum Negatif","satuan":"pcs","jumlah":0,"minimum":-1,"gudang_kode":"gudang-pusat"}'
check_eq "S21 stok minimum negatif → 422" "422" "$CODE"

# --- Validasi tanggal & nama ---
req POST /basts "$BAGAS" '{"item_id":1,"jenis":"penyerahan","dari":"Uji","kepada":"Uji","tanggal":"2026-13-45"}'
check_eq "S21 BAST tanggal tak sah → 422" "422" "$CODE"
check_contains "S21 pesan tanggal BAST jelas" "$BODY" "tanggal BAST harus tanggal yang sah"
req POST /loans "$RIZKY" '{"item_id":1,"peminjam":"Rizky Pratama","unit_peminjam":"Operasional","tanggal_kembali":"0001-01-01","keperluan":"uji tanggal nol"}'
check_eq "S21 pinjam tanggal kembali 0001-01-01 → 422" "422" "$CODE"
check_contains "S21 pesan tanggal kembali tidak sah" "$BODY" "tanggal kembali tidak sah"
NAMA21="$(python3 -c "print('N' * 5000)")"
req POST /items "$BAGAS" "{\"nama\":\"$NAMA21\",\"kategori\":\"Elektronik & IT\",\"lokasi_kode\":\"r-operasional\",\"nilai_perolehan\":1,\"tahun_perolehan\":2026}"
check_eq "S21 nama barang 5000 karakter → 422" "422" "$CODE"
check_contains "S21 pesan nama maksimal 200 karakter" "$BODY" "maksimal 200 karakter"

# --- Penerimaan serba nol: pesan sesuai sebab ---
req POST /goods-receipts "$BAGAS" '{"no_po":"PO-S21-NOL","pengirim":"PT Uji","nama_barang":"Barang Nol","kategori":"ATK & Habis Pakai","jenis":"habis_pakai","kode_stok":"HP-ATK-001","gudang_kode":"gudang-pusat","jumlah_dipesan":0,"jumlah_diterima":0,"jumlah_ditolak":0}'
check_eq "S21 GR serba nol → 422" "422" "$CODE"
check_contains "S21 pesan GR nol menyebut dipesan harus > 0" "$BODY" "jumlah dipesan harus lebih dari 0"

# --- Pencarian literal & parameter jujur ---
req GET "/items?q=%25" "$SA"
check_eq "S21 pencarian q=% bersifat literal → 0 hasil" "0" "$(jqget '.data | length')"
req GET "/items?q=_" "$SA"
check_eq "S21 pencarian q=_ bersifat literal → 0 hasil" "0" "$(jqget '.data | length')"
req GET "/items?unit_id=abc" "$SA"
check_eq "S21 unit_id tak-numerik → 400" "400" "$CODE"
req GET "/reports/semester?semester=3" "$SA"
check_eq "S21 semester=3 → 400" "400" "$CODE"
req GET "/reports/semester?tahun=abc" "$SA"
check_eq "S21 tahun=abc → 400" "400" "$CODE"
req GET "/reports/semester?tahun=99999" "$SA"
check_eq "S21 tahun=99999 → 400" "400" "$CODE"
req GET "/reports/semester?tahun=2026&semester=2" "$SA"
check_eq "S21 semester sah → 200" "200" "$CODE"

# --- Header keamanan & batas ukuran body ---
HDR21="$(curl -s -D - -o /dev/null "$API/items" -H "Authorization: Bearer $SA")"
check_contains "S21 header X-Content-Type-Options: nosniff terpasang" "$HDR21" "X-Content-Type-Options: nosniff"
python3 -c "import json; print(json.dumps({'nama': 'X' * 28000000, 'kategori': 'Elektronik & IT', 'lokasi_kode': 'r-operasional', 'nilai_perolehan': 1, 'tahun_perolehan': 2026}))" > "$TMP/besar.json"
BESAR_CODE="$(curl -s -o "$TMP/besar.resp" -w '%{http_code}' -X POST "$API/items" -H "Authorization: Bearer $BAGAS" -H 'Content-Type: application/json' --data-binary @"$TMP/besar.json")"
check_eq "S21 body JSON 28 MB → 413" "413" "$BESAR_CODE"
check_contains "S21 pesan 413 jelas" "$(cat "$TMP/besar.resp")" "melebihi batas maksimum"

# --- Login: pesan identik untuk email asing vs sandi salah ---
req POST /auth/login "" '{"email":"asing@inventrack.local","kata_sandi":"apapun12345"}'
ERR_ASING="$(jqget '.error')"
req POST /auth/login "" '{"email":"bagas@inventrack.local","kata_sandi":"pasti-salah-123"}'
check_eq "S21 pesan login email asing == sandi salah (tanpa enumerasi)" "$ERR_ASING" "$(jqget '.error')"

# --- Bukti: tipe tersimpan adalah hasil deteksi isi, bukan klaim ---
OUT21="$(curl -s -X POST "$API/evidence" -H "Authorization: Bearer $BAGAS" \
  -F "berkas=@$TMP/foto.jpg;type=image/png" -F "ref_tipe=items" -F "ref_id=INV-ELK-0001" \
  -F "jenis=foto_master" -F "kode_aset=INV-ELK-0001")"
check_eq "S21 unggah JPEG berklaim PNG: tipe tersimpan image/jpeg (deteksi)" "image/jpeg" "$(printf '%s' "$OUT21" | jq -r '.data.tipe_konten // empty')"

# --- Balapan putusan akhir: tepat satu yang menang ---
req GET /items "$BAGAS"
LOK21="$(jqget '.data[0].lokasi_kode')"
ITEM21="{\"nama\":\"Barang Uji S21 Balapan\",\"kategori\":\"Elektronik & IT\",\"merk\":\"Uji\",\"lokasi_kode\":\"$LOK21\",\"penanggung_jawab\":\"Bagas Saputra\",\"kondisi\":\"Baik\",\"nilai_perolehan\":100000,\"tahun_perolehan\":2026,\"sumber_perolehan\":\"Pembelian 2026\",\"nomor_seri\":\"SN-S21-001\",\"keadaan_seri\":\"ya\",\"foto_keseluruhan\":true,\"foto_nameplate\":true,\"status_faktur\":\"ada\"}"
req POST /items "$BAGAS" "$ITEM21"
check_eq "S21 buat barang balapan putusan → 201" "201" "$CODE"
IT21_ID="$(jqget '.data.id')"; IT21_KODE="$(jqget '.data.kode')"
upload "$BAGAS" items "$IT21_KODE" foto_kondisi_terakhir "$IT21_KODE" "$TMP/foto.jpg" >/dev/null
req POST /disposals "$BAGAS" "{\"item_id\":$IT21_ID,\"alasan\":\"Usang\",\"keterangan\":\"uji putusan paralel S21\"}"
APR21="$(jqget '.data.pengajuan_id')"
req POST "/approvals/$APR21/decide" "$DEWI" '{"setuju":true,"catatan":"jenjang 1"}'
check_eq "S21 jenjang 1 putusan balapan → 200" "200" "$CODE"
curl -s -X POST "$API/approvals/$APR21/decide" -H "Authorization: Bearer $SA" -H 'Content-Type: application/json' -d '{"setuju":true,"catatan":"final A"}' -o "$TMP/par21A.json" -w '%{http_code}\n' > "$TMP/par21A.code" &
P21A=$!
curl -s -X POST "$API/approvals/$APR21/decide" -H "Authorization: Bearer $SA" -H 'Content-Type: application/json' -d '{"setuju":true,"catatan":"final B"}' -o "$TMP/par21B.json" -w '%{http_code}\n' > "$TMP/par21B.code" &
P21B=$!
wait $P21A $P21B
KODE21="$(cat "$TMP/par21A.code" "$TMP/par21B.code" | sort | tr '\n' ' ')"
check_eq "S21 putusan akhir paralel: tepat satu 200 + satu 422" "200 422 " "$KODE21"
check_contains "S21 putusan ganda ditolak berpesan jelas" "$(cat "$TMP/par21A.json" "$TMP/par21B.json")" "keputusan ganda ditolak"
req GET "/approvals/$APR21" "$SA"
check_eq "S21 riwayat keputusan pengajuan balapan tepat 2 (satu per jenjang)" "2" "$(jqget '.data.riwayat_keputusan | length')"
check_eq "S21 status pengajuan balapan Disetujui" "Disetujui" "$(jqget '.data.status')"

# --- Balapan checkout: tepat satu BAST terbit ---
req POST /items "$BAGAS" "$(printf '%s' "$ITEM21" | jq -c '.nomor_seri="SN-S21-002"')"
check_eq "S21 buat barang balapan checkout → 201" "201" "$CODE"
IT22_ID="$(jqget '.data.id')"; IT22_KODE="$(jqget '.data.kode')"
upload "$BAGAS" items "$IT22_KODE" foto_label "$IT22_KODE" "$TMP/foto.jpg" >/dev/null
req POST "/items/$IT22_ID/label/verify" "$BAGAS" '{}'
check_eq "S21 verifikasi label barang checkout → 200 Siap Digunakan" "Siap Digunakan" "$(jqget '.data.status')"
req POST /loans "$RIZKY" "{\"item_id\":$IT22_ID,\"peminjam\":\"Rizky Pratama\",\"unit_peminjam\":\"Operasional\",\"tanggal_kembali\":\"2026-11-20\",\"keperluan\":\"uji checkout paralel S21\"}"
check_eq "S21 pengajuan pinjaman balapan → 201" "201" "$CODE"
LN21="$(jqget '.data.id')"
req POST "/loans/$LN21/approve" "$DEWI" '{"setuju":true,"catatan":"silakan"}'
check_eq "S21 pinjaman balapan disetujui → 200" "200" "$CODE"
upload "$BAGAS" items "$IT22_KODE" foto_keluar "$IT22_KODE" "$TMP/foto.jpg" >/dev/null
curl -s -X POST "$API/loans/$LN21/checkout" -H "Authorization: Bearer $BAGAS" -H 'Content-Type: application/json' -d '{}' -o "$TMP/co21A.json" -w '%{http_code}\n' > "$TMP/co21A.code" &
P22A=$!
curl -s -X POST "$API/loans/$LN21/checkout" -H "Authorization: Bearer $BAGAS" -H 'Content-Type: application/json' -d '{}' -o "$TMP/co21B.json" -w '%{http_code}\n' > "$TMP/co21B.code" &
P22B=$!
wait $P22A $P22B
KODE22="$(cat "$TMP/co21A.code" "$TMP/co21B.code" | sort | tr '\n' ' ')"
check_eq "S21 checkout paralel: tepat satu 200 + satu 422 (bukan 500)" "200 422 " "$KODE22"
req GET /basts "$BAGAS"
check_eq "S21 BAST untuk barang balapan checkout tepat 1" "1" "$(jqget "[.data[] | select(.item_id==$IT22_ID)] | length")"
req GET "/loans/$LN21" "$BAGAS"
check_eq "S21 status pinjaman balapan Dipinjam" "Dipinjam" "$(jqget '.data.peminjaman.status')"

# =============================================================================
section "S22 — Probe API menyeluruh: konsistensi 404, validasi rujukan & anti-terkunci (2026-10-28)"
# =============================================================================
# Mengunci temuan probe API menyeluruh (±370 skenario di luar regresi):
# jalur AKSI pada sumber daya yang tidak ada dulu menjawab 422 (atau
# sukses palsu 200 pada master) sementara GET menjawab 404; beberapa
# rujukan yatim & duplikat lolos; keputusan tanpa field setuju tercatat
# sebagai penolakan; Owner aktif terakhir bisa dinonaktifkan.

# --- Sumber daya tidak ada pada jalur aksi → 404 konsisten ---
req POST /loans/999999/checkout "$BAGAS" '{}'
check_eq "S22 checkout pinjaman tak ada → 404" "404" "$CODE"
req POST /approvals/999999/decide "$SA" '{"setuju":true}'
check_eq "S22 decide pengajuan tak ada → 404" "404" "$CODE"
req POST /mutations/999999/execute "$BAGAS" '{}'
check_eq "S22 eksekusi mutasi tak ada → 404" "404" "$CODE"
req POST /maintenance/999999/close "$BAGAS" '{"biaya":1000}'
check_eq "S22 tutup tiket tak ada → 404" "404" "$CODE"
req POST /opname/999999/mark "$ANDI" '{"item_id":1,"hasil":"Ditemukan"}'
check_eq "S22 tandai opname tak ada → 404" "404" "$CODE"
req GET "/scan?kode=KODE-S22-NGAWUR" "$SA"
check_eq "S22 scan kode tak dikenal → 404" "404" "$CODE"
req POST /scan/lapor-rusak "$RIZKY" '{"kode":"KODE-S22-NGAWUR","catatan":"x"}'
check_eq "S22 lapor rusak kode tak dikenal → 404" "404" "$CODE"
req POST /goods-receipts/999999/register "$BAGAS" "$REG"
check_eq "S22 registrasi GR tak ada → 404" "404" "$CODE"
req POST /items/999999/label/verify "$BAGAS" '{}'
check_eq "S22 verifikasi label item tak ada → 404" "404" "$CODE"
req PUT /users/999999 "$SA" '{"nama":"X","peran":"Pegawai"}'
check_eq "S22 ubah pengguna tak ada → 404" "404" "$CODE"
req PUT /roles/PeranNgawurS22/permissions "$SA" '{"izin":["menu.dashboard"]}'
check_eq "S22 ubah izin peran tak ada → 404" "404" "$CODE"
req DELETE /roles/PeranNgawurS22 "$SA"
check_eq "S22 hapus peran tak ada → 404" "404" "$CODE"
req POST /notifications/999999/read "$SA" '{}'
check_eq "S22 tandai notifikasi tak ada → 404" "404" "$CODE"

# --- Master: hapus/ubah id tak ada → 404 (bukan sukses palsu) ---
req DELETE /master/categories/999999 "$BAGAS"
check_eq "S22 hapus kategori tak ada → 404" "404" "$CODE"
req DELETE /master/vendors/999999 "$BAGAS"
check_eq "S22 hapus vendor tak ada → 404" "404" "$CODE"
req DELETE /master/units/999999 "$BAGAS"
check_eq "S22 hapus unit tak ada → 404" "404" "$CODE"
req DELETE /master/buildings/999999 "$BAGAS"
check_eq "S22 hapus gedung tak ada → 404" "404" "$CODE"
req DELETE /master/stocks/999999 "$BAGAS"
check_eq "S22 hapus stok tak ada → 404" "404" "$CODE"
req DELETE /master/warehouses/999999 "$BAGAS"
check_eq "S22 hapus gudang tak ada → 404" "404" "$CODE"
req PUT /master/vendors/999999 "$BAGAS" '{"nama":"X"}'
check_eq "S22 ubah vendor tak ada → 404" "404" "$CODE"

# --- Master: duplikat nama/kode → 422 di semua entitas ---
req POST /master/vendors "$BAGAS" '{"nama":"Vendor S22"}'
check_eq "S22 buat vendor → 201" "201" "$CODE"
V22_ID="$(jqget '.data.id')"
req POST /master/vendors "$BAGAS" '{"nama":"Vendor S22"}'
check_eq "S22 vendor duplikat → 422" "422" "$CODE"
req DELETE "/master/vendors/$V22_ID" "$BAGAS"
check_eq "S22 hapus vendor bebas → 200" "200" "$CODE"
req POST /master/units "$BAGAS" '{"nama":"Unit S22"}'
U22_ID="$(jqget '.data.id')"
req POST /master/units "$BAGAS" '{"nama":"Unit S22"}'
check_eq "S22 unit duplikat → 422" "422" "$CODE"
req DELETE "/master/units/$U22_ID" "$BAGAS"
req POST /master/buildings "$BAGAS" '{"nama":"Gedung S22"}'
B22_ID="$(jqget '.data.id')"
req POST /master/buildings "$BAGAS" '{"nama":"Gedung S22"}'
check_eq "S22 gedung duplikat → 422" "422" "$CODE"
req DELETE "/master/buildings/$B22_ID" "$BAGAS"
req POST /master/warehouses "$BAGAS" '{"kode":"gudang-s22","nama":"Gudang S22"}'
W22_ID="$(jqget '.data.id')"
req POST /master/warehouses "$BAGAS" '{"kode":"gudang-s22","nama":"Gudang S22 Lagi"}'
check_eq "S22 gudang kode duplikat → 422 (bukan 500)" "422" "$CODE"
req DELETE "/master/warehouses/$W22_ID" "$BAGAS"

# --- Pengguna: rujukan unit & format email ---
req POST /users "$SA" '{"nama":"Uji Unit","email":"uji-unit-s22@inventrack.local","kata_sandi":"inventrack123","peran":"Pegawai","unit_id":999999}'
check_eq "S22 pengguna unit tak ada → 422" "422" "$CODE"
req POST /users "$SA" '{"nama":"Uji Email","email":"bukan-email","kata_sandi":"inventrack123","peran":"Pegawai","unit_id":5}'
check_eq "S22 pengguna email tak sah → 422" "422" "$CODE"

# --- GR serba nol tertolak walau gerbang foto terpenuhi ---
upload "$BAGAS" goods_receipts PO-S22-NOL foto_penerimaan "" "$TMP/foto.jpg" >/dev/null
upload "$BAGAS" goods_receipts PO-S22-NOL surat_jalan "" "$TMP/dok.pdf" >/dev/null
req POST /goods-receipts "$BAGAS" '{"no_po":"PO-S22-NOL","pengirim":"PT Uji","nama_barang":"Kertas A4 80 gsm","kategori":"ATK & Habis Pakai","jenis":"habis_pakai","kode_stok":"HP-ATK-001","gudang_kode":"gudang-pusat","jumlah_dipesan":10,"jumlah_diterima":0,"jumlah_ditolak":0}'
check_eq "S22 GR diterima 0 + ditolak 0 → 422" "422" "$CODE"
check_contains "S22 pesan GR nol menyebut sebabnya" "$BODY" "sama-sama nol"

# --- Nomor seri duplikat tertolak ---
req GET /items "$BAGAS"
LOK22="$(jqget '.data[0].lokasi_kode')"
ITEM22="{\"nama\":\"Barang Uji S22 Seri\",\"kategori\":\"Elektronik & IT\",\"merk\":\"Uji\",\"lokasi_kode\":\"$LOK22\",\"penanggung_jawab\":\"Bagas Saputra\",\"kondisi\":\"Baik\",\"nilai_perolehan\":100000,\"tahun_perolehan\":2026,\"sumber_perolehan\":\"Pembelian 2026\",\"nomor_seri\":\"SN-S22-001\",\"keadaan_seri\":\"ya\",\"foto_keseluruhan\":true,\"foto_nameplate\":true,\"status_faktur\":\"ada\"}"
req POST /items "$BAGAS" "$ITEM22"
check_eq "S22 buat barang seri SN-S22-001 → 201" "201" "$CODE"
IT22S_ID="$(jqget '.data.id')"; IT22S_KODE="$(jqget '.data.kode')"
req POST /items "$BAGAS" "$ITEM22"
check_eq "S22 nomor seri duplikat → 422" "422" "$CODE"

# --- Keputusan tanpa field setuju → 400 (bukan penolakan diam-diam) ---
upload "$BAGAS" items "$IT22S_KODE" foto_kondisi_terakhir "$IT22S_KODE" "$TMP/foto.jpg" >/dev/null
req POST /disposals "$BAGAS" "{\"item_id\":$IT22S_ID,\"alasan\":\"Usang\",\"keterangan\":\"uji S22 setuju wajib\"}"
APR22_ID="$(jqget '.data.pengajuan_id')"
req POST "/approvals/$APR22_ID/decide" "$DEWI" '{"catatan":"tanpa keputusan"}'
check_eq "S22 decide tanpa setuju → 400" "400" "$CODE"
req GET "/approvals/$APR22_ID" "$SA"
check_eq "S22 pengajuan tetap Menunggu (tidak tertolak diam-diam)" "Menunggu" "$(jqget '.data.status')"
req POST "/approvals/$APR22_ID/decide" "$DEWI" '{"setuju":false,"catatan":"ditolak beralasan S22"}'
check_eq "S22 decide setuju=false eksplisit → 200 Ditolak" "Ditolak" "$(jqget '.data.status')"

# --- Satu barang tidak masuk dua batch mutasi berjalan ---
ITEM22B="{\"nama\":\"Barang Uji S22 Mutasi\",\"kategori\":\"Elektronik & IT\",\"merk\":\"Uji\",\"lokasi_kode\":\"$LOK22\",\"penanggung_jawab\":\"Bagas Saputra\",\"kondisi\":\"Baik\",\"nilai_perolehan\":100000,\"tahun_perolehan\":2026,\"sumber_perolehan\":\"Pembelian 2026\",\"nomor_seri\":\"SN-S22-002\",\"keadaan_seri\":\"ya\",\"foto_keseluruhan\":true,\"foto_nameplate\":true,\"status_faktur\":\"ada\"}"
req POST /items "$BAGAS" "$ITEM22B"
IT22M_ID="$(jqget '.data.id')"
TUJ22="r-keuangan"
[ "$LOK22" = "r-keuangan" ] && TUJ22="gudang-pusat"
req POST /mutations "$BAGAS" "{\"judul\":\"Batch S22 satu\",\"lokasi_tujuan_kode\":\"$TUJ22\",\"jadwal\":\"2026-10-29\",\"item_ids\":[$IT22M_ID]}"
check_eq "S22 batch mutasi pertama → 201" "201" "$CODE"
req POST /mutations "$BAGAS" "{\"judul\":\"Batch S22 dua\",\"lokasi_tujuan_kode\":\"$TUJ22\",\"jadwal\":\"2026-10-29\",\"item_ids\":[$IT22M_ID]}"
check_eq "S22 barang sama di batch aktif kedua → 422" "422" "$CODE"

# --- Bukti: ref_tipe & jenis di luar katalog → 422 ---
upload "$BAGAS" items INV-ELK-0001 jenis_ngawur INV-ELK-0001 "$TMP/foto.jpg"
check_eq "S22 unggah jenis bukti tak dikenal → 422" "422" "$CODE"
upload "$BAGAS" ngawur INV-ELK-0001 foto_label INV-ELK-0001 "$TMP/foto.jpg"
check_eq "S22 unggah ref_tipe tak dikenal → 422" "422" "$CODE"

# --- Tipe konten salah → 415 ---
CT22="$(curl -s -o /dev/null -w '%{http_code}' -X POST "$API/auth/login" -H 'Content-Type: text/plain' -d '{"email":"bagas@inventrack.local","kata_sandi":"inventrack123"}')"
check_eq "S22 login berlabel text/plain → 415" "415" "$CT22"

# --- Anti-terkunci: Owner aktif terakhir tidak bisa dinonaktifkan/diturunkan ---
req GET /users "$SA"
SA_ID="$(printf '%s' "$BODY" | jq -r '.data[] | select(.email=="superadmin@inventrack.local") | .id')"
SA2_ID="$(printf '%s' "$BODY" | jq -r '.data[] | select(.email=="sa2@inventrack.local") | .id')"
req PUT "/users/$SA2_ID" "$SA" '{"nama":"Owner Kedua","peran":"Owner","aktif":false}'
check_eq "S22 nonaktifkan Owner kedua (masih ada Owner utama) → 200" "200" "$CODE"
req PUT "/users/$SA_ID" "$SA" '{"nama":"Administrator Sistem","peran":"Owner","aktif":false}'
check_eq "S22 nonaktifkan Owner aktif terakhir → 422 anti-terkunci" "422" "$CODE"
req PUT "/users/$SA_ID" "$SA" '{"nama":"Administrator Sistem","peran":"Pegawai","aktif":true}'
check_eq "S22 turunkan peran Owner aktif terakhir → 422 anti-terkunci" "422" "$CODE"
req GET /users "$SA"
check_eq "S22 Owner utama tetap aktif & bekerja" "200" "$CODE"


# =============================================================================
section "S23 — SaaS Fase 1: pendaftaran, isolasi tenant, Master & kunci langganan"
# =============================================================================
# Perusahaan B mendaftar sendiri: company + peran bawaan + Owner +
# langganan TRIAL 30 hari lahir dalam satu transaksi, token dibalas
# (auto-login). Semua data B harus terisolasi dari tenant 1 (A).
req POST /auth/register "" '{"nama_perusahaan":"PT Uji Beta","nama":"Bella Uji","email":"ownerb@uji.local","kata_sandi":"inventrack123"}'
check_eq "S23 register perusahaan B → 201" "201" "$CODE"
OB="$(jqget '.data.token // empty')"
if [ -n "$OB" ]; then ok "S23 register membalas token (auto-login)"; else fail "S23 register membalas token (auto-login)"; fi
check_eq "S23 profil register memuat perusahaan B" "PT Uji Beta" "$(jqget '.data.user.perusahaan.nama')"
check_eq "S23 langganan awal B = trial" "trial" "$(jqget '.data.user.langganan.status_efektif')"
check_eq "S23 sisa trial B = 30 hari" "30" "$(jqget '.data.user.langganan.sisa_hari')"

req GET /auth/me "$OB"
check_eq "S23 /auth/me B jenis_akun tenant" "tenant" "$(jqget '.data.jenis_akun')"
check_eq "S23 /auth/me B perusahaan PT Uji Beta" "PT Uji Beta" "$(jqget '.data.perusahaan.nama')"
req GET /items "$OB"
check_eq "S23 daftar barang B masih kosong (isolasi)" "0" "$(jqget '.data | length')"

# B menyiapkan master minimal miliknya lalu membuat barangnya sendiri.
req POST /master/units "$OB" '{"nama":"Unit Uji B"}'
check_eq "S23 Owner B membuat unit → 201" "201" "$CODE"
UNIT_B="$(jqget '.data.id')"
req POST /master/categories "$OB" '{"nama":"Kategori Uji B","prefiks_kode":"UJB","umur_ekonomis_tahun":4}'
check_eq "S23 Owner B membuat kategori → 201" "201" "$CODE"
req POST /master/warehouses "$OB" "{\"kode\":\"gudang-b\",\"nama\":\"Gudang Uji B\",\"alamat\":\"Area Uji B\",\"unit_id\":$UNIT_B}"
check_eq "S23 Owner B membuat gudang → 201" "201" "$CODE"
ITEM_B="{\"nama\":\"Barang Milik B\",\"kategori\":\"Kategori Uji B\",\"merk\":\"Uji\",\"lokasi_kode\":\"gudang-b\",\"penanggung_jawab\":\"Bella Uji\",\"kondisi\":\"Baik\",\"nilai_perolehan\":500000,\"tahun_perolehan\":2026,\"sumber_perolehan\":\"Pembelian 2026\",\"nomor_seri\":\"SN-B-001\",\"keadaan_seri\":\"ya\",\"foto_keseluruhan\":true,\"foto_nameplate\":true,\"status_faktur\":\"ada\"}"
req POST /items "$OB" "$ITEM_B"
check_eq "S23 Owner B membuat barang di perusahaannya → 201" "201" "$CODE"
ITEM_B_ID="$(jqget '.data.id')"
ITEM_B_KODE="$(jqget '.data.kode')"
req GET /items "$OB"
check_eq "S23 daftar barang B kini berisi tepat barangnya" "1" "$(jqget '.data | length')"

# Isolasi dua arah: A tidak melihat barang B, B tidak melihat barang A.
req GET "/items/$ITEM_B_ID" "$SA"
check_eq "S23 token A mengambil barang B → 404" "404" "$CODE"
req GET "/items/1" "$OB"
check_eq "S23 token B mengambil barang A (id 1) → 404" "404" "$CODE"
req GET "/scan?kode=INV-ELK-0001" "$OB"
check_eq "S23 token B memindai kode aset A → 404" "404" "$CODE"

# Pengguna & peran B hanya berisi milik B.
req GET /users "$OB"
check_eq "S23 daftar pengguna B hanya berisi Owner B" "1" "$(jqget '.data | length')"
check_eq "S23 pengguna B adalah ownerb@uji.local" "ownerb@uji.local" "$(jqget '.data[0].email')"
req GET /roles "$OB"
check_eq "S23 peran bawaan B = 6 peran" "6" "$(jqget '.data.peran | length')"
check_contains "S23 peran B memuat Owner" "$BODY" "\"nama\":\"Owner\""

# Pengaturan per-tenant: org.nama B berubah, A tidak ikut berubah.
req GET /settings "$OB"
check_eq "S23 org.nama awal B = nama perusahaannya" "PT Uji Beta" "$(jqget '.data[] | select(.kunci=="org.nama") | .nilai')"
req PUT /settings "$OB" '{"org.nama":"PT Uji Beta Sejahtera"}'
check_eq "S23 Owner B mengubah org.nama → 200" "200" "$CODE"
req GET /settings "$SA"
check_eq "S23 org.nama A tetap PT Nusantara Karya" "PT Nusantara Karya" "$(jqget '.data[] | select(.kunci=="org.nama") | .nilai')"

# Akun Master: ditolak dari data tenant, diterima di area Master.
MASTER_T="$(login master@inventrack.local)"
if [ -n "$MASTER_T" ]; then ok "S23 akun Master bisa login"; else fail "S23 akun Master bisa login"; fi
req GET /auth/me "$MASTER_T"
check_eq "S23 /auth/me Master jenis_akun master" "master" "$(jqget '.data.jenis_akun')"
req GET /items "$MASTER_T"
check_eq "S23 token Master ke endpoint tenant → 403" "403" "$CODE"
check_contains "S23 pesan 403 Master jelas" "$BODY" "Akun Master tidak mengakses data perusahaan"
req GET /master/ringkasan "$MASTER_T"
check_eq "S23 Master membaca ringkasan platform → 200" "200" "$CODE"
check_eq "S23 ringkasan memuat 2 perusahaan" "2" "$(jqget '.data.total_perusahaan')"
check_eq "S23 ringkasan memuat 1 perusahaan trial (B)" "1" "$(jqget '.data.trial')"
req GET /master/ringkasan "$SA"
check_eq "S23 token tenant ke /master/ringkasan → 403" "403" "$CODE"

# Email unik global.
req POST /auth/register "" '{"nama_perusahaan":"PT Peniru","nama":"Peniru","email":"ownerb@uji.local","kata_sandi":"inventrack123"}'
check_eq "S23 register email yang sama dua kali → 409" "409" "$CODE"

# Paket langganan terbaca tenant (dasar halaman /langganan).
req GET /billing/paket "$SA"
check_eq "S23 GET /billing/paket → 200 dengan 3 paket bawaan" "3" "$(jqget '.data | length')"
check_contains "S23 paket memuat Paket 1 Tahun" "$BODY" "Paket 1 Tahun"

# Kunci langganan: masa berakhir B digeser ke masa lalu lewat SQL uji —
# API tenant B menjawab 402 berkode, tetapi /auth/me & /billing/paket
# (allowlist) tetap 200. Tenant A tidak ikut terkunci.
MYSQL_BIN="$(command -v mysql || echo "$HOME/mysql/bin/mysql")"
"$MYSQL_BIN" -h127.0.0.1 -uinventrack -pinventrack inventrack_test -N -e \
  "UPDATE subscriptions SET berakhir = DATE_FORMAT(DATE_SUB(NOW(), INTERVAL 1 DAY), '%Y-%m-%d %H:%i:%s') WHERE company_id = (SELECT id FROM companies WHERE nama = 'PT Uji Beta')" 2>/dev/null
req GET /items "$OB"
check_eq "S23 langganan berakhir: GET /items B → 402" "402" "$CODE"
check_contains "S23 respons 402 berkode LANGGANAN_BERAKHIR" "$BODY" "LANGGANAN_BERAKHIR"
req GET /auth/me "$OB"
check_eq "S23 terkunci: /auth/me B tetap 200" "200" "$CODE"
check_eq "S23 terkunci: status efektif B = kedaluwarsa" "kedaluwarsa" "$(jqget '.data.langganan.status_efektif')"
req GET /billing/paket "$OB"
check_eq "S23 terkunci: /billing/paket B tetap 200" "200" "$CODE"
req GET /items "$SA"
check_eq "S23 tenant A tidak ikut terkunci → 200" "200" "$CODE"

# Pembersihan S23: data perusahaan B dihapus lagi lewat SQL agar
# reset di akhir skrip (migrasi TURUN 000007) tidak tersangkut
# indeks unik global lama — down migrasi memang didokumentasikan
# gagal bila data multi-tenant duplikat masih ada.
CID_B="$("$MYSQL_BIN" -h127.0.0.1 -uinventrack -pinventrack inventrack_test -N -e \
  "SELECT id FROM companies WHERE nama = 'PT Uji Beta'" 2>/dev/null)"
if [ -n "$CID_B" ]; then
  "$MYSQL_BIN" -h127.0.0.1 -uinventrack -pinventrack inventrack_test -e \
    "DELETE rp FROM role_permissions rp JOIN roles r ON r.id = rp.role_id WHERE r.company_id = $CID_B" 2>/dev/null
  TABEL_B="$("$MYSQL_BIN" -h127.0.0.1 -uinventrack -pinventrack inventrack_test -N -e \
    "SELECT table_name FROM information_schema.columns WHERE table_schema = 'inventrack_test' AND column_name = 'company_id' AND table_name NOT IN ('users','subscriptions','companies')" 2>/dev/null)"
  for t in $TABEL_B; do
    "$MYSQL_BIN" -h127.0.0.1 -uinventrack -pinventrack inventrack_test -e \
      "DELETE FROM $t WHERE company_id = $CID_B" 2>/dev/null
  done
  "$MYSQL_BIN" -h127.0.0.1 -uinventrack -pinventrack inventrack_test -e \
    "DELETE FROM users WHERE company_id = $CID_B; DELETE FROM subscriptions WHERE company_id = $CID_B; DELETE FROM companies WHERE id = $CID_B" 2>/dev/null
fi

# =============================================================================
section "S24 — SaaS Fase 2: pengaturan platform, checkout & webhook Midtrans"
# =============================================================================
# Alur yang dikunci di sini (semua terverifikasi manual lebih dulu):
# Master mengisi kunci DUMMY sandbox → GET ter-masking (teks penuh
# TIDAK PERNAH muncul) → checkout Owner menembak Midtrans sandbox
# dengan kredensial dummy: dari VM uji gerbang Midtrans tidak
# terjangkau klien Go dalam batas waktu (curl pun ±22 dtk), jadi
# hasil terkendali yang benar adalah 502 berpesan ramah + payment
# tercatat "gagal" — BUKAN 500 bocor. Pelunasan kemudian dibuktikan
# lewat SIMULASI WEBHOOK bertanda tangan sah (signature dihitung
# dengan kunci dummy yang sama persis seperti Midtrans asli).
SK24="SB-Mid-server-DUMMYs24"
CK24="SB-Mid-client-DUMMYs24"
MASTER_T="$(login master@inventrack.local)"

req PUT /master/pengaturan "$SA" "{\"midtrans_server_key\":\"$SK24\"}"
check_eq "S24 token tenant PUT /master/pengaturan → 403" "403" "$CODE"
req PUT /master/pengaturan "$MASTER_T" "{\"midtrans_server_key\":\"$SK24\",\"midtrans_client_key\":\"$CK24\",\"midtrans_mode\":\"sandbox\"}"
check_eq "S24 Master menyimpan kunci dummy → 200" "200" "$CODE"
check_eq "S24 mode tersimpan sandbox" "sandbox" "$(jqget '.data.midtrans_mode')"
check_eq "S24 server key ditandai diatur" "true" "$(jqget '.data.midtrans_server_key.diatur')"
check_contains "S24 ekor server key tampil ter-masking" "$BODY" "s24"
check_not_contains "S24 respons PUT TIDAK memuat teks penuh server key" "$BODY" "$SK24"
check_not_contains "S24 respons PUT TIDAK memuat teks penuh client key" "$BODY" "$CK24"
req GET /master/pengaturan "$MASTER_T"
check_eq "S24 GET pengaturan Master → 200" "200" "$CODE"
check_not_contains "S24 respons GET TIDAK memuat teks penuh server key" "$BODY" "$SK24"
req PUT /master/pengaturan "$MASTER_T" '{"midtrans_mode":"live"}'
check_eq "S24 mode Midtrans tak sah → 422" "422" "$CODE"
req GET /platform/public-config "$SA"
check_eq "S24 public-config: Midtrans terkonfigurasi" "true" "$(jqget '.data.midtrans_terkonfigurasi')"
check_eq "S24 public-config: client key publik terbaca utuh" "$CK24" "$(jqget '.data.midtrans_client_key')"
check_not_contains "S24 public-config TIDAK memuat server key" "$BODY" "$SK24"
req GET /platform/public-config ""
# PENYESUAIAN FASE 4: endpoint ini DIBUKA PUBLIK (tombol Google di
# /login & /daftar harus membaca status konfigurasi SEBELUM sesi
# ada; semua nilai di dalamnya memang publik menurut desain —
# client key Snap & client id Google — sedangkan server key tetap
# TIDAK pernah ikut). Dulu diasertikan 401; kini 200 + negatif
# server key dipertahankan.
check_eq "S24 public-config tanpa token → 200 (dibuka publik di Fase 4)" "200" "$CODE"
check_eq "S24 public-config anonim: Midtrans tetap terkonfigurasi" "true" "$(jqget '.data.midtrans_terkonfigurasi')"
check_not_contains "S24 public-config anonim TIDAK memuat server key" "$BODY" "$SK24"

# Perusahaan A: trial berjalan → checkout → webhook settlement →
# langganan berbayar MENUMPUK dari akhir trial (bukan dari sekarang).
req POST /auth/register "" '{"nama_perusahaan":"PT Uji Bayar","nama":"Bima Bayar","email":"ownerbayar@uji.local","kata_sandi":"inventrack123"}'
check_eq "S24 register perusahaan A → 201" "201" "$CODE"
OA24="$(jqget '.data.token // empty')"
req GET /billing/paket "$OA24"
PLAN24_ID="$(jqget '.data[0].id')"
PLAN24_HARGA="$(jqget '.data[0].harga')"
req GET /billing/status "$OA24"
check_eq "S24 status billing A: jenis trial" "trial" "$(jqget '.data.langganan.jenis')"
TRIAL_END_A="$(jqget '.data.langganan.berakhir')"
req POST /billing/checkout "$OA24" "{\"plan_id\":$PLAN24_ID}"
check_eq "S24 checkout A kunci dummy → 502 ramah terkendali" "502" "$CODE"
check_contains "S24 pesan 502 menyatakan pembayaran belum berhasil" "$BODY" "belum berhasil"
check_not_contains "S24 pesan 502 tidak membocorkan server key" "$BODY" "$SK24"
req GET /billing/status "$OA24"
check_eq "S24 payment A tercatat walau Snap gagal" "1" "$(jqget '.data.riwayat_pembayaran | length')"
check_eq "S24 payment A berstatus gagal" "gagal" "$(jqget '.data.riwayat_pembayaran[0].status')"
ORDER_A="$(jqget '.data.riwayat_pembayaran[0].order_id')"
case "$ORDER_A" in SUB-*) ok "S24 order_id A berpola SUB-…";; *) fail "S24 order_id A berpola SUB-… — aktual [$ORDER_A]";; esac

webhook() { # order_id gross_amount ok|salah -> CODE/BODY terisi
  local oid="$1" gross="$2" mode="${3:-ok}" sig
  if [ "$mode" = "ok" ]; then
    sig="$(python3 -c "import hashlib,sys;print(hashlib.sha512((sys.argv[1]+'200'+sys.argv[2]+sys.argv[3]).encode()).hexdigest())" "$oid" "$gross" "$SK24")"
  else
    sig="$(python3 -c "import hashlib;print(hashlib.sha512(b'benar-benar-salah').hexdigest())")"
  fi
  req POST /webhooks/midtrans "" "{\"order_id\":\"$oid\",\"status_code\":\"200\",\"gross_amount\":\"$gross\",\"signature_key\":\"$sig\",\"transaction_status\":\"settlement\",\"fraud_status\":\"accept\",\"payment_type\":\"bank_transfer\"}"
}

webhook "$ORDER_A" "${PLAN24_HARGA}.00" salah
check_eq "S24 webhook signature salah → 403" "403" "$CODE"
req GET /billing/status "$OA24"
check_eq "S24 signature salah: payment A tetap gagal (tidak lunas)" "gagal" "$(jqget '.data.riwayat_pembayaran[0].status')"

webhook "$ORDER_A" "${PLAN24_HARGA}.00" ok
check_eq "S24 webhook settlement signature sah → 200" "200" "$CODE"
req GET /billing/status "$OA24"
check_eq "S24 payment A menjadi lunas" "lunas" "$(jqget '.data.riwayat_pembayaran[0].status')"
[ -n "$(jqget '.data.riwayat_pembayaran[0].paid_at')" ] && ok "S24 paid_at A terisi" || fail "S24 paid_at A terisi"
check_eq "S24 langganan A menjadi berbayar" "berbayar" "$(jqget '.data.langganan.jenis')"
check_eq "S24 langganan A memuat nama paket" "Paket 1 Bulan" "$(jqget '.data.langganan.nama_paket')"
END_A1="$(jqget '.data.langganan.berakhir')"
MULAI_A="$(jqget '.data.langganan.mulai')"
[ -n "$(jqget '.data.riwayat_langganan[0].payment_id')" ] && ok "S24 riwayat langganan A terhubung ke payment (payment_id terisi)" || fail "S24 riwayat langganan A terhubung ke payment (payment_id terisi)"
SELISIH_A="$(python3 -c "
from datetime import datetime
f='%Y-%m-%d %H:%M:%S'
trial=datetime.strptime('$TRIAL_END_A',f); mulai=datetime.strptime('$MULAI_A',f); akhir=datetime.strptime('$END_A1',f)
hari=(akhir-mulai).days
print('menumpuk-ok' if mulai==trial and 27<=hari<=32 else 'salah')")"
check_eq "S24 periode berbayar A menumpuk dari akhir trial, durasi ≈1 bulan kalender" "menumpuk-ok" "$SELISIH_A"

webhook "$ORDER_A" "${PLAN24_HARGA}.00" ok
check_eq "S24 webhook yang sama dikirim ulang → 200" "200" "$CODE"
req GET /billing/status "$OA24"
check_eq "S24 idempoten: berakhir A TIDAK berubah oleh webhook ulang" "$END_A1" "$(jqget '.data.langganan.berakhir')"

# Perusahaan B: masa trial sudah lampau (terkunci 402) — checkout
# TETAP diizinkan dari allowlist, dan settlement menghitung
# perpanjangan dari SEKARANG, bukan dari tanggal lampau.
req POST /auth/register "" '{"nama_perusahaan":"PT Uji Lampau","nama":"Lala Lampau","email":"ownerlampau@uji.local","kata_sandi":"inventrack123"}'
check_eq "S24 register perusahaan B → 201" "201" "$CODE"
OB24="$(jqget '.data.token // empty')"
"$MYSQL_BIN" -h127.0.0.1 -uinventrack -pinventrack inventrack_test -N -e \
  "UPDATE subscriptions SET berakhir = DATE_FORMAT(DATE_SUB(NOW(), INTERVAL 10 DAY), '%Y-%m-%d %H:%i:%s') WHERE company_id = (SELECT id FROM companies WHERE nama = 'PT Uji Lampau')" 2>/dev/null
req GET /items "$OB24"
check_eq "S24 B kedaluwarsa: GET /items → 402 terkunci" "402" "$CODE"
req POST /billing/checkout "$OB24" "{\"plan_id\":$PLAN24_ID}"
check_eq "S24 B terkunci tetap boleh checkout → 502 terkendali (bukan 402)" "502" "$CODE"
req GET /billing/status "$OB24"
ORDER_B="$(jqget '.data.riwayat_pembayaran[0].order_id')"
webhook "$ORDER_B" "${PLAN24_HARGA}.00" ok
check_eq "S24 webhook settlement B → 200" "200" "$CODE"
req GET /billing/status "$OB24"
END_B="$(jqget '.data.langganan.berakhir')"
check_eq "S24 langganan B menjadi berbayar" "berbayar" "$(jqget '.data.langganan.jenis')"
SISA_B="$(python3 -c "
from datetime import datetime
f='%Y-%m-%d %H:%M:%S'
print((datetime.strptime('$END_B',f)-datetime.now()).days)")"
case "$SISA_B" in 2[7-9]|3[0-2]) ok "S24 berakhir B ≈ sekarang + 1 bulan ($SISA_B hari)";; *) fail "S24 berakhir B ≈ sekarang + 1 bulan — aktual $SISA_B hari";; esac
req GET /items "$OB24"
check_eq "S24 B terbuka lagi setelah lunas → 200" "200" "$CODE"

# Isolasi & izin: status selalu milik sendiri; tanpa billing.kelola → 403.
req GET /billing/status "$OA24"
check_not_contains "S24 status A tidak memuat order_id B" "$BODY" "$ORDER_B"
req POST /billing/checkout "$BAGAS" "{\"plan_id\":$PLAN24_ID}"
check_eq "S24 Admin Inventaris (tanpa billing.kelola) checkout → 403" "403" "$CODE"
req GET /billing/status "$BAGAS"
check_eq "S24 Admin Inventaris GET /billing/status → 403" "403" "$CODE"

# Akhir S24: kredensial dummy DIHAPUS lagi lewat jalur resmi Master
# (menguji hapus_*), checkout sesudahnya → 422 belum dikonfigurasi,
# lalu data perusahaan uji dibersihkan seperti pola S23.
req PUT /master/pengaturan "$MASTER_T" '{"hapus_midtrans_server_key":true,"hapus_midtrans_client_key":true}'
check_eq "S24 Master menghapus kunci dummy → 200" "200" "$CODE"
check_eq "S24 server key kembali belum diatur" "false" "$(jqget '.data.midtrans_server_key.diatur')"
req GET /platform/public-config "$SA"
check_eq "S24 public-config: kembali belum terkonfigurasi" "false" "$(jqget '.data.midtrans_terkonfigurasi')"
req POST /billing/checkout "$OA24" "{\"plan_id\":$PLAN24_ID}"
check_eq "S24 checkout tanpa konfigurasi → 422" "422" "$CODE"
check_contains "S24 pesan 422 belum dikonfigurasi" "$BODY" "belum dikonfigurasi"

bersih_perusahaan() { # nama perusahaan uji -> hapus seluruh datanya
  local cid t
  cid="$("$MYSQL_BIN" -h127.0.0.1 -uinventrack -pinventrack inventrack_test -N -e \
    "SELECT id FROM companies WHERE nama = '$1'" 2>/dev/null)"
  [ -n "$cid" ] || return 0
  "$MYSQL_BIN" -h127.0.0.1 -uinventrack -pinventrack inventrack_test -e \
    "DELETE rp FROM role_permissions rp JOIN roles r ON r.id = rp.role_id WHERE r.company_id = $cid" 2>/dev/null
  TABEL_B="$("$MYSQL_BIN" -h127.0.0.1 -uinventrack -pinventrack inventrack_test -N -e \
    "SELECT table_name FROM information_schema.columns WHERE table_schema = 'inventrack_test' AND column_name = 'company_id' AND table_name NOT IN ('users','subscriptions','companies')" 2>/dev/null)"
  for t in $TABEL_B; do
    "$MYSQL_BIN" -h127.0.0.1 -uinventrack -pinventrack inventrack_test -e \
      "DELETE FROM $t WHERE company_id = $cid" 2>/dev/null
  done
  "$MYSQL_BIN" -h127.0.0.1 -uinventrack -pinventrack inventrack_test -e \
    "DELETE FROM users WHERE company_id = $cid; DELETE FROM subscriptions WHERE company_id = $cid; DELETE FROM companies WHERE id = $cid" 2>/dev/null
}
bersih_perusahaan "PT Uji Bayar"
bersih_perusahaan "PT Uji Lampau"

# =============================================================================
section "S25 — SaaS Fase 3: panel Master penuh (perusahaan, akun, paket, pembayaran)"
# =============================================================================
# Yang dikunci di sini: matriks otorisasi endpoint Master baru
# (tenant 403, tanpa token 401); CRUD paket Master yang tercermin
# ke daftar & harga checkout Owner; guard langganan yang DIPERHALUS
# (suspend menutup billing juga — hanya /auth/me & /tiket bebas,
# kedaluwarsa tetap seperti Fase 1); perpanjangan manual Master
# (bulan & tanggal + validasi 422); nonaktif/aktifkan akun lintas
# perusahaan (token langsung mati; akun Master kebal); ringkasan
# pendapatan dari payment lunas tersimulasi (pola webhook S24).
MASTER_T="$(login master@inventrack.local)"

ENDPOINT25=(
  "GET /master/perusahaan"
  "GET /master/perusahaan/1"
  "POST /master/perusahaan/1/suspend"
  "POST /master/perusahaan/1/aktifkan"
  "POST /master/perusahaan/1/perpanjang"
  "GET /master/akun"
  "POST /master/akun/1/nonaktifkan"
  "POST /master/akun/1/aktifkan"
  "GET /master/paket"
  "POST /master/paket"
  "PUT /master/paket/1"
  "DELETE /master/paket/1"
  "GET /master/pembayaran"
)
for e in "${ENDPOINT25[@]}"; do
  set -- $e
  req "$1" "$2" "$SA" '{}'
  check_eq "S25 tenant Owner $1 $2 → 403" "403" "$CODE"
  req "$1" "$2" "$BAGAS" '{}'
  check_eq "S25 tenant Admin $1 $2 → 403" "403" "$CODE"
  req "$1" "$2" "" '{}'
  check_eq "S25 tanpa token $1 $2 → 401" "401" "$CODE"
done

# Dua perusahaan uji: C untuk paket/pendapatan/akun, D untuk
# suspend & perpanjangan manual.
req POST /auth/register "" '{"nama_perusahaan":"PT Uji Panel","nama":"Panji Panel","email":"ownerpanel@uji.local","kata_sandi":"inventrack123"}'
check_eq "S25 register perusahaan C → 201" "201" "$CODE"
OC25="$(jqget '.data.token // empty')"
req POST /auth/register "" '{"nama_perusahaan":"PT Uji Tangguh","nama":"Tania Tangguh","email":"ownertangguh@uji.local","kata_sandi":"inventrack123"}'
check_eq "S25 register perusahaan D → 201" "201" "$CODE"
OD25="$(jqget '.data.token // empty')"
CID_C="$("$MYSQL_BIN" -h127.0.0.1 -uinventrack -pinventrack inventrack_test -N -e \
  "SELECT id FROM companies WHERE nama = 'PT Uji Panel'" 2>/dev/null)"
CID_D="$("$MYSQL_BIN" -h127.0.0.1 -uinventrack -pinventrack inventrack_test -N -e \
  "SELECT id FROM companies WHERE nama = 'PT Uji Tangguh'" 2>/dev/null)"

# Daftar & detail perusahaan.
req GET "/master/perusahaan?q=Uji%20Panel" "$MASTER_T"
check_eq "S25 daftar perusahaan: cari nama → 200" "200" "$CODE"
check_contains "S25 hasil cari memuat PT Uji Panel" "$BODY" "PT Uji Panel"
check_contains "S25 baris perusahaan memuat email owner" "$BODY" "ownerpanel@uji.local"
req GET "/master/perusahaan?status=trial" "$MASTER_T"
check_contains "S25 saring status trial memuat perusahaan C" "$BODY" "PT Uji Panel"
check_contains "S25 saring status trial memuat perusahaan D" "$BODY" "PT Uji Tangguh"
req GET "/master/perusahaan/$CID_C" "$MASTER_T"
check_eq "S25 detail perusahaan C → 200" "200" "$CODE"
check_eq "S25 detail C: nama perusahaan" "PT Uji Panel" "$(jqget '.data.perusahaan.nama')"
check_eq "S25 detail C: owner email" "ownerpanel@uji.local" "$(jqget '.data.owner.email')"
check_eq "S25 detail C: satu akun (Owner)" "1" "$(jqget '.data.akun | length')"
check_eq "S25 detail C: hitungan barang 0" "0" "$(jqget '.data.hitungan.barang')"
req GET /master/perusahaan/999999 "$MASTER_T"
check_eq "S25 detail perusahaan tak ada → 404" "404" "$CODE"

# Daftar akun lintas perusahaan.
req GET "/master/akun?q=ownerpanel@uji.local" "$MASTER_T"
check_eq "S25 daftar akun: cari email owner C → 200" "200" "$CODE"
check_contains "S25 baris akun memuat nama perusahaannya" "$BODY" "PT Uji Panel"
check_not_contains "S25 daftar akun TIDAK memuat akun Master" "$BODY" "master@inventrack.local"

# Paket: buat → tampil di Owner → ubah harga → checkout membuktikan
# harga baru → settlement (webhook S24) → pendapatan ringkasan.
req POST /master/paket "$MASTER_T" '{"nama":"Paket Uji S25","durasi_bulan":2,"harga":111000,"keterangan":"paket uji fase 3","urutan":9}'
check_eq "S25 Master buat paket uji → 201" "201" "$CODE"
PLAN25_ID="$(jqget '.data.id')"
req GET /billing/paket "$OC25"
check_contains "S25 paket uji tampil di daftar Owner" "$BODY" "Paket Uji S25"
req PUT "/master/paket/$PLAN25_ID" "$MASTER_T" '{"harga":222000}'
check_eq "S25 Master ubah harga paket → 200" "200" "$CODE"
check_eq "S25 harga paket berubah" "222000" "$(jqget '.data.harga')"
SK24="SB-Mid-server-DUMMYs25"
CK24="SB-Mid-client-DUMMYs25"
req PUT /master/pengaturan "$MASTER_T" "{\"midtrans_server_key\":\"$SK24\",\"midtrans_client_key\":\"$CK24\",\"midtrans_mode\":\"sandbox\"}"
check_eq "S25 Master memasang kunci dummy → 200" "200" "$CODE"
req POST /billing/checkout "$OC25" "{\"plan_id\":$PLAN25_ID}"
check_eq "S25 checkout Owner paket uji → 502 terkendali" "502" "$CODE"
req GET /billing/status "$OC25"
ORDER_C="$(jqget '.data.riwayat_pembayaran[0].order_id')"
check_eq "S25 payment checkout memakai HARGA BARU paket" "222000" "$(jqget '.data.riwayat_pembayaran[0].jumlah')"
webhook "$ORDER_C" "222000.00" ok
check_eq "S25 webhook settlement paket uji → 200" "200" "$CODE"
req GET /master/ringkasan "$MASTER_T"
check_eq "S25 ringkasan: total_lunas = payment lunas uji" "222000" "$(jqget '.data.pendapatan.total_lunas')"
check_eq "S25 ringkasan: pendapatan bulan ini sama" "222000" "$(jqget '.data.pendapatan.bulan_ini')"
check_contains "S25 ringkasan: perusahaan uji di pendaftaran terbaru" "$BODY" "PT Uji Panel"
req GET "/master/pembayaran?status=lunas" "$MASTER_T"
check_eq "S25 pembayaran Master saring lunas → 200" "200" "$CODE"
check_contains "S25 daftar pembayaran memuat order perusahaan C" "$BODY" "$ORDER_C"
check_eq "S25 ringkasan pembayaran: total_lunas benar" "222000" "$(jqget '.data.ringkasan.total_lunas')"

# Geser berakhir langganan C ke +3 hari → muncul di berakhir_7_hari.
"$MYSQL_BIN" -h127.0.0.1 -uinventrack -pinventrack inventrack_test -e \
  "UPDATE subscriptions SET berakhir = DATE_FORMAT(DATE_ADD(NOW(), INTERVAL 3 DAY), '%Y-%m-%d %H:%i:%s') WHERE company_id = $CID_C AND status = 'aktif'" 2>/dev/null
req GET /master/ringkasan "$MASTER_T"
check_contains "S25 berakhir_7_hari memuat perusahaan C (+3 hari)" "$BODY" "PT Uji Panel"

# Nonaktifkan paket → hilang dari daftar Owner; hapus paket
# bersejarah → 422; paket tanpa riwayat → terhapus.
req PUT "/master/paket/$PLAN25_ID" "$MASTER_T" '{"aktif":false}'
check_eq "S25 Master nonaktifkan paket uji → 200" "200" "$CODE"
req GET /billing/paket "$OC25"
check_not_contains "S25 paket nonaktif hilang dari daftar Owner" "$BODY" "Paket Uji S25"
req DELETE "/master/paket/$PLAN25_ID" "$MASTER_T"
check_eq "S25 hapus paket bersejarah → 422" "422" "$CODE"
check_contains "S25 pesan penjaga hapus paket" "$BODY" "paket sudah memiliki riwayat"
req POST /master/paket "$MASTER_T" '{"nama":"Paket Singkat S25","durasi_bulan":1,"harga":1000,"urutan":10}'
PLAN25B_ID="$(jqget '.data.id')"
req DELETE "/master/paket/$PLAN25B_ID" "$MASTER_T"
check_eq "S25 hapus paket tanpa riwayat → 200" "200" "$CODE"
req GET /master/paket "$MASTER_T"
check_not_contains "S25 paket tanpa riwayat benar terhapus" "$BODY" "Paket Singkat S25"
req PUT /master/pengaturan "$MASTER_T" '{"hapus_midtrans_server_key":true,"hapus_midtrans_client_key":true}'
check_eq "S25 Master menghapus kunci dummy → 200" "200" "$CODE"

# Akun turunan perusahaan C: dinonaktifkan Master → token mati;
# diaktifkan → pulih. Akun Master kebal (422).
req POST /users "$OC25" '{"nama":"Turunan Panel","email":"turunan@uji.local","kata_sandi":"inventrack123","peran":"Admin Inventaris"}'
check_eq "S25 Owner C membuat akun turunan → 201" "201" "$CODE"
SUB25_ID="$(jqget '.data.id')"
SUB25_T="$(login turunan@uji.local)"
req GET /auth/me "$SUB25_T"
check_eq "S25 token akun turunan awalnya sah → 200" "200" "$CODE"
req POST "/master/akun/$SUB25_ID/nonaktifkan" "$MASTER_T" '{}'
check_eq "S25 Master nonaktifkan akun turunan → 200" "200" "$CODE"
req GET /auth/me "$SUB25_T"
check_eq "S25 token akun yang dinonaktifkan → 401" "401" "$CODE"
req POST "/master/akun/$SUB25_ID/aktifkan" "$MASTER_T" '{}'
check_eq "S25 Master aktifkan kembali akun turunan → 200" "200" "$CODE"
req GET /auth/me "$SUB25_T"
check_eq "S25 token akun pulih setelah diaktifkan → 200" "200" "$CODE"
MASTER_UID="$("$MYSQL_BIN" -h127.0.0.1 -uinventrack -pinventrack inventrack_test -N -e \
  "SELECT id FROM users WHERE email = 'master@inventrack.local'" 2>/dev/null)"
req POST "/master/akun/$MASTER_UID/nonaktifkan" "$MASTER_T" '{}'
check_eq "S25 nonaktifkan akun Master → 422 tertolak" "422" "$CODE"

# Suspend perusahaan D: aplikasi 402 PERUSAHAAN_DISUSP dan billing
# IKUT tertutup (perbedaan Fase 3), /auth/me tetap 200; aktifkan →
# pulih.
req GET /items "$OD25"
check_eq "S25 D awalnya dapat memakai aplikasi → 200" "200" "$CODE"
req POST "/master/perusahaan/$CID_D/suspend" "$MASTER_T" '{"alasan":"uji penangguhan S25"}'
check_eq "S25 Master suspend perusahaan D → 200" "200" "$CODE"
check_eq "S25 status perusahaan D menjadi suspend" "suspend" "$(jqget '.data.status')"
req GET /items "$OD25"
check_eq "S25 D disuspend: GET /items → 402" "402" "$CODE"
check_contains "S25 respons 402 berkode PERUSAHAAN_DISUSP" "$BODY" "PERUSAHAAN_DISUSP"
req GET /billing/status "$OD25"
check_eq "S25 D disuspend: /billing/status IKUT tertutup → 402" "402" "$CODE"
req GET /billing/paket "$OD25"
check_eq "S25 D disuspend: /billing/paket IKUT tertutup → 402" "402" "$CODE"
req GET /auth/me "$OD25"
check_eq "S25 D disuspend: /auth/me tetap 200" "200" "$CODE"
req POST "/master/perusahaan/$CID_D/aktifkan" "$MASTER_T" '{}'
check_eq "S25 Master aktifkan kembali perusahaan D → 200" "200" "$CODE"
req GET /items "$OD25"
check_eq "S25 D pulih setelah diaktifkan → 200" "200" "$CODE"

# Perpanjangan manual: D dibuat kedaluwarsa → masukan tak sah 422 →
# perpanjang 1 bulan (jenis manual, dari sekarang) → tanggal khusus.
"$MYSQL_BIN" -h127.0.0.1 -uinventrack -pinventrack inventrack_test -e \
  "UPDATE subscriptions SET berakhir = DATE_FORMAT(DATE_SUB(NOW(), INTERVAL 5 DAY), '%Y-%m-%d %H:%i:%s') WHERE company_id = $CID_D" 2>/dev/null
req GET /items "$OD25"
check_eq "S25 D kedaluwarsa: GET /items → 402" "402" "$CODE"
req POST "/master/perusahaan/$CID_D/perpanjang" "$MASTER_T" '{}'
check_eq "S25 perpanjang kosong → 422" "422" "$CODE"
req POST "/master/perusahaan/$CID_D/perpanjang" "$MASTER_T" '{"bulan":0}'
check_eq "S25 perpanjang bulan 0 → 422" "422" "$CODE"
req POST "/master/perusahaan/$CID_D/perpanjang" "$MASTER_T" '{"bulan":-3}'
check_eq "S25 perpanjang bulan negatif → 422" "422" "$CODE"
req POST "/master/perusahaan/$CID_D/perpanjang" "$MASTER_T" '{"bulan":1,"tanggal":"2030-01-01"}'
check_eq "S25 perpanjang bulan+tanggal bersamaan → 422" "422" "$CODE"
req POST "/master/perusahaan/$CID_D/perpanjang" "$MASTER_T" '{"bulan":1,"catatan":"perpanjangan uji S25"}'
check_eq "S25 Master perpanjang D 1 bulan → 200" "200" "$CODE"
check_eq "S25 langganan D aktif lagi" "aktif" "$(jqget '.data.langganan.status_efektif')"
SISA_D="$(jqget '.data.langganan.sisa_hari')"
case "$SISA_D" in 2[7-9]|3[0-2]) ok "S25 berakhir D ≈ sekarang + 1 bulan ($SISA_D hari)";; *) fail "S25 berakhir D ≈ sekarang + 1 bulan — aktual $SISA_D hari";; esac
req GET "/master/perusahaan/$CID_D" "$MASTER_T"
check_eq "S25 riwayat langganan D: teratas jenis manual" "manual" "$(jqget '.data.riwayat_langganan[0].jenis')"
req GET /items "$OD25"
check_eq "S25 D terbuka lagi setelah perpanjang → 200" "200" "$CODE"
TANGGAL25="$(date -d '+40 days' +%F)"
"$MYSQL_BIN" -h127.0.0.1 -uinventrack -pinventrack inventrack_test -e \
  "UPDATE subscriptions SET berakhir = DATE_FORMAT(DATE_SUB(NOW(), INTERVAL 5 DAY), '%Y-%m-%d %H:%i:%s') WHERE company_id = $CID_D AND status = 'aktif'" 2>/dev/null
req POST "/master/perusahaan/$CID_D/perpanjang" "$MASTER_T" "{\"tanggal\":\"$TANGGAL25\"}"
check_eq "S25 Master perpanjang D sampai tanggal khusus → 200" "200" "$CODE"
check_contains "S25 berakhir D persis tanggal yang diminta" "$(jqget '.data.langganan.berakhir')" "$TANGGAL25"

# Pembersihan S25: perusahaan uji dibersihkan (payments &
# subscriptions-nya ikut), paket uji kini tanpa rujukan → hapus
# lewat API, dan platform_settings dikosongkan kembali via SQL.
bersih_perusahaan "PT Uji Panel"
bersih_perusahaan "PT Uji Tangguh"
req DELETE "/master/paket/$PLAN25_ID" "$MASTER_T"
check_eq "S25 paket uji terhapus setelah rujukannya dibersihkan" "200" "$CODE"
"$MYSQL_BIN" -h127.0.0.1 -uinventrack -pinventrack inventrack_test -e \
  "DELETE FROM platform_settings" 2>/dev/null
req GET /master/pengaturan "$MASTER_T"
check_eq "S25 platform_settings kembali kosong (server key belum diatur)" "false" "$(jqget '.data.midtrans_server_key.diatur')"

# =============================================================================
section "S26 — SaaS Fase 4: Login dengan Google (alur HTTP)"
# =============================================================================
# Yang dikunci di sini: perilaku HTTP alur OAuth dari VM uji —
# start belum terkonfigurasi → 302 ke /login?error=
# google_belum_diatur; Master memasang kredensial DUMMY →
# /master/pengaturan memuat google_redirect_uri TERHITUNG
# (APP_PUBLIC_URL bawaan server uji = http://localhost:3000) dan
# secret tetap ter-masking; start → 302 ke accounts.google.com
# memuat client_id dummy + redirect_uri + scope + state + prompt;
# callback state rusak → google_state; callback code palsu dengan
# state SAH → google_gagal dan BUKAN 500 (penukaran kode ke Google
# gagal terkendali apa pun sebab jaringannya). Pencocokan pengguna
# & provisioning otomatisnya dibuktikan uji unit Go lewat jahitan
# profil tersimulasi (google_service_test.go) — alur hidup penuh
# butuh Client ID asli + redirect terdaftar di Google Cloud
# Console. Kredensial dummy dibersihkan lagi di akhir seksi.
MASTER_T="$(login master@inventrack.local)"
LOC_S26=""; CODE_S26=""; COOKIE_S26=""
alihkan_cek() { # path -> mengisi LOC_S26, CODE_S26 & COOKIE_S26 (tanpa mengikuti 302)
  local out
  out="$(curl -s -D - -o /dev/null -w '\n%{http_code}' "$API$1")"
  CODE_S26="$(printf '%s' "$out" | tail -n 1)"
  LOC_S26="$(printf '%s' "$out" | tr -d '\r' | awk 'tolower($1)=="location:" {print $2}')"
  COOKIE_S26="$(printf '%s' "$out" | tr -d '\r' | sed -n 's/^[Ss]et-[Cc]ookie: it_gstate=\([^;]*\).*/\1/p' | tail -n 1)"
  # Respons callback mengirim cookie PENGHAPUS (nilai kosong) —
  # jangan timpa tangkapan dari start dengan kekosongan itu.
  [ -n "$COOKIE_S26" ] || COOKIE_S26="${COOKIE_S26_SIMPAN:-}"
  COOKIE_S26_SIMPAN="$COOKIE_S26"
}
alihkan_cek_bercookie() { # path -> callback DENGAN cookie pengikat dari start
  local out
  out="$(curl -s -D - -o /dev/null -w '\n%{http_code}' -H "Cookie: it_gstate=$COOKIE_S26" "$API$1")"
  CODE_S26="$(printf '%s' "$out" | tail -n 1)"
  LOC_S26="$(printf '%s' "$out" | tr -d '\r' | awk 'tolower($1)=="location:" {print $2}')"
}

alihkan_cek /auth/google/start
check_eq "S26 start belum terkonfigurasi → 302" "302" "$CODE_S26"
check_eq "S26 start belum terkonfigurasi → /login?error=google_belum_diatur" \
  "http://localhost:3000/login?error=google_belum_diatur" "$LOC_S26"

req PUT /master/pengaturan "$MASTER_T" '{"google_client_id":"GOOGLE-DUMMY-s26.apps.googleusercontent.com","google_client_secret":"GOCSX-DUMMYs26"}'
check_eq "S26 Master memasang kredensial Google dummy → 200" "200" "$CODE"
req GET /master/pengaturan "$MASTER_T"
check_eq "S26 pengaturan memuat google_redirect_uri efektif" \
  "http://localhost:3000/api/v1/auth/google/callback" "$(jqget '.data.google_redirect_uri')"
check_eq "S26 Google client secret ditandai diatur (ter-masking)" "true" "$(jqget '.data.google_client_secret.diatur')"
check_not_contains "S26 respons pengaturan TIDAK memuat secret Google utuh" "$BODY" "GOCSX-DUMMYs26"
req GET /platform/public-config ""
check_eq "S26 public-config anonim: Google terkonfigurasi" "true" "$(jqget '.data.google_terkonfigurasi')"
check_eq "S26 public-config anonim: client id Google terbaca" \
  "GOOGLE-DUMMY-s26.apps.googleusercontent.com" "$(jqget '.data.google_client_id')"
check_not_contains "S26 public-config anonim TIDAK memuat client secret" "$BODY" "GOCSX-DUMMYs26"

alihkan_cek /auth/google/start
check_eq "S26 start terkonfigurasi → 302" "302" "$CODE_S26"
case "$LOC_S26" in
  https://accounts.google.com/o/oauth2/v2/auth*) ok "S26 start → 302 ke accounts.google.com";;
  *) fail "S26 start → 302 ke accounts.google.com — aktual [$LOC_S26]";;
esac
check_contains "S26 URL Google memuat client_id dummy" "$LOC_S26" "client_id=GOOGLE-DUMMY-s26.apps.googleusercontent.com"
check_contains "S26 URL Google memuat redirect_uri efektif" "$LOC_S26" "redirect_uri=http%3A%2F%2Flocalhost%3A3000%2Fapi%2Fv1%2Fauth%2Fgoogle%2Fcallback"
check_contains "S26 URL Google memuat scope openid email profile" "$LOC_S26" "scope=openid+email+profile"
check_contains "S26 URL Google memuat prompt pilih akun" "$LOC_S26" "prompt=select_account"
STATE26="$(printf '%s' "$LOC_S26" | sed -n 's/.*[?&]state=\([^&]*\).*/\1/p')"
[ -n "$STATE26" ] && ok "S26 URL Google memuat state bertanda tangan" || fail "S26 URL Google memuat state bertanda tangan"
[ -n "$COOKIE_S26" ] && ok "S26 start menanam cookie pengikat state (it_gstate)" || fail "S26 start menanam cookie pengikat state (it_gstate)"

alihkan_cek '/auth/google/callback?code=palsu&state=rusak.total'
check_eq "S26 callback state rusak → 302 (bukan 500)" "302" "$CODE_S26"
check_eq "S26 callback state rusak → /login?error=google_state" \
  "http://localhost:3000/login?error=google_state" "$LOC_S26"
alihkan_cek "/auth/google/callback?code=kode-palsu-s26&state=$STATE26"
check_eq "S26 callback state SAH tanpa cookie pengikat → google_state (anti login-CSRF)" \
  "http://localhost:3000/login?error=google_state" "$LOC_S26"
alihkan_cek_bercookie "/auth/google/callback?code=kode-palsu-s26&state=$STATE26"
check_eq "S26 callback code palsu → 302 (bukan 500)" "302" "$CODE_S26"
check_eq "S26 callback code palsu → /login?error=google_gagal" \
  "http://localhost:3000/login?error=google_gagal" "$LOC_S26"
alihkan_cek '/auth/google/callback?error=access_denied'
check_eq "S26 callback ditolak pengguna di Google → google_gagal" \
  "http://localhost:3000/login?error=google_gagal" "$LOC_S26"

req PUT /master/pengaturan "$MASTER_T" '{"hapus_google_client_id":true,"hapus_google_client_secret":true}'
check_eq "S26 kredensial Google dummy dibersihkan → 200" "200" "$CODE"
req GET /platform/public-config ""
check_eq "S26 public-config anonim: Google kembali belum terkonfigurasi" "false" "$(jqget '.data.google_terkonfigurasi')"
alihkan_cek /auth/google/start
check_eq "S26 start kembali ke google_belum_diatur" \
  "http://localhost:3000/login?error=google_belum_diatur" "$LOC_S26"

# =============================================================================
section "S27 — SaaS Fase 4: tiket pengaduan Owner → Master"
# =============================================================================
# Alur penuh yang dikunci: Owner A membuat tiket → Master
# melihatnya di antrean & ringkasan tiket_terbuka naik → Master
# membalas + kemajuan diproses/50 → Owner membaca status, progres,
# pesan sistem & NOTIFIKASInya → Owner membalas → Master
# menyelesaikan (progres TERPAKSA 100) → Owner menutup → balasan
# sesudah tutup 422 dari kedua sisi. Isolasi & gerbang: perusahaan
# B ke tiket A = 404; Admin Inventaris (tanpa izin tiket) GET
# /tiket = 403; token tenant ke /master/tiket = 403; Owner
# perusahaan KEDALUWARSA tetap POST /tiket 201 (perbaikan
# allowlist jalurBebas Fase 4 — path persis /tiket kini lolos).
MASTER_T="$(login master@inventrack.local)"
SA="$(login superadmin@inventrack.local)"
BAGAS="$(login bagas@inventrack.local)"

req POST /auth/register "" '{"nama_perusahaan":"PT Uji Tiket","nama":"Tito Tiket","email":"ownertiket@uji.local","kata_sandi":"inventrack123"}'
check_eq "S27 register perusahaan A → 201" "201" "$CODE"
OA27="$(jqget '.data.token // empty')"
req POST /auth/register "" '{"nama_perusahaan":"PT Uji Tiket B","nama":"Bara Tiket","email":"ownerb@uji.local","kata_sandi":"inventrack123"}'
check_eq "S27 register perusahaan B → 201" "201" "$CODE"
OB27="$(jqget '.data.token // empty')"

req GET /master/ringkasan "$MASTER_T"
TERBUKA0="$(jqget '.data.tiket_terbuka')"

req POST /tiket "$OA27" '{"kategori":"Teknis","prioritas":"Tinggi","judul":"Uji tiket S27 tombol simpan macet","isi":"Sejak pagi tombol simpan barang tidak merespons sama sekali."}'
check_eq "S27 Owner A buat tiket → 201" "201" "$CODE"
check_eq "S27 tiket baru berstatus baru" "baru" "$(jqget '.data.status')"
check_eq "S27 tiket baru berprogres 0" "0" "$(jqget '.data.progres')"
TID27="$(jqget '.data.id')"

req GET /tiket "$OA27"
check_eq "S27 daftar tiket A memuat tepat tiketnya" "1" "$(jqget '.data.total')"
check_eq "S27 hitungan status A: baru = 1" "1" "$(jqget '.data.hitungan.baru')"
req GET "/tiket/$TID27" "$OA27"
check_eq "S27 detail A memuat pesan pertama dari isi pengaduan" "1" "$(jqget '.data.pesan | length')"
check_eq "S27 pesan pertama bersisi owner" "owner" "$(jqget '.data.pesan[0].sisi')"

req GET "/master/tiket?q=S27" "$MASTER_T"
check_eq "S27 Master menemukan tiket A lewat pencarian" "$TID27" "$(jqget '.data.daftar[0].id')"
check_eq "S27 daftar Master memuat nama perusahaan A" "PT Uji Tiket" "$(jqget '.data.daftar[0].nama_perusahaan')"
req GET /master/ringkasan "$MASTER_T"
check_eq "S27 ringkasan tiket_terbuka naik satu" "$((TERBUKA0 + 1))" "$(jqget '.data.tiket_terbuka')"

req GET /tiket "$BAGAS"
check_eq "S27 Admin Inventaris tanpa izin tiket GET /tiket → 403" "403" "$CODE"
req GET "/tiket/$TID27" "$OB27"
check_eq "S27 perusahaan B membuka tiket A → 404" "404" "$CODE"
req POST "/tiket/$TID27/pesan" "$OB27" '{"isi":"ikut nimbrung"}'
check_eq "S27 perusahaan B membalas tiket A → 404" "404" "$CODE"
req GET /master/tiket "$OA27"
check_eq "S27 token tenant ke /master/tiket → 403" "403" "$CODE"
req GET /master/tiket ""
check_eq "S27 tanpa token ke /master/tiket → 401" "401" "$CODE"

req POST /tiket "$OA27" '{"kategori":"Ngawur","judul":"x","isi":"y"}'
check_eq "S27 kategori tak dikenal → 422" "422" "$CODE"
req POST /tiket "$OA27" '{"kategori":"Teknis","judul":"","isi":"y"}'
check_eq "S27 judul kosong → 422" "422" "$CODE"
req POST /tiket "$OA27" '{"kategori":"Teknis","judul":"tanpa isi"}'
check_eq "S27 isi kosong → 422" "422" "$CODE"

req POST "/master/tiket/$TID27/pesan" "$MASTER_T" '{"isi":"Terima kasih laporannya, kami periksa sekarang."}'
check_eq "S27 Master membalas tiket → 201" "201" "$CODE"
check_eq "S27 balasan Master bersisi master" "master" "$(jqget '.data.sisi')"
req PUT "/master/tiket/$TID27/kemajuan" "$MASTER_T" '{"status":"diproses","progres":50}'
check_eq "S27 Master kemajuan diproses/50 → 200" "200" "$CODE"
check_eq "S27 status tiket menjadi diproses" "diproses" "$(jqget '.data.status')"
check_eq "S27 progres tiket menjadi 50" "50" "$(jqget '.data.progres')"
req PUT "/master/tiket/$TID27/kemajuan" "$MASTER_T" '{"progres":150}'
check_eq "S27 progres di atas 100 → 422" "422" "$CODE"
req PUT "/master/tiket/$TID27/kemajuan" "$MASTER_T" '{}'
check_eq "S27 kemajuan kosong → 422" "422" "$CODE"

req GET "/tiket/$TID27" "$OA27"
check_eq "S27 Owner membaca status diproses" "diproses" "$(jqget '.data.tiket.status')"
check_eq "S27 Owner membaca progres 50" "50" "$(jqget '.data.tiket.progres')"
check_contains "S27 utas Owner memuat pesan sistem kemajuan" "$BODY" "Status diubah menjadi Diproses"
check_contains "S27 utas Owner memuat balasan Master" "$BODY" "kami periksa sekarang"
req GET "/notifications?limit=10" "$OA27"
check_contains "S27 Owner menerima notifikasi kemajuan tiket" "$BODY" "Kemajuan tiket pengaduan"

req POST "/tiket/$TID27/pesan" "$OA27" '{"isi":"Baik, kami tunggu kabar berikutnya."}'
check_eq "S27 Owner membalas → 201" "201" "$CODE"

req PUT "/master/tiket/$TID27/kemajuan" "$MASTER_T" '{"status":"selesai"}'
check_eq "S27 Master menyelesaikan tiket → 200" "200" "$CODE"
check_eq "S27 status menjadi selesai" "selesai" "$(jqget '.data.status')"
check_eq "S27 progres TERPAKSA 100 saat selesai" "100" "$(jqget '.data.progres')"

req POST "/tiket/$TID27/tutup" "$OA27" '{}'
check_eq "S27 Owner menutup tiket selesai → 200" "200" "$CODE"
check_eq "S27 status menjadi ditutup" "ditutup" "$(jqget '.data.status')"
[ -n "$(jqget '.data.ditutup_pada')" ] && ok "S27 ditutup_pada terisi" || fail "S27 ditutup_pada terisi"
req POST "/tiket/$TID27/pesan" "$OA27" '{"isi":"halo, masih di sana?"}'
check_eq "S27 balas tiket ditutup (tenant) → 422" "422" "$CODE"
req POST "/master/tiket/$TID27/pesan" "$MASTER_T" '{"isi":"halo?"}'
check_eq "S27 balas tiket ditutup (Master) → 422" "422" "$CODE"
req POST "/tiket/$TID27/tutup" "$OA27" '{}'
check_eq "S27 menutup ulang tiket ditutup → 422" "422" "$CODE"

req POST /tiket "$OA27" '{"kategori":"Akun","judul":"Tiket kedua S27 uji tutup dini","isi":"Tiket ini belum selesai tetapi dicoba ditutup."}'
check_eq "S27 Owner A buat tiket kedua → 201" "201" "$CODE"
TID27B="$(jqget '.data.id')"
req POST "/tiket/$TID27B/tutup" "$OA27" '{}'
check_eq "S27 menutup tiket yang belum selesai → 422" "422" "$CODE"

# Perusahaan B dibuat kedaluwarsa: aplikasi terkunci (402) TETAPI
# tiket tetap jalan — inilah perbaikan allowlist Fase 4.
"$MYSQL_BIN" -h127.0.0.1 -uinventrack -pinventrack inventrack_test -e \
  "UPDATE subscriptions SET berakhir = DATE_FORMAT(DATE_SUB(NOW(), INTERVAL 1 DAY), '%Y-%m-%d %H:%i:%s') WHERE company_id = (SELECT id FROM companies WHERE nama = 'PT Uji Tiket B')" 2>/dev/null
req GET /items "$OB27"
check_eq "S27 perusahaan B kedaluwarsa: GET /items → 402" "402" "$CODE"
req POST /tiket "$OB27" '{"kategori":"Pembayaran","judul":"Tiket saat kedaluwarsa S27","isi":"Langganan kami berakhir, bagaimana cara memperpanjang?"}'
check_eq "S27 Owner kedaluwarsa tetap POST /tiket → 201" "201" "$CODE"
req GET /tiket "$OB27"
check_eq "S27 Owner kedaluwarsa tetap GET /tiket → 200" "200" "$CODE"

# Pembersihan S27 (tiket & pesan perusahaan uji ikut terhapus via
# bersih_perusahaan untuk tabel ber-company_id; ticket_messages
# yatim dibersihkan eksplisit).
bersih_perusahaan "PT Uji Tiket"
bersih_perusahaan "PT Uji Tiket B"
"$MYSQL_BIN" -h127.0.0.1 -uinventrack -pinventrack inventrack_test -e \
  "DELETE tm FROM ticket_messages tm LEFT JOIN tickets t ON t.id = tm.ticket_id WHERE t.id IS NULL" 2>/dev/null
req GET /master/ringkasan "$MASTER_T"
check_eq "S27 ringkasan tiket_terbuka kembali seperti semula" "$TERBUKA0" "$(jqget '.data.tiket_terbuka')"

# =============================================================================
section "S28 — Lanjutan SaaS: ganti kata sandi Master (PUT /master/sandi)"
# Menutup celah yang dicatat §22.11: sandi Master kini diganti dari
# aplikasi (sebelumnya hanya lewat hash DB). Alur sukses diakhiri
# pengembalian ke sandi bawaan lewat endpoint yang sama, agar
# keadaan akhir & login berikutnya tidak terpengaruh.
MASTER_T="$(login master@inventrack.local)"
[ -n "$MASTER_T" ] && ok "S28 login Master untuk S28" || fail "S28 login Master untuk S28"

req PUT /master/sandi "$BAGAS" '{"sandi_saat_ini":"inventrack123","sandi_baru":"sandiBaruTenant1"}'
check_eq "S28 token tenant → 403" "403" "$CODE"
req PUT /master/sandi "" '{"sandi_saat_ini":"inventrack123","sandi_baru":"sandiBaruMaster1"}'
check_eq "S28 tanpa token → 401" "401" "$CODE"

req PUT /master/sandi "$MASTER_T" '{"sandi_saat_ini":"bukan-sandi-master","sandi_baru":"sandiBaruMaster1"}'
check_eq "S28 sandi saat ini salah → 401" "401" "$CODE"
check_contains "S28 pesan 401: kata sandi saat ini salah" "$BODY" "Kata sandi saat ini salah"

req PUT /master/sandi "$MASTER_T" '{"sandi_saat_ini":"inventrack123","sandi_baru":"pendek"}'
check_eq "S28 sandi baru kurang dari 8 karakter → 422" "422" "$CODE"
req PUT /master/sandi "$MASTER_T" '{"sandi_saat_ini":"inventrack123","sandi_baru":"inventrack123"}'
check_eq "S28 sandi baru sama dengan sandi lama → 422" "422" "$CODE"

req PUT /master/sandi "$MASTER_T" '{"sandi_saat_ini":"inventrack123","sandi_baru":"sandiBaruMaster1"}'
check_eq "S28 ganti sandi Master → 200" "200" "$CODE"
check_eq "S28 pesan sukses ganti sandi" "Kata sandi berhasil diubah." "$(jqget '.data.pesan')"

req GET /master/ringkasan "$MASTER_T"
check_eq "S28 token lama tetap berlaku setelah ganti sandi → 200" "200" "$CODE"

req POST /auth/login "" '{"email":"master@inventrack.local","kata_sandi":"inventrack123"}'
check_eq "S28 login dengan sandi LAMA Master → 401" "401" "$CODE"
req POST /auth/login "" '{"email":"master@inventrack.local","kata_sandi":"sandiBaruMaster1"}'
check_eq "S28 login dengan sandi BARU Master → 200" "200" "$CODE"
MASTER_T_BARU="$(jqget '.data.token // empty')"
[ -n "$MASTER_T_BARU" ] && ok "S28 token dari login sandi baru diterbitkan" || fail "S28 token dari login sandi baru diterbitkan"

req PUT /master/sandi "$MASTER_T_BARU" '{"sandi_saat_ini":"sandiBaruMaster1","sandi_baru":"inventrack123"}'
check_eq "S28 kembalikan sandi Master ke bawaan → 200" "200" "$CODE"
MASTER_T="$(login master@inventrack.local)"
[ -n "$MASTER_T" ] && ok "S28 login Master dengan sandi bawaan pulih" || fail "S28 login Master dengan sandi bawaan pulih"

# =============================================================================
section "S29 — Ronde Review SaaS (2026-10-30): balapan duplikat, webhook paralel & sandi spasi"
# Mengunci temuan ronde review 30 Okt 2026:
#  (1) register & buat-pengguna paralel dengan email yang sama dulu
#      membalas 500 (tabrakan indeks unik users.email tidak
#      diterjemahkan) — kini tepat satu 201, sisanya 409/422.
#  (2) webhook settlement paralel untuk SATU order dulu menerbitkan
#      banyak baris langganan (bacaan snapshot di dalam transaksi) —
#      kini pembayaran dibaca terkunci: tepat 1 baris terbit.
#  (3) settlement dua order berbeda + perpanjangan manual Master
#      yang paralel dulu kehilangan tumpukan (baca-tulis tanpa
#      kunci) — kini terserialisasi per perusahaan.
#  (4) kata sandi yang hanya berisi spasi dulu diterima di semua
#      jalur — kini 422.
sql29() { "$MYSQL_BIN" -h127.0.0.1 -uinventrack -pinventrack inventrack_test -N -e "$1" 2>/dev/null; }
MASTER_T="$(login master@inventrack.local)"

# --- (1a) register paralel, email yang sama 6x ---
PIDS=""
for i in 1 2 3 4 5 6; do
  ( curl -s -o "$TMP/s29-reg-$i.json" -w '%{http_code}' -X POST "$API/auth/register" -H 'Content-Type: application/json' \
      -d '{"nama_perusahaan":"PT Uji S29 Balap","nama":"Owner S29","email":"balaps29@uji.local","kata_sandi":"sandi-kuat-123"}' \
      > "$TMP/s29-reg-$i.code" ) &
  PIDS="$PIDS $!"
done
wait $PIDS
check_eq "S29 register paralel: tepat satu 201" "1" "$(grep -l '^201$' "$TMP"/s29-reg-*.code | wc -l)"
check_eq "S29 register paralel: lima 409" "5" "$(grep -l '^409$' "$TMP"/s29-reg-*.code | wc -l)"
check_eq "S29 register paralel: tanpa 500" "0" "$(grep -l '^500$' "$TMP"/s29-reg-*.code | wc -l)"
WINJSON=""
for i in 1 2 3 4 5 6; do [ "$(cat "$TMP/s29-reg-$i.code")" = "201" ] && WINJSON="$TMP/s29-reg-$i.json"; done
OB29="$(jq -r '.data.token // empty' "$WINJSON" 2>/dev/null)"
[ -n "$OB29" ] && ok "S29 token Owner perusahaan balap diterbitkan" || fail "S29 token Owner perusahaan balap diterbitkan"
CID29="$(sql29 "SELECT id FROM companies WHERE nama='PT Uji S29 Balap'")"

# --- (1b) buat pengguna paralel oleh Owner, email yang sama 6x ---
PIDS=""
for i in 1 2 3 4 5 6; do
  ( curl -s -o /dev/null -w '%{http_code}' -X POST "$API/users" -H "Authorization: Bearer $OB29" -H 'Content-Type: application/json' \
      -d '{"nama":"Balap S29","email":"balapusers29@uji.local","kata_sandi":"sandi-kuat-123","peran":"Pegawai"}' \
      > "$TMP/s29-usr-$i.code" ) &
  PIDS="$PIDS $!"
done
wait $PIDS
check_eq "S29 buat pengguna paralel: tepat satu 201" "1" "$(grep -l '^201$' "$TMP"/s29-usr-*.code | wc -l)"
check_eq "S29 buat pengguna paralel: lima 422" "5" "$(grep -l '^422$' "$TMP"/s29-usr-*.code | wc -l)"
check_eq "S29 buat pengguna paralel: tanpa 500" "0" "$(grep -l '^500$' "$TMP"/s29-usr-*.code | wc -l)"

# --- (4) kata sandi hanya spasi ditolak di tiga jalur ---
req POST /auth/register "" '{"nama_perusahaan":"PT Uji S29 Spasi","nama":"Owner Spasi","email":"spasi29@uji.local","kata_sandi":"        "}'
check_eq "S29 register sandi hanya spasi → 422" "422" "$CODE"
req POST /users "$OB29" '{"nama":"Spasi","email":"spasiuser29@uji.local","kata_sandi":"        ","peran":"Pegawai"}'
check_eq "S29 buat pengguna sandi hanya spasi → 422" "422" "$CODE"
req PUT /master/sandi "$MASTER_T" '{"sandi_saat_ini":"'"$PASS_SEED"'","sandi_baru":"        "}'
check_eq "S29 ganti sandi Master ke hanya spasi → 422" "422" "$CODE"

# --- (2)+(3) billing: kunci dummy, checkout, webhook paralel ---
SK29="SB-Mid-server-S29-0123456789abcdef"
CK29="SB-Mid-client-S29-0123456789abcdef"
req PUT /master/pengaturan "$MASTER_T" "{\"midtrans_server_key\":\"$SK29\",\"midtrans_client_key\":\"$CK29\",\"midtrans_mode\":\"sandbox\"}"
check_eq "S29 Master pasang kunci dummy → 200" "200" "$CODE"
req GET /billing/paket "$OB29"
PLAN29="$(jqget '.data[0].id')"
TRIAL29="$(sql29 "SELECT berakhir FROM subscriptions WHERE company_id=$CID29 AND status='aktif' ORDER BY id DESC LIMIT 1")"
req POST /billing/checkout "$OB29" "{\"plan_id\":$PLAN29}"
ORDER29="$(sql29 "SELECT order_id FROM payments WHERE company_id=$CID29 ORDER BY id DESC LIMIT 1")"
JUMLAH29="$(sql29 "SELECT jumlah FROM payments WHERE company_id=$CID29 ORDER BY id DESC LIMIT 1")"
PIDPAY29="$(sql29 "SELECT id FROM payments WHERE order_id='$ORDER29'")"
[ -n "$ORDER29" ] && ok "S29 checkout mencatat payment (Snap dummy gagal terkendali)" || fail "S29 checkout mencatat payment"
wh29() { # order gross -> kode HTTP (stdout)
  local sig
  sig="$(python3 -c "import hashlib,sys;print(hashlib.sha512((sys.argv[1]+'200'+sys.argv[2]+sys.argv[3]).encode()).hexdigest())" "$1" "$2" "$SK29")"
  curl -s -o /dev/null -w '%{http_code}' -X POST "$API/webhooks/midtrans" -H 'Content-Type: application/json' \
    -d "{\"order_id\":\"$1\",\"status_code\":\"200\",\"gross_amount\":\"$2\",\"signature_key\":\"$sig\",\"payment_type\":\"bank_transfer\",\"transaction_status\":\"settlement\",\"fraud_status\":\"accept\"}"
}
PIDS=""
for i in 1 2 3 4 5 6 7 8; do
  ( wh29 "$ORDER29" "${JUMLAH29}.00" > "$TMP/s29-wh-$i.code" ) &
  PIDS="$PIDS $!"
done
wait $PIDS
check_eq "S29 webhook paralel 8x: semua 200" "8" "$(grep -l '^200$' "$TMP"/s29-wh-*.code | wc -l)"
check_eq "S29 webhook paralel 8x: tepat 1 baris langganan terbit untuk order itu" "1" "$(sql29 "SELECT COUNT(*) FROM subscriptions WHERE payment_id=$PIDPAY29")"
AKHIR29="$(sql29 "SELECT berakhir FROM subscriptions WHERE company_id=$CID29 AND status='aktif' ORDER BY id DESC LIMIT 1")"
check_eq "S29 webhook paralel: berakhir maju tepat 1 bulan dari akhir trial" "1" "$(sql29 "SELECT TIMESTAMPDIFF(MONTH, '$TRIAL29', '$AKHIR29')")"

# --- (3a) dua order berbeda, settlement paralel -> menumpuk 2 bulan ---
req POST /billing/checkout "$OB29" "{\"plan_id\":$PLAN29}"
ORDER29B="$(sql29 "SELECT order_id FROM payments WHERE company_id=$CID29 ORDER BY id DESC LIMIT 1")"
JUMLAH29B="$(sql29 "SELECT jumlah FROM payments WHERE company_id=$CID29 ORDER BY id DESC LIMIT 1")"
req POST /billing/checkout "$OB29" "{\"plan_id\":$PLAN29}"
ORDER29C="$(sql29 "SELECT order_id FROM payments WHERE company_id=$CID29 ORDER BY id DESC LIMIT 1")"
JUMLAH29C="$(sql29 "SELECT jumlah FROM payments WHERE company_id=$CID29 ORDER BY id DESC LIMIT 1")"
PIDS=""
( wh29 "$ORDER29B" "${JUMLAH29B}.00" > "$TMP/s29-whB.code" ) & PIDS="$PIDS $!"
( wh29 "$ORDER29C" "${JUMLAH29C}.00" > "$TMP/s29-whC.code" ) & PIDS="$PIDS $!"
wait $PIDS
AKHIR29B="$(sql29 "SELECT berakhir FROM subscriptions WHERE company_id=$CID29 AND status='aktif' ORDER BY id DESC LIMIT 1")"
check_eq "S29 dua settle paralel: menumpuk tepat 2 bulan" "2" "$(sql29 "SELECT TIMESTAMPDIFF(MONTH, '$AKHIR29', '$AKHIR29B')")"

# --- (3b) perpanjangan manual Master paralel 4x -> menumpuk 4 bulan ---
PIDS=""
for i in 1 2 3 4; do
  ( curl -s -o /dev/null -w '%{http_code}' -X POST "$API/master/perusahaan/$CID29/perpanjang" -H "Authorization: Bearer $MASTER_T" -H 'Content-Type: application/json' \
      -d '{"bulan":1}' > "$TMP/s29-pp-$i.code" ) &
  PIDS="$PIDS $!"
done
wait $PIDS
check_eq "S29 perpanjang paralel: semua 200" "4" "$(grep -l '^200$' "$TMP"/s29-pp-*.code | wc -l)"
AKHIR29C="$(sql29 "SELECT berakhir FROM subscriptions WHERE company_id=$CID29 AND status='aktif' ORDER BY id DESC LIMIT 1")"
check_eq "S29 perpanjang paralel 4x: menumpuk tepat 4 bulan" "4" "$(sql29 "SELECT TIMESTAMPDIFF(MONTH, '$AKHIR29B', '$AKHIR29C')")"

req PUT /master/pengaturan "$MASTER_T" '{"midtrans_server_key":"","midtrans_client_key":"","midtrans_mode":"sandbox"}'
check_eq "S29 kunci dummy dibersihkan → 200" "200" "$CODE"

# =============================================================================
section "S30 — Ronde Review Lanjutan (2026-10-30): state Google terikat cookie, transisi webhook, gerbang perusahaan hilang, validasi paket, masking & wildcard Master"
# =============================================================================
# Mengunci temuan tindak lanjut screening statis di hari yang sama:
#  (1) state OAuth Google kini TERIKAT cookie browser yang memulai
#      (nonce di cookie it_gstate) — callback tanpa/dengan cookie
#      yang salah → google_state (anti login-CSRF); sub Google yang
#      berbeda dari tautan tersimpan → ditolak (uji unit Go).
#  (2) transisi webhook non-lunas hanya sah dari "menunggu":
#      notifikasi pending terlambat tidak menghidupkan pembayaran
#      kedaluwarsa; settlement sesudahnya tetap menang.
#  (3) gross_amount non-numerik DITOLAK 403 (dulu melewati
#      pemeriksaan jumlah dan melunasi pembayaran).
#  (4) perusahaan yang barisnya hilang kini TERKUNCI 402 (dulu
#      fail-open 200 ke semua endpoint data).
#  (5) paket: nama >128 karakter & durasi >120 bulan → 422
#      (dulu 500 "data too long" & 201 untuk durasi 12000 bulan).
#  (6) masking rahasia ≤4 karakter tidak lagi membocorkan nilai
#      utuh lewat kolom ekor.
#  (7) wildcard LIKE (% dan _) dilolapkan di pencarian Master
#      (akun & tiket) — q="%" tidak lagi memanen semua baris.
#  (8) email pendaftaran dinormalisasi huruf kecil (konsisten
#      dengan jalur Google); pesan 401 token kini generik tanpa
#      rincian galat parse JWT.
sql30() { "$MYSQL_BIN" -h127.0.0.1 -uinventrack -pinventrack inventrack_test -N -e "$1" 2>/dev/null; }
MASTER_T="$(login master@inventrack.local)"
SA30="$(login superadmin@inventrack.local)"

# --- (5) validasi paket ---
NAMA129="$(printf 'P%.0s' $(seq 1 129))"
req POST /master/paket "$MASTER_T" "{\"nama\":\"$NAMA129\",\"durasi_bulan\":1,\"harga\":1000}"
check_eq "S30 paket nama 129 karakter → 422 (bukan 500)" "422" "$CODE"
req POST /master/paket "$MASTER_T" '{"nama":"Paket S30 Sah","durasi_bulan":12000,"harga":1000}'
check_eq "S30 paket durasi 12000 bulan → 422 (bukan 201)" "422" "$CODE"
req POST /master/paket "$MASTER_T" '{"nama":"Paket S30 Sah","durasi_bulan":1,"harga":1000}'
check_eq "S30 paket sah → 201" "201" "$CODE"
PAKET30="$(jqget '.data.id')"
req PUT "/master/paket/$PAKET30" "$MASTER_T" "{\"nama\":\"$NAMA129\"}"
check_eq "S30 ubah paket nama 129 karakter → 422" "422" "$CODE"
req PUT "/master/paket/$PAKET30" "$MASTER_T" '{"aktif":false}'
check_eq "S30 paket S30 dinonaktifkan → 200" "200" "$CODE"

# --- (6) masking rahasia pendek + kunci dummy untuk webhook ---
req PUT /master/pengaturan "$MASTER_T" '{"midtrans_server_key":"ab12"}'
check_eq "S30 pasang kunci 4 karakter → 200" "200" "$CODE"
req GET /master/pengaturan "$MASTER_T"
check_eq "S30 kunci pendek tetap ditandai diatur" "true" "$(jqget '.data.midtrans_server_key.diatur')"
check_not_contains "S30 ekor TIDAK membocorkan kunci 4 karakter utuh" "$BODY" "ab12"
SK30="SB-Mid-server-S30-0123456789abcdef"
req PUT /master/pengaturan "$MASTER_T" "{\"midtrans_server_key\":\"$SK30\",\"midtrans_client_key\":\"SB-Mid-client-S30-0123456789abcdef\",\"midtrans_mode\":\"sandbox\"}"
check_eq "S30 kunci dummy webhook dipasang → 200" "200" "$CODE"

# --- (2)+(3) webhook: transisi status & gross_amount ---
req GET /billing/paket "$SA30"
PLAN30="$(jqget '.data[0].id')"
HARGA30="$(jqget '.data[0].harga')"
wh30() { # order gross status -> kode HTTP (signature dihitung atas string persis)
  local sig
  sig="$(python3 -c "import hashlib,sys; print(hashlib.sha512(('$1'+'200'+'$2'+'$SK30').encode()).hexdigest())")"
  curl -s -o /dev/null -w '%{http_code}' -X POST "$API/webhooks/midtrans" -H 'Content-Type: application/json' \
    -d "{\"order_id\":\"$1\",\"status_code\":\"200\",\"gross_amount\":\"$2\",\"transaction_status\":\"$3\",\"signature_key\":\"$sig\",\"payment_type\":\"bank_transfer\"}"
}
sql30 "INSERT INTO payments (company_id, plan_id, order_id, jumlah, status) VALUES (1, $PLAN30, 'SUB-S30-A3', $HARGA30, 'menunggu')"
check_eq "S30 webhook expire → 200" "200" "$(wh30 SUB-S30-A3 "${HARGA30}.00" expire)"
check_eq "S30 status sesudah expire = kedaluwarsa" "kedaluwarsa" "$(sql30 "SELECT status FROM payments WHERE order_id='SUB-S30-A3'")"
check_eq "S30 webhook pending terlambat → 200 (diabaikan)" "200" "$(wh30 SUB-S30-A3 "${HARGA30}.00" pending)"
check_eq "S30 status TETAP kedaluwarsa sesudah pending terlambat" "kedaluwarsa" "$(sql30 "SELECT status FROM payments WHERE order_id='SUB-S30-A3'")"
SUBS30_0="$(sql30 "SELECT COUNT(*) FROM subscriptions WHERE company_id=1")"
check_eq "S30 settlement sah sesudah kedaluwarsa → 200" "200" "$(wh30 SUB-S30-A3 "${HARGA30}.00" settlement)"
check_eq "S30 status menjadi lunas" "lunas" "$(sql30 "SELECT status FROM payments WHERE order_id='SUB-S30-A3'")"
check_eq "S30 settlement menerbitkan tepat 1 langganan" "$((SUBS30_0+1))" "$(sql30 "SELECT COUNT(*) FROM subscriptions WHERE company_id=1")"

sql30 "INSERT INTO payments (company_id, plan_id, order_id, jumlah, status) VALUES (1, $PLAN30, 'SUB-S30-B4', $HARGA30, 'menunggu')"
check_eq "S30 settlement gross_amount 'abc' → 403" "403" "$(wh30 SUB-S30-B4 "abc" settlement)"
check_eq "S30 pembayaran gross 'abc' tetap menunggu" "menunggu" "$(sql30 "SELECT status FROM payments WHERE order_id='SUB-S30-B4'")"
check_eq "S30 tidak ada langganan dari gross 'abc'" "$((SUBS30_0+1))" "$(sql30 "SELECT COUNT(*) FROM subscriptions WHERE company_id=1")"

# --- (4) perusahaan hilang -> gerbang mengunci 402 ---
req POST /auth/register "" '{"nama_perusahaan":"PT Uji S30 Hilang","nama":"Owner S30","email":"hilang30@uji.local","kata_sandi":"sandi-kuat-123"}'
check_eq "S30 register tenant uji gerbang → 201" "201" "$CODE"
TOK30="$(jqget '.data.token // empty')"
CID30="$(sql30 "SELECT company_id FROM users WHERE email='hilang30@uji.local'")"
sql30 "DELETE FROM companies WHERE id=$CID30"
req GET /items "$TOK30"
check_eq "S30 perusahaan hilang → GET /items 402 (bukan 200)" "402" "$CODE"

# --- (7) wildcard pencarian Master ---
req GET "/master/akun?q=%25" "$MASTER_T"
check_eq "S30 cari akun q='%' → total 0 (wildcard dilolapkan)" "0" "$(jqget '.data.total')"
req GET "/master/akun?q=superadmin" "$MASTER_T"
[ "$(jqget '.data.total')" -ge 1 ] && ok "S30 cari akun kata biasa tetap menemukan hasil" || fail "S30 cari akun kata biasa tetap menemukan hasil"

# --- (8) normalisasi email & pesan 401 generik ---
req POST /auth/register "" '{"nama_perusahaan":"PT Uji S30 Kapital","nama":"Owner Kapital","email":"Kapital30@Uji.local","kata_sandi":"sandi-kuat-123"}'
check_eq "S30 register email kapital → 201" "201" "$CODE"
check_eq "S30 email tersimpan ternormalisasi huruf kecil" "kapital30@uji.local" "$(jqget '.data.user.email')"
req GET /auth/me "token.rusak.total"
check_eq "S30 token rusak → 401" "401" "$CODE"
check_contains "S30 pesan 401 generik" "$BODY" "token tidak valid atau sudah kedaluwarsa"
check_not_contains "S30 pesan 401 TANPA rincian parse JWT" "$BODY" "tanda tangan"

req PUT /master/pengaturan "$MASTER_T" '{"hapus_midtrans_server_key":true,"hapus_midtrans_client_key":true}'
check_eq "S30 kunci dummy dibersihkan → 200" "200" "$CODE"

# =============================================================================
section "S31 — Permintaan Master (2026-10-30): saklar Google, mode Midtrans & atur jangka waktu Owner"
# =============================================================================
# Yang dikunci di sini:
#  (A) saklar google_aktif: baris belum ada = AKTIF (perilaku lama
#      utuh); dinonaktifkan → public-config melaporkan tidak aktif,
#      /auth/google/start & callback menolak RAPI ke
#      /login?error=google_nonaktif (bukan 500), dan kredensial
#      TIDAK ikut terhapus; diaktifkan lagi → alur redirect
#      Google terbentuk kembali.
#  (B) mode Midtrans tersimpan & terbaca konsisten (pengaturan
#      Master ter-masking, public-config memaparkan mode + client
#      key publik); mode tak sah → 422. Pemilihan HOST menurut
#      mode dibuktikan uji unit Go TestSnapBaseURLMenurutMode
#      (host Snap backend) — halaman Langganan memilih host
#      snap.js dari nilai mode public-config yang sama.
#  (C) POST /master/perusahaan/:id/langganan/atur: tambah hari &
#      bulan menumpuk dari berakhir berjalan; kurangi berpenjaga
#      (mendahului awal periode → 422; menghasilkan lampau tanpa
#      konfirmasi → 422, dengan konfirmasi → terkunci SEKETIKA
#      oleh gerbang 402); tetapkan tanggal lampau mengunci &
#      tanggal depan membuka; perpanjangan TIDAK mencabut
#      suspend; semua penyesuaian tercatat SUBSCRIPTION_ADJUST
#      di log aktivitas perusahaan.
sql31() { "$MYSQL_BIN" -h127.0.0.1 -uinventrack -pinventrack inventrack_test -N -e "$1" 2>/dev/null; }
MASTER_T="$(login master@inventrack.local)"

# --- (A) saklar Login Google ---
req PUT /master/pengaturan "$MASTER_T" '{"google_client_id":"GOOGLE-DUMMY-s31.apps.googleusercontent.com","google_client_secret":"GOCSX-DUMMYs31"}'
check_eq "S31 Master memasang kredensial Google dummy → 200" "200" "$CODE"
req GET /platform/public-config ""
check_eq "S31 public-config: Google terkonfigurasi" "true" "$(jqget '.data.google_terkonfigurasi')"
check_eq "S31 public-config: google_aktif bawaan (baris belum ada) = true" "true" "$(jqget '.data.google_aktif')"
alihkan_cek /auth/google/start
case "$LOC_S26" in
  https://accounts.google.com/o/oauth2/v2/auth*) ok "S31 start aktif → 302 ke accounts.google.com";;
  *) fail "S31 start aktif → 302 ke accounts.google.com — aktual [$LOC_S26]";;
esac
req PUT /master/pengaturan "$MASTER_T" '{"google_aktif":false}'
check_eq "S31 Master menonaktifkan Google → 200" "200" "$CODE"
check_eq "S31 respons memuat google_aktif=false" "false" "$(jqget '.data.google_aktif')"
req GET /master/pengaturan "$MASTER_T"
check_eq "S31 google_aktif tersimpan false" "false" "$(jqget '.data.google_aktif')"
check_eq "S31 Client ID TIDAK ikut terhapus saat dinonaktifkan" \
  "GOOGLE-DUMMY-s31.apps.googleusercontent.com" "$(jqget '.data.google_client_id')"
check_eq "S31 Client Secret TIDAK ikut terhapus (tetap diatur)" "true" "$(jqget '.data.google_client_secret.diatur')"
req GET /platform/public-config ""
check_eq "S31 public-config: Google dilaporkan TIDAK aktif" "false" "$(jqget '.data.google_terkonfigurasi')"
check_eq "S31 public-config: google_aktif=false" "false" "$(jqget '.data.google_aktif')"
alihkan_cek /auth/google/start
check_eq "S31 start nonaktif → 302 (bukan 500)" "302" "$CODE_S26"
check_eq "S31 start nonaktif → /login?error=google_nonaktif" \
  "http://localhost:3000/login?error=google_nonaktif" "$LOC_S26"
alihkan_cek '/auth/google/callback?code=apa&state=apa'
check_eq "S31 callback nonaktif → 302 (bukan 500)" "302" "$CODE_S26"
check_eq "S31 callback nonaktif → /login?error=google_nonaktif" \
  "http://localhost:3000/login?error=google_nonaktif" "$LOC_S26"
req PUT /master/pengaturan "$MASTER_T" '{"google_aktif":true}'
check_eq "S31 Master mengaktifkan lagi Google → 200" "200" "$CODE"
req GET /platform/public-config ""
check_eq "S31 public-config: Google aktif lagi" "true" "$(jqget '.data.google_terkonfigurasi')"
alihkan_cek /auth/google/start
case "$LOC_S26" in
  https://accounts.google.com/o/oauth2/v2/auth*) ok "S31 start pulih → 302 ke accounts.google.com";;
  *) fail "S31 start pulih → 302 ke accounts.google.com — aktual [$LOC_S26]";;
esac
check_contains "S31 URL Google pulih memuat client_id dummy" "$LOC_S26" "client_id=GOOGLE-DUMMY-s31.apps.googleusercontent.com"
req PUT /master/pengaturan "$MASTER_T" '{"hapus_google_client_id":true,"hapus_google_client_secret":true}'
check_eq "S31 kredensial Google dummy dibersihkan → 200" "200" "$CODE"

# --- (B) mode Midtrans tersimpan & konsisten ---
req PUT /master/pengaturan "$MASTER_T" '{"midtrans_server_key":"SB-Mid-server-S31-0123456789abcdef","midtrans_client_key":"SB-Mid-client-S31-0123456789abcdef","midtrans_mode":"production"}'
check_eq "S31 pasang kunci dummy + mode production → 200" "200" "$CODE"
req GET /master/pengaturan "$MASTER_T"
check_eq "S31 mode production tersimpan" "production" "$(jqget '.data.midtrans_mode')"
check_eq "S31 server key ditandai diatur" "true" "$(jqget '.data.midtrans_server_key.diatur')"
check_not_contains "S31 respons pengaturan TIDAK memuat server key utuh" "$BODY" "SB-Mid-server-S31"
req GET /platform/public-config ""
check_eq "S31 public-config: mode production terbaca" "production" "$(jqget '.data.midtrans_mode')"
check_eq "S31 public-config: Midtrans terkonfigurasi" "true" "$(jqget '.data.midtrans_terkonfigurasi')"
check_eq "S31 public-config: client key publik terbaca" \
  "SB-Mid-client-S31-0123456789abcdef" "$(jqget '.data.midtrans_client_key')"
req PUT /master/pengaturan "$MASTER_T" '{"midtrans_mode":"sandbox"}'
check_eq "S31 ganti mode ke sandbox → 200" "200" "$CODE"
req GET /platform/public-config ""
check_eq "S31 public-config: mode sandbox terbaca" "sandbox" "$(jqget '.data.midtrans_mode')"
req PUT /master/pengaturan "$MASTER_T" '{"midtrans_mode":"dev"}'
check_eq "S31 mode tak sah (dev) → 422" "422" "$CODE"

# --- (C) atur jangka waktu langganan Owner ---
req POST /auth/register "" '{"nama_perusahaan":"PT Uji Jangka","nama":"Jajang Jangka","email":"ownerjangka@uji.local","kata_sandi":"inventrack123"}'
check_eq "S31 register perusahaan E → 201" "201" "$CODE"
OE31="$(jqget '.data.token // empty')"
CID_E="$(sql31 "SELECT id FROM companies WHERE nama = 'PT Uji Jangka'")"
req GET /items "$OE31"
check_eq "S31 E baseline: GET /items → 200" "200" "$CODE"
req GET "/master/perusahaan/$CID_E" "$MASTER_T"
check_eq "S31 E status awal trial" "trial" "$(jqget '.data.langganan.status_efektif')"
BERAKHIR0="$(jqget '.data.langganan.berakhir')"
TGL0="${BERAKHIR0:0:10}"
req POST "/master/perusahaan/$CID_E/langganan/atur" "$OE31" '{"mode":"tambah_hari","hari":1}'
check_eq "S31 tenant Owner atur jangka waktu → 403" "403" "$CODE"
req POST "/master/perusahaan/$CID_E/langganan/atur" "" '{"mode":"tambah_hari","hari":1}'
check_eq "S31 tanpa token atur jangka waktu → 401" "401" "$CODE"
req POST "/master/perusahaan/$CID_E/langganan/atur" "$MASTER_T" '{"mode":"acak"}'
check_eq "S31 mode tak dikenal → 422" "422" "$CODE"
req POST "/master/perusahaan/$CID_E/langganan/atur" "$MASTER_T" '{"mode":"tambah_hari"}'
check_eq "S31 tambah_hari tanpa jumlah hari → 422" "422" "$CODE"
req POST "/master/perusahaan/$CID_E/langganan/atur" "$MASTER_T" '{"mode":"tambah_hari","hari":0}'
check_eq "S31 tambah_hari 0 → 422" "422" "$CODE"
req POST "/master/perusahaan/$CID_E/langganan/atur" "$MASTER_T" '{"mode":"tetapkan_tanggal","tanggal":"31-12-2026"}'
check_eq "S31 tetapkan format tanggal rusak → 422" "422" "$CODE"

EXP1="$(date -d "$TGL0 +10 days" +%F)"
req POST "/master/perusahaan/$CID_E/langganan/atur" "$MASTER_T" '{"mode":"tambah_hari","hari":10,"catatan":"uji S31 tambah hari"}'
check_eq "S31 tambah 10 hari → 200" "200" "$CODE"
check_eq "S31 hasil jenis penyesuaian" "penyesuaian" "$(jqget '.data.jenis')"
check_contains "S31 berakhir = berjalan + 10 hari" "$(jqget '.data.berakhir')" "$EXP1"
req GET "/master/perusahaan/$CID_E" "$MASTER_T"
check_eq "S31 riwayat teratas jenis penyesuaian" "penyesuaian" "$(jqget '.data.riwayat_langganan[0].jenis')"
EXP2="$(date -d "$EXP1 +1 month" +%F)"
req POST "/master/perusahaan/$CID_E/langganan/atur" "$MASTER_T" '{"mode":"tambah_bulan","bulan":1}'
check_eq "S31 tambah 1 bulan → 200" "200" "$CODE"
check_contains "S31 berakhir menumpuk + 1 bulan" "$(jqget '.data.berakhir')" "$EXP2"
EXP3="$(date -d "$EXP2 -5 days" +%F)"
req POST "/master/perusahaan/$CID_E/langganan/atur" "$MASTER_T" '{"mode":"kurangi_hari","hari":5}'
check_eq "S31 kurangi 5 hari → 200" "200" "$CODE"
check_contains "S31 berakhir mundur 5 hari" "$(jqget '.data.berakhir')" "$EXP3"
req POST "/master/perusahaan/$CID_E/langganan/atur" "$MASTER_T" '{"mode":"kurangi_bulan","bulan":120}'
check_eq "S31 kurangi mendahului awal periode → 422 (penjaga)" "422" "$CODE"

# Periode digeser via SQL: mulai 60 hari lalu, berakhir 5 hari lagi
# — pengurangan 10 hari menghasilkan lampau (masih sesudah mulai).
sql31 "UPDATE subscriptions SET mulai = DATE_FORMAT(DATE_SUB(NOW(), INTERVAL 60 DAY), '%Y-%m-%d %H:%i:%s'), berakhir = DATE_FORMAT(DATE_ADD(NOW(), INTERVAL 5 DAY), '%Y-%m-%d %H:%i:%s') WHERE company_id = $CID_E AND status = 'aktif'"
req POST "/master/perusahaan/$CID_E/langganan/atur" "$MASTER_T" '{"mode":"kurangi_hari","hari":10}'
check_eq "S31 kurangi ke lampau TANPA konfirmasi → 422" "422" "$CODE"
req POST "/master/perusahaan/$CID_E/langganan/atur" "$MASTER_T" '{"mode":"kurangi_hari","hari":10,"konfirmasi":true}'
check_eq "S31 kurangi ke lampau DENGAN konfirmasi → 200" "200" "$CODE"
check_eq "S31 status efektif langsung kedaluwarsa" "kedaluwarsa" "$(jqget '.data.langganan.status_efektif')"
req GET /items "$OE31"
check_eq "S31 E terkunci SEKETIKA: GET /items → 402" "402" "$CODE"
req GET /billing/status "$OE31"
check_eq "S31 E terkunci: jalur langganan tetap terbuka → 200" "200" "$CODE"
TGLKEMARIN="$(date -d '-1 day' +%F)"
req POST "/master/perusahaan/$CID_E/langganan/atur" "$MASTER_T" "{\"mode\":\"tetapkan_tanggal\",\"tanggal\":\"$TGLKEMARIN\"}"
check_eq "S31 tetapkan tanggal lampau → 200" "200" "$CODE"
check_eq "S31 tetapkan lampau: status kedaluwarsa" "kedaluwarsa" "$(jqget '.data.langganan.status_efektif')"
TGLDEPAN="$(date -d '+30 days' +%F)"
req POST "/master/perusahaan/$CID_E/langganan/atur" "$MASTER_T" "{\"mode\":\"tetapkan_tanggal\",\"tanggal\":\"$TGLDEPAN\"}"
check_eq "S31 tetapkan tanggal depan → 200" "200" "$CODE"
check_eq "S31 tetapkan depan: status aktif" "aktif" "$(jqget '.data.langganan.status_efektif')"
req GET /items "$OE31"
check_eq "S31 E terbuka lagi: GET /items → 200" "200" "$CODE"

# Suspend TIDAK tercabut oleh penyesuaian masa.
req POST "/master/perusahaan/$CID_E/suspend" "$MASTER_T" '{"alasan":"uji S31"}'
check_eq "S31 Master suspend E → 200" "200" "$CODE"
req POST "/master/perusahaan/$CID_E/langganan/atur" "$MASTER_T" '{"mode":"tambah_bulan","bulan":2}'
check_eq "S31 tambah masa saat suspend tetap boleh → 200" "200" "$CODE"
req GET "/master/perusahaan/$CID_E" "$MASTER_T"
check_eq "S31 status TETAP suspend sesudah ditambah masa" "suspend" "$(jqget '.data.langganan.status_efektif')"
req GET /items "$OE31"
check_eq "S31 E suspend tetap terkunci → 402" "402" "$CODE"
req POST "/master/perusahaan/$CID_E/aktifkan" "$MASTER_T" '{}'
check_eq "S31 Master aktifkan kembali E → 200" "200" "$CODE"
req GET /items "$OE31"
check_eq "S31 E pulih dengan masa hasil penyesuaian → 200" "200" "$CODE"

# Semua penyesuaian sukses tercatat di log aktivitas perusahaan.
check_eq "S31 log SUBSCRIPTION_ADJUST tercatat 7 kali" "7" \
  "$(sql31 "SELECT COUNT(*) FROM activity_logs WHERE company_id = $CID_E AND action = 'SUBSCRIPTION_ADJUST'")"
check_eq "S31 catatan Master ikut tercatat di log" "1" \
  "$(sql31 "SELECT COUNT(*) FROM activity_logs WHERE company_id = $CID_E AND action = 'SUBSCRIPTION_ADJUST' AND description LIKE '%uji S31 tambah hari%'")"

# Pembersihan S31: perusahaan uji dibersihkan; pengaturan platform
# dikosongkan kembali (pola S25) agar run berikutnya mulai murni.
bersih_perusahaan "PT Uji Jangka"
sql31 "DELETE FROM platform_settings"
req GET /master/pengaturan "$MASTER_T"
check_eq "S31 platform_settings kembali kosong (server key belum diatur)" "false" "$(jqget '.data.midtrans_server_key.diatur')"
check_eq "S31 google_aktif kembali bawaan true sesudah dibersihkan" "true" "$(jqget '.data.google_aktif')"

# =============================================================================
section "S32 — Perbaikan bug setup perusahaan baru (2026-10-30): pengguna tanpa unit & select numerik Data Master"
# =============================================================================
# Yang dikunci di sini (temuan simulasi siklus hidup — run utuh
# pertama; dua bug TINGGI yang memblokir perusahaan BARU):
#  Bug 1: buat pengguna dengan pilihan bawaan formulir "— semua
#      unit / tanpa unit —" (unit_id 0) selalu 422 "unit kerja tidak
#      ditemukan: 0", karena MasterService.unitSah mencari 0 sebagai
#      unit sungguhan. Perusahaan baru belum punya unit apa pun,
#      sehingga Owner tidak bisa membuat akun turunan satu pun.
#      Perbaikan: normalisasiUnit — 0/kosong = tanpa unit khusus
#      (cakupan mengikuti peran & aturan cakupan yang sudah ada);
#      unit non-nol karangan tetap 422, di jalur buat maupun ubah.
#  Bug 2: komponen MasterSection mengirim nilai <select> numerik
#      sebagai string ("" saat kosong) ke field numerik backend →
#      binding JSON menolak 400 "body JSON tidak valid" (Unit Kerja
#      pertama, Gudang, Lantai, Ruangan, Zona). Frontend kini
#      mengonversi menurut deklarasi field (numeric → number,
#      kosong → null). Muatan Bug 2 di bawah ini adalah payload
#      PERSIS yang dikirim frontend sesudah perbaikan; muatan string
#      yang salah tetap ditolak 400 — ketegasan binding TIDAK
#      dilonggarkan.

# Perusahaan BARU: SeedTenantDefaults tidak membuat unit apa pun.
req POST /auth/register "" '{"nama_perusahaan":"PT Uji S32 Setup","nama":"Owner S32","email":"owner32@uji.local","kata_sandi":"sandi-kuat-123"}'
check_eq "S32 daftar perusahaan baru → 201" "201" "$CODE"
O32="$(jqget '.data.token // empty')"
[ -n "$O32" ] && ok "S32 token Owner perusahaan baru diterbitkan" || fail "S32 token Owner perusahaan baru diterbitkan"
req GET /master "$O32"
check_eq "S32 perusahaan baru benar-benar tanpa unit kerja" "0" "$(jqget '.data.unit_kerja | length')"

# --- Bug 1: pengguna tanpa unit di perusahaan tanpa unit ---
req POST /users "$O32" '{"nama":"Tanpa Unit S32","email":"tanpaunit32@uji.local","kata_sandi":"sandi-kuat-123","peran":"Pegawai","unit_id":0}'
check_eq "S32 buat pengguna unit_id 0 (pilihan bawaan formulir) → 201" "201" "$CODE"
check_eq "S32 pengguna unit 0 tersimpan TANPA unit (unit_id null)" "null" "$(jqget '.data.unit_id')"
UID32="$(jqget '.data.id')"
req POST /auth/login "" '{"email":"tanpaunit32@uji.local","kata_sandi":"sandi-kuat-123"}'
check_eq "S32 akun tanpa unit bisa login → 200" "200" "$CODE"
req POST /users "$O32" '{"nama":"Tanpa Kolom Unit S32","email":"tanpakolom32@uji.local","kata_sandi":"sandi-kuat-123","peran":"Pegawai"}'
check_eq "S32 buat pengguna tanpa kolom unit_id → 201" "201" "$CODE"
req POST /users "$O32" '{"nama":"Unit Karangan S32","email":"karangan32@uji.local","kata_sandi":"sandi-kuat-123","peran":"Pegawai","unit_id":999999}'
check_eq "S32 unit_id karangan tetap ditolak → 422" "422" "$CODE"
check_contains "S32 pesan 422 menyebut unit tidak ditemukan" "$BODY" "unit kerja tidak ditemukan"
req PUT "/users/$UID32" "$O32" '{"nama":"Tanpa Unit S32 Revisi","peran":"Pegawai","peran_tambahan":"","unit_id":0,"aktif":true}'
check_eq "S32 ubah pengguna tetap tanpa unit (0) → 200" "200" "$CODE"
check_eq "S32 hasil ubah tetap tanpa unit" "null" "$(jqget '.data.unit_id')"
req PUT "/users/$UID32" "$O32" '{"nama":"Tanpa Unit S32 Revisi","peran":"Pegawai","peran_tambahan":"","unit_id":999999,"aktif":true}'
check_eq "S32 ubah ke unit karangan tetap ditolak → 422" "422" "$CODE"

# --- Bug 2: Data Master, payload persis frontend sesudah perbaikan ---
req POST /master/units "$O32" '{"nama":"Unit S32 Induk","parent_id":null}'
check_eq "S32 Unit Kerja PERTAMA (parent_id null) → 201" "201" "$CODE"
UNIT32="$(jqget '.data.id')"
req POST /master/units "$O32" "{\"nama\":\"Unit S32 Anak\",\"parent_id\":$UNIT32}"
check_eq "S32 Unit Kerja anak (parent_id number) → 201" "201" "$CODE"
req POST /users "$O32" "{\"nama\":\"Bersama Unit S32\",\"email\":\"bersamaunit32@uji.local\",\"kata_sandi\":\"sandi-kuat-123\",\"peran\":\"Pegawai\",\"unit_id\":$UNIT32}"
check_eq "S32 buat pengguna dengan unit valid → 201" "201" "$CODE"
req POST /master/buildings "$O32" '{"nama":"Gedung S32","alamat":"Jl. Uji S32"}'
check_eq "S32 Gedung → 201" "201" "$CODE"
GED32="$(jqget '.data.id')"
req POST /master/floors "$O32" "{\"gedung_id\":$GED32,\"nama\":\"Lantai 1 S32\"}"
check_eq "S32 Lantai (gedung_id number) → 201" "201" "$CODE"
LANTAI32="$(jqget '.data.id')"
req POST /master/rooms "$O32" "{\"lantai_id\":$LANTAI32,\"kode\":\"r-s32\",\"nama\":\"Ruang S32\",\"unit_id\":$UNIT32,\"penanggung_jawab\":\"Uji S32\"}"
check_eq "S32 Ruangan (lantai_id & unit_id number) → 201" "201" "$CODE"
req POST /master/warehouses "$O32" "{\"kode\":\"gudang-s32\",\"nama\":\"Gudang S32\",\"alamat\":\"Jl. Uji S32\",\"unit_id\":$UNIT32,\"penanggung_jawab\":\"Uji S32\"}"
check_eq "S32 Gudang (unit_id number) → 201" "201" "$CODE"
GUD32="$(jqget '.data.id')"
req POST /master/zones "$O32" "{\"gudang_id\":$GUD32,\"nama\":\"Rak S32\",\"kapasitas\":10}"
check_eq "S32 Zona (gudang_id number) → 201" "201" "$CODE"

# Ketegasan binding tetap utuh: string untuk field numerik → 400.
req POST /master/floors "$O32" '{"gedung_id":"3","nama":"Lantai String S32"}'
check_eq "S32 gedung_id string tetap ditolak → 400" "400" "$CODE"
req POST /master/units "$O32" '{"nama":"Unit String S32","parent_id":""}'
check_eq "S32 parent_id string kosong tetap ditolak → 400" "400" "$CODE"
req POST /users "$O32" '{"nama":"Unit String S32","email":"unitstring32@uji.local","kata_sandi":"sandi-kuat-123","peran":"Pegawai","unit_id":"0"}'
check_eq "S32 unit_id string pada pengguna tetap ditolak → 400" "400" "$CODE"

# Pembersihan S32: perusahaan uji dibersihkan seluruhnya.
bersih_perusahaan "PT Uji S32 Setup"

# =============================================================================
section "S33 — Nomor dokumen unik PER PERUSAHAAN (migrasi 000011)"
# =============================================================================
# Bug simulasi browser 2 Owner (30 Okt 2026): generator nomor ter-scope
# company_id (setiap perusahaan mulai dari 001), tetapi indeks unik
# nomor dokumen masih global — perusahaan kedua gagal 500 saat membuat
# pinjaman/mutasi/opname pertamanya (Duplicate entry 'PJ-2026-001').
# Seksi ini mengunci perbaikan migrasi 000011 (indeks komposit
# (company_id, nomor) untuk 8 tabel dokumen): perusahaan baru B membuat
# dokumen bernomor yang SAMA persis dengan perusahaan A di run yang
# sama — semuanya harus berhasil, dan duplikat di dalam perusahaan
# yang sama tetap ditolak indeks.
YR33="$(date +%Y)"
MYSQL_BIN33="$MYSQL_BIN"

# --- Keadaan indeks menurut information_schema ---
IDX33="$("$MYSQL_BIN33" -h127.0.0.1 -uinventrack -pinventrack inventrack_test -N -e \
  "SELECT COUNT(DISTINCT index_name) FROM information_schema.statistics WHERE table_schema = 'inventrack_test' AND non_unique = 0 AND index_name IN ('uq_goods_receipts_company_gr_no','uq_basts_company_bast_no','uq_loans_company_loan_no','uq_approvals_company_approval_no','uq_mutations_company_mutation_no','uq_disposals_company_disposal_no','uq_mtickets_company_ticket_no','uq_opname_company_opname_no')" 2>/dev/null)"
check_eq "S33 indeks komposit (company_id, nomor) hadir untuk 8 tabel dokumen" "8" "$IDX33"
GLOB33="$("$MYSQL_BIN33" -h127.0.0.1 -uinventrack -pinventrack inventrack_test -N -e \
  "SELECT COUNT(*) FROM information_schema.statistics WHERE table_schema = 'inventrack_test' AND non_unique = 0 AND index_name IN ('gr_no','bast_no','loan_no','approval_no','mutation_no','disposal_no','ticket_no','opname_no') AND table_name IN ('goods_receipts','basts','loans','approvals','mutations','disposals','maintenance_tickets','opname_sessions')" 2>/dev/null)"
check_eq "S33 tidak ada lagi indeks unik global pada kolom nomor dokumen" "0" "$GLOB33"

# --- Perusahaan B baru: fondasi master + pengguna ---
req POST /auth/register "" '{"nama_perusahaan":"PT Uji S33 Dokumen","nama":"Dodi Dokumen","email":"owner33@uji.local","kata_sandi":"inventrack123"}'
check_eq "S33 daftar perusahaan B → 201" "201" "$CODE"
O33="$(jqget '.data.token // empty')"
[ -n "$O33" ] && ok "S33 token Owner B diterbitkan" || fail "S33 token Owner B diterbitkan"
req POST /master/units "$O33" '{"nama":"Unit S33"}'
check_eq "S33 B membuat unit → 201" "201" "$CODE"
UNIT33="$(jqget '.data.id')"
req POST /master/categories "$O33" '{"nama":"Kategori S33","prefiks_kode":"S33","umur_ekonomis_tahun":4}'
check_eq "S33 B membuat kategori → 201" "201" "$CODE"
req POST /master/warehouses "$O33" "{\"kode\":\"gudang-s33\",\"nama\":\"Gudang S33\",\"alamat\":\"Area S33\",\"unit_id\":$UNIT33}"
check_eq "S33 B membuat gudang → 201" "201" "$CODE"
req POST /master/buildings "$O33" '{"nama":"Gedung S33","alamat":"Jl. S33"}'
GED33="$(jqget '.data.id')"
req POST /master/floors "$O33" "{\"gedung_id\":$GED33,\"nama\":\"Lantai 1 S33\"}"
LAN33="$(jqget '.data.id')"
req POST /master/rooms "$O33" "{\"lantai_id\":$LAN33,\"kode\":\"r-s33\",\"nama\":\"Ruang S33\",\"unit_id\":$UNIT33,\"penanggung_jawab\":\"Dodi Dokumen\"}"
check_eq "S33 B membuat ruangan tujuan mutasi → 201" "201" "$CODE"
req POST /master/vendors "$O33" '{"nama":"Vendor S33","kontak":"vendor33@uji.local"}'
check_eq "S33 B membuat vendor → 201" "201" "$CODE"
VEN33="$(jqget '.data.id')"
req POST /users "$O33" '{"nama":"Pegawai S33","email":"pegawai33@uji.local","kata_sandi":"inventrack123","peran":"Pegawai"}'
check_eq "S33 B membuat akun Pegawai → 201" "201" "$CODE"
req POST /users "$O33" '{"nama":"Pimpinan S33","email":"pimpinan33@uji.local","kata_sandi":"inventrack123","peran":"Pimpinan / Kepala Unit"}'
check_eq "S33 B membuat akun Pimpinan → 201" "201" "$CODE"
PG33="$(login pegawai33@uji.local)"
PM33="$(login pimpinan33@uji.local)"
[ -n "$PG33" ] && [ -n "$PM33" ] && ok "S33 akun turunan B bisa login" || fail "S33 akun turunan B bisa login"

# --- Dua barang B, dilabeli siap ---
IT33_1=""; IT33_2=""
for n in 1 2; do
  req POST /items "$O33" "{\"nama\":\"Barang S33 $n\",\"kategori\":\"Kategori S33\",\"merk\":\"Uji\",\"lokasi_kode\":\"gudang-s33\",\"penanggung_jawab\":\"Dodi Dokumen\",\"kondisi\":\"Baik\",\"nilai_perolehan\":500000,\"tahun_perolehan\":2026,\"sumber_perolehan\":\"Pembelian 2026\",\"nomor_seri\":\"SN-S33-00$n\",\"keadaan_seri\":\"ya\",\"foto_keseluruhan\":true,\"foto_nameplate\":true,\"status_faktur\":\"ada\"}"
  check_eq "S33 B membuat barang $n → 201" "201" "$CODE"
  if [ "$n" = 1 ]; then IT33_1="$(jqget '.data.id')"; KODE33_1="$(jqget '.data.kode')"; else IT33_2="$(jqget '.data.id')"; KODE33_2="$(jqget '.data.kode')"; fi
done
check_eq "S33 kode barang pertama B = INV-S33-0001" "INV-S33-0001" "$KODE33_1"
upload "$O33" items "$KODE33_1" foto_label "$KODE33_1" "$TMP/foto.jpg" >/dev/null
req POST "/items/$IT33_1/label/verify" "$O33" '{}'
check_eq "S33 barang 1 B Siap Digunakan" "Siap Digunakan" "$(jqget '.data.status')"
upload "$O33" items "$KODE33_2" foto_label "$KODE33_2" "$TMP/foto.jpg" >/dev/null
req POST "/items/$IT33_2/label/verify" "$O33" '{}'
check_eq "S33 barang 2 B Siap Digunakan" "Siap Digunakan" "$(jqget '.data.status')"

# --- GR B: nomor sama dengan GR pertama A ---
req POST /master/stocks "$O33" '{"kode":"HP-S33-001","nama":"Kertas S33","satuan":"rim","minimum":1,"gudang_kode":"gudang-s33"}'
check_eq "S33 B membuat stok habis pakai → 201" "201" "$CODE"
upload "$O33" goods_receipts PO-S33-001 foto_penerimaan "" "$TMP/foto.jpg" >/dev/null
upload "$O33" goods_receipts PO-S33-001 surat_jalan "" "$TMP/dok.pdf" >/dev/null
req POST /goods-receipts "$O33" '{"no_po":"PO-S33-001","pengirim":"PT Uji","nama_barang":"Kertas S33","kategori":"Kategori S33","jenis":"habis_pakai","kode_stok":"HP-S33-001","gudang_kode":"gudang-s33","jumlah_dipesan":5,"jumlah_diterima":5,"jumlah_ditolak":0,"catatan":"uji S33"}'
check_eq "S33 B membuat penerimaan pertama → 201 (bukan 500 tabrakan nomor)" "201" "$CODE"
GR33_NO="$(jqget '.data.no_gr')"
check_eq "S33 nomor GR B = GR-$YR33-001" "GR-$YR33-001" "$GR33_NO"
req GET /goods-receipts "$SA"
check_contains "S33 nomor GR yang sama juga hidup di perusahaan A (koeksistensi)" "$BODY" "\"no_gr\":\"$GR33_NO\""

# --- Pinjaman B: PJ + APR + BAST bernomor sama dengan A ---
req POST /loans "$PG33" "{\"item_id\":$IT33_1,\"peminjam\":\"Pegawai S33\",\"unit_peminjam\":\"Unit S33\",\"tanggal_kembali\":\"2027-01-01\",\"keperluan\":\"uji S33\"}"
check_eq "S33 B membuat pinjaman pertama → 201 (bukan 500 tabrakan nomor)" "201" "$CODE"
LN33="$(jqget '.data.id')"
LN33_NO="$(jqget '.data.no_peminjaman')"
check_eq "S33 nomor pinjaman B = PJ-$YR33-001" "PJ-$YR33-001" "$LN33_NO"
APR33="$(jqget '.data.pengajuan_id')"
req GET "/approvals/$APR33" "$O33"
check_eq "S33 nomor pengajuan B = APR-$YR33-001" "APR-$YR33-001" "$(jqget '.data.no_pengajuan')"
req GET "/loans/$LOAN_ID" "$SA"
check_eq "S33 nomor pinjaman A sama persis dengan B (koeksistensi PJ)" "$LN33_NO" "$(jqget '.data.peminjaman.no_peminjaman')"
req GET "/loans/$LN33" "$SA"
check_eq "S33 token A membuka pinjaman B → 404" "404" "$CODE"
req GET "/loans/$LOAN_ID" "$O33"
check_eq "S33 token B membuka pinjaman A → 404" "404" "$CODE"
req POST "/loans/$LN33/approve" "$PM33" '{"setuju":true,"catatan":"ok S33"}'
check_eq "S33 Pimpinan B menyetujui pinjaman B → Disetujui" "Disetujui" "$(jqget '.data.status')"
upload "$O33" items "$KODE33_1" foto_keluar "$KODE33_1" "$TMP/foto.jpg" >/dev/null
req POST "/loans/$LN33/checkout" "$O33" '{}'
check_eq "S33 checkout pinjaman B → 200 Dipinjam" "Dipinjam" "$(jqget '.data.status')"
BAST33_NO="$(jqget '.data.no_bast')"
check_eq "S33 nomor BAST B sama dengan BAST pertama A ($BAST_NO)" "$BAST_NO" "$BAST33_NO"
upload "$O33" items "$KODE33_1" foto_masuk "$KODE33_1" "$TMP/foto.jpg" >/dev/null
req POST "/loans/$LN33/return" "$O33" '{}'
check_eq "S33 pengembalian pinjaman B → 200 Kembali" "Kembali" "$(jqget '.data.status')"

# --- Mutasi B: MIG bernomor sama dengan A ---
req POST /mutations "$O33" "{\"judul\":\"Mutasi S33\",\"lokasi_tujuan_kode\":\"r-s33\",\"jadwal\":\"2026-11-02\",\"item_ids\":[$IT33_2],\"catatan\":\"uji S33\"}"
check_eq "S33 B membuat mutasi pertama → 201 (bukan 500 tabrakan nomor)" "201" "$CODE"
MUT33="$(jqget '.data.id')"
MUT33_NO="$(jqget '.data.no_mutasi')"
check_eq "S33 nomor mutasi B sama dengan mutasi pertama A ($MUT_NO)" "$MUT_NO" "$MUT33_NO"
MUT33_APR="$(jqget '.data.pengajuan_id')"
req POST "/approvals/$MUT33_APR/decide" "$PM33" '{"setuju":true,"catatan":"ok S33"}'
check_eq "S33 mutasi B disetujui Pimpinan B → Disetujui" "Disetujui" "$(jqget '.data.status')"
upload "$O33" mutations "$MUT33_NO" foto_verifikasi_mutasi "$KODE33_2" "$TMP/foto.jpg" >/dev/null
req POST "/mutations/$MUT33/execute" "$O33" '{}'
check_eq "S33 eksekusi mutasi B → 200" "200" "$CODE"
req GET "/items/$IT33_2" "$O33"
check_eq "S33 barang B berpindah ke r-s33" "r-s33" "$(jqget '.data.lokasi_kode')"

# --- Opname B: OPN bernomor sama dengan A ---
req POST /opname "$O33" '{"judul":"Opname S33","cakupan_tipe":"lokasi","cakupan_lokasi_kode":"gudang-s33","tanggal":"2026-11-03"}'
check_eq "S33 B membuat opname pertama → 201 (bukan 500 tabrakan nomor)" "201" "$CODE"
OPN33="$(jqget '.data.id')"
OPN33_NO="$(jqget '.data.no_opname')"
check_eq "S33 nomor opname B sama dengan opname pertama A ($OPN_NO)" "$OPN_NO" "$OPN33_NO"
for iid in $(printf '%s' "$BODY" | jq -r '.data.daftar_periksa[] | (.item_id // .id)'); do
  req POST "/opname/$OPN33/mark" "$O33" "{\"item_id\":$iid,\"hasil\":\"Ditemukan\"}" >/dev/null
done
req POST "/opname/$OPN33/finalize" "$O33" '{}'
check_eq "S33 finalisasi opname B → 200" "200" "$CODE"
case "$(jqget '.data.no_ba_opname')" in BAO-*) ok "S33 Berita Acara Opname B terbit";; *) fail "S33 Berita Acara Opname B terbit";; esac
req GET "/opname/$OPN33" "$SA"
check_eq "S33 token A membuka opname B → 404" "404" "$CODE"

# --- Tiket perawatan B: SRV bernomor sama dengan A ---
req POST /master/vendors "$O33" '{"nama":"Vendor S33 Kedua","kontak":"vendor33b@uji.local"}' >/dev/null
upload "$O33" items "$KODE33_1" foto_sebelum "$KODE33_1" "$TMP/foto.jpg" >/dev/null
req POST /maintenance "$O33" "{\"item_id\":$IT33_1,\"jenis\":\"servis_berkala\",\"vendor_id\":$VEN33,\"deskripsi\":\"servis uji S33\",\"jadwal\":\"2026-11-04\"}"
check_eq "S33 B membuka tiket perawatan pertama → 201 (bukan 500 tabrakan nomor)" "201" "$CODE"
TKT33_NO="$(jqget '.data.no_tiket')"
check_eq "S33 nomor tiket perawatan B sama dengan tiket pertama A ($TKT_NO)" "$TKT_NO" "$TKT33_NO"

# --- Usulan penghapusan B: DSP bernomor sama dengan A (nomor terbit saat usulan dibuat) ---
upload "$O33" items "$KODE33_2" foto_kondisi_terakhir "$KODE33_2" "$TMP/foto.jpg" >/dev/null
req POST /disposals "$O33" "{\"item_id\":$IT33_2,\"alasan\":\"Usang\",\"keterangan\":\"uji S33\"}"
check_eq "S33 B mengusulkan penghapusan pertama → 201 (bukan 500 tabrakan nomor)" "201" "$CODE"
DSP33_NO="$(jqget '.data.no_usulan')"
check_eq "S33 nomor usulan B = DSP-$YR33-001" "DSP-$YR33-001" "$DSP33_NO"
req GET /disposals "$SA"
check_contains "S33 nomor usulan yang sama juga hidup di perusahaan A (koeksistensi)" "$BODY" "\"no_usulan\":\"$DSP33_NO\""

# --- Duplikat nomor DI DALAM perusahaan yang sama tetap ditolak indeks ---
COLS33="$("$MYSQL_BIN33" -h127.0.0.1 -uinventrack -pinventrack inventrack_test -N -e \
  "SELECT GROUP_CONCAT(column_name ORDER BY ordinal_position) FROM information_schema.columns WHERE table_schema = 'inventrack_test' AND table_name = 'opname_sessions' AND column_name <> 'id' AND extra NOT LIKE '%GENERATED%'" 2>/dev/null)"
ERR33="$("$MYSQL_BIN33" -h127.0.0.1 -uinventrack -pinventrack inventrack_test -e \
  "INSERT INTO opname_sessions ($COLS33) SELECT $COLS33 FROM opname_sessions WHERE id = $OPN33" 2>&1)"
check_contains "S33 sisipan SQL duplikat (company_id, opname_no) yang sama ditolak indeks" "$ERR33" "Duplicate entry"

# Pembersihan S33: perusahaan uji dibersihkan seluruhnya.
bersih_perusahaan "PT Uji S33 Dokumen"

# =============================================================================
section "S34 — Branding per perusahaan + global Master (judul, warna, logo, favicon)"
# =============================================================================
# Yang dikunci di sini: resolusi tiga lapis branding (perusahaan →
# global Master → bawaan kode) yang dibuktikan lewat /auth/me &
# public-config; global TIDAK menimpa nilai perusahaan; mengosongkan
# nilai perusahaan mengembalikan warisan; validasi hex/judul 422;
# akun tanpa settings.update 403; unggah logo/favicon + penyajian
# berkas efektif + penolakan berkas bukan gambar; token tenant ke
# endpoint branding Master 403.
MASTER_T="$(login master@inventrack.local)"
req POST /auth/register "" '{"nama_perusahaan":"PT Uji Branding A","nama":"Andini Branding","email":"ownera34@uji.local","kata_sandi":"inventrack123"}'
check_eq "S34 register perusahaan A → 201" "201" "$CODE"
OA34="$(jqget '.data.token // empty')"
req POST /auth/register "" '{"nama_perusahaan":"PT Uji Branding B","nama":"Bimo Branding","email":"ownerb34@uji.local","kata_sandi":"inventrack123"}'
check_eq "S34 register perusahaan B → 201" "201" "$CODE"
OB34="$(jqget '.data.token // empty')"

# Bawaan kode sebelum siapa pun mengatur apa pun.
req GET /auth/me "$OA34"
check_eq "S34 bawaan judul A = InvenTrack" "InvenTrack" "$(jqget '.data.branding.judul')"
check_eq "S34 bawaan warna primer A = #ea580c" "#ea580c" "$(jqget '.data.branding.warna_primer')"
check_eq "S34 bawaan warna sekunder A = #7c3aed" "#7c3aed" "$(jqget '.data.branding.warna_sekunder')"
check_eq "S34 bawaan logo A belum ada" "false" "$(jqget '.data.branding.logo_ada')"

# (1) Owner A mengatur judul + warna perusahaannya.
req PUT /pengaturan/branding "$OA34" '{"judul":"Branding Uji A","warna_primer":"#7C3AED","warna_sekunder":"#059669"}'
check_eq "S34 PUT branding A → 200" "200" "$CODE"
check_eq "S34 warna primer ternormalisasi huruf kecil" "#7c3aed" "$(jqget '.data.efektif.warna_primer')"
req GET /auth/me "$OA34"
check_eq "S34 /auth/me A memuat judul sendiri" "Branding Uji A" "$(jqget '.data.branding.judul')"
check_eq "S34 /auth/me A memuat warna sekunder sendiri" "#059669" "$(jqget '.data.branding.warna_sekunder')"
req GET /auth/me "$OB34"
check_eq "S34 /auth/me B tidak ikut berubah (judul)" "InvenTrack" "$(jqget '.data.branding.judul')"
check_eq "S34 /auth/me B tidak ikut berubah (warna)" "#ea580c" "$(jqget '.data.branding.warna_primer')"

# Branding menempel ke PERUSAHAAN: akun turunan A melihat yang sama.
req POST /users "$OA34" '{"nama":"Staf Branding","email":"staf34@uji.local","kata_sandi":"inventrack123","peran":"Pegawai"}'
check_eq "S34 Owner A membuat akun turunan → 201" "201" "$CODE"
STAF34="$(login staf34@uji.local)"
req GET /auth/me "$STAF34"
check_eq "S34 akun turunan A melihat branding perusahaan" "Branding Uji A" "$(jqget '.data.branding.judul')"

# (4) Validasi: warna bukan hex → 422; judul > 60 karakter → 422;
# akun tanpa izin settings.update (Pegawai) → 403.
req PUT /pengaturan/branding "$OA34" '{"warna_primer":"ungu"}'
check_eq "S34 warna bukan hex → 422" "422" "$CODE"
req PUT /pengaturan/branding "$OA34" '{"warna_sekunder":"#12345"}'
check_eq "S34 warna hex pendek → 422" "422" "$CODE"
J61="$(printf 'J%.0s' $(seq 1 61))"
req PUT /pengaturan/branding "$OA34" "{\"judul\":\"$J61\"}"
check_eq "S34 judul 61 karakter → 422" "422" "$CODE"
req PUT /pengaturan/branding "$STAF34" '{"judul":"Dibajak Staf"}'
check_eq "S34 Pegawai tanpa settings.update PUT branding → 403" "403" "$CODE"
req GET /pengaturan/branding "$STAF34"
check_eq "S34 Pegawai tanpa settings.view GET branding → 403" "403" "$CODE"
req GET /auth/me "$OA34"
check_eq "S34 nilai A utuh sesudah percobaan tak sah" "Branding Uji A" "$(jqget '.data.branding.judul')"

# (2) Master mengatur branding GLOBAL → B mewarisi; A TIDAK tertimpa.
req PUT /master/pengaturan "$MASTER_T" '{"branding_judul":"Global Uji","branding_warna_primer":"#DC2626","branding_warna_sekunder":"#0ea5e9"}'
check_eq "S34 Master PUT branding global → 200" "200" "$CODE"
check_eq "S34 GET Master memuat branding global" "Global Uji" "$(jqget '.data.branding_judul')"
req GET /auth/me "$OB34"
check_eq "S34 B mewarisi judul global" "Global Uji" "$(jqget '.data.branding.judul')"
check_eq "S34 B mewarisi warna primer global (ternormalisasi)" "#dc2626" "$(jqget '.data.branding.warna_primer')"
req GET /auth/me "$OA34"
check_eq "S34 A TIDAK tertimpa global (judul)" "Branding Uji A" "$(jqget '.data.branding.judul')"
check_eq "S34 A TIDAK tertimpa global (warna)" "#7c3aed" "$(jqget '.data.branding.warna_primer')"
req GET /platform/public-config ""
check_eq "S34 public-config memuat branding global" "Global Uji" "$(jqget '.data.branding.judul')"
check_eq "S34 public-config warna global" "#dc2626" "$(jqget '.data.branding.warna_primer')"

# (3) A mengosongkan nilainya → ikut mewarisi global.
req PUT /pengaturan/branding "$OA34" '{"judul":"","warna_primer":"","warna_sekunder":""}'
check_eq "S34 PUT kosongkan branding A → 200" "200" "$CODE"
req GET /auth/me "$OA34"
check_eq "S34 A kini mewarisi judul global" "Global Uji" "$(jqget '.data.branding.judul')"
check_eq "S34 A kini mewarisi warna global" "#dc2626" "$(jqget '.data.branding.warna_primer')"
req GET /pengaturan/branding "$OA34"
check_eq "S34 mentah perusahaan A kosong sesudah dikosongkan" "" "$(jqget '.data.perusahaan.judul')"
check_eq "S34 mentah global tetap Global Uji" "Global Uji" "$(jqget '.data.global.judul')"

# (5) Berkas: unggah logo & favicon perusahaan, sajian efektif,
# warisan global, dan penolakan berkas bukan gambar.
printf '%s' 'iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAYAAAAfFcSJAAAADUlEQVR42mP8z8BQDwAEhQGAhKmMIQAAAABJRU5ErkJggg==' | base64 -d > "$TMP/logo34.png"
printf 'ini bukan gambar' > "$TMP/bukan34.png"
upb() { # token path berkas
  local out
  out="$(curl -s -w '\n%{http_code}' -X POST "$API$2" -H "Authorization: Bearer $1" -F "berkas=@$3")"
  CODE="$(printf '%s' "$out" | tail -n 1)"
  BODY="$(printf '%s' "$out" | sed '$d')"
}
upb "$OA34" /pengaturan/branding/logo "$TMP/logo34.png"
check_eq "S34 unggah logo PNG A → 200" "200" "$CODE"
check_eq "S34 logo_ada A menyala" "true" "$(jqget '.data.perusahaan.logo_ada')"
CT34="$(curl -s -o /dev/null -w '%{content_type}' -H "Authorization: Bearer $OA34" "$API/branding/logo")"
check_eq "S34 GET /branding/logo A → image/png" "image/png" "$CT34"
upb "$OA34" /pengaturan/branding/favicon "$TMP/logo34.png"
check_eq "S34 unggah favicon PNG A → 200" "200" "$CODE"
CT34="$(curl -s -o /dev/null -w '%{content_type}' -H "Authorization: Bearer $OA34" "$API/branding/favicon")"
check_eq "S34 GET /branding/favicon A → image/png" "image/png" "$CT34"
upb "$OA34" /pengaturan/branding/logo "$TMP/bukan34.png"
check_eq "S34 unggah berkas bukan gambar → 422" "422" "$CODE"
upb "$STAF34" /pengaturan/branding/logo "$TMP/logo34.png"
check_eq "S34 Pegawai unggah logo → 403" "403" "$CODE"
req DELETE /pengaturan/branding/logo "$OA34"
check_eq "S34 hapus logo A → 200" "200" "$CODE"
CT34="$(curl -s -o /dev/null -w '%{http_code}' -H "Authorization: Bearer $OA34" "$API/branding/logo")"
check_eq "S34 GET logo A sesudah hapus (belum ada global) → 404" "404" "$CT34"
# Logo global Master: B (dan A) mewarisinya; jalur publik pun menyajikan.
upb "$MASTER_T" /master/pengaturan/branding/logo "$TMP/logo34.png"
check_eq "S34 Master unggah logo global → 200" "200" "$CODE"
check_eq "S34 view Master memuat branding_logo_ada" "true" "$(jqget '.data.branding_logo_ada')"
CT34="$(curl -s -o /dev/null -w '%{content_type}' -H "Authorization: Bearer $OB34" "$API/branding/logo")"
check_eq "S34 B menyajikan logo warisan global" "image/png" "$CT34"
CT34="$(curl -s -o /dev/null -w '%{content_type}' "$API/platform/branding/logo")"
check_eq "S34 jalur publik menyajikan logo global" "image/png" "$CT34"
req DELETE /master/pengaturan/branding/logo "$MASTER_T"
check_eq "S34 Master hapus logo global → 200" "200" "$CODE"
CT34="$(curl -s -o /dev/null -w '%{http_code}' "$API/platform/branding/logo")"
check_eq "S34 jalur publik sesudah hapus → 404" "404" "$CT34"
# Favicon A masih ada; hapus → 404.
req DELETE /pengaturan/branding/favicon "$OA34"
check_eq "S34 hapus favicon A → 200" "200" "$CODE"
CT34="$(curl -s -o /dev/null -w '%{http_code}' -H "Authorization: Bearer $OA34" "$API/branding/favicon")"
check_eq "S34 GET favicon A sesudah hapus → 404" "404" "$CT34"

# (6) Token tenant ke endpoint branding Master → 403.
req PUT /master/pengaturan "$OA34" '{"branding_judul":"Dibajak"}'
check_eq "S34 tenant PUT branding global → 403" "403" "$CODE"
upb "$OA34" /master/pengaturan/branding/logo "$TMP/logo34.png"
check_eq "S34 tenant unggah logo global → 403" "403" "$CODE"

# Pembersihan S34: global dikosongkan, perusahaan uji dihapus.
req PUT /master/pengaturan "$MASTER_T" '{"branding_judul":"","branding_warna_primer":"","branding_warna_sekunder":""}' >/dev/null
req GET /platform/public-config ""
check_eq "S34 public-config kembali bawaan sesudah pembersihan" "InvenTrack" "$(jqget '.data.branding.judul')"
bersih_perusahaan "PT Uji Branding A"
bersih_perusahaan "PT Uji Branding B"

# =============================================================================
section "S35 — Audit akun & statis (2026-11-02): kelola pengguna tuntas, reset oleh Owner, ganti sandi & nama mandiri, kop per tenant"
# =============================================================================
# Mengunci hasil audit perintah Zepi 2026-11-02:
#  (A1) kelola pengguna ujung-ke-ujung: buat (dengan unit + peran
#       tambahan, dan tanpa unit), UBAH profil/peran/unit, token akun
#       yang dinonaktifkan langsung mati, aktifkan lagi pulih;
#  (A2) reset kata sandi akun turunan oleh Owner lewat PUT
#       /users/:id {kata_sandi} — sandi lama gagal, sandi baru bisa;
#  (A3) ganti kata sandi MANDIRI pengguna tenant (PUT /auth/sandi,
#       dibangun ronde ini — sebelumnya hanya Master yang punya);
#  (A6) ubah nama tampil mandiri (PUT /auth/profil);
#  (B)  org.nama per tenant: perusahaan baru melihat namanya SENDIRI
#       sebagai nilai & bawaan org.nama, kop cetaknya tidak pernah
#       memuat nama perusahaan pertama — termasuk sesudah org.nama
#       dikosongkan (dulu jatuh ke hardcode "PT Nusantara Karya").
SA="$(login superadmin@inventrack.local)"
[ -n "$SA" ] && ok "S35 login Owner untuk S35" || fail "S35 login Owner untuk S35"

# --- (A1) buat pengguna: dengan unit + peran tambahan, dan tanpa unit
req POST /users "$SA" '{"nama":"Uji Kelola","email":"kelola35@inventrack.local","kata_sandi":"inventrack123","peran":"Pegawai","peran_tambahan":"Auditor","unit_id":5}'
check_eq "S35 buat pengguna dengan unit + peran tambahan → 201" "201" "$CODE"
KELOLA_ID="$(jqget '.data.id')"
check_eq "S35 peran tambahan tersimpan" "Auditor" "$(jqget '.data.peran_tambahan')"
req POST /users "$SA" '{"nama":"Uji Tanpa Unit","email":"tanpaunit35@inventrack.local","kata_sandi":"inventrack123","peran":"Pegawai"}'
check_eq "S35 buat pengguna tanpa unit → 201" "201" "$CODE"

# --- (A1) ubah profil/peran/peran tambahan/unit lewat PUT /users/:id
req PUT "/users/$KELOLA_ID" "$SA" '{"nama":"Uji Kelola Berubah","peran":"Admin Unit","peran_tambahan":"","unit_id":4}'
check_eq "S35 ubah pengguna → 200" "200" "$CODE"
check_eq "S35 nama berubah" "Uji Kelola Berubah" "$(jqget '.data.nama')"
check_eq "S35 peran berubah" "Admin Unit" "$(jqget '.data.peran')"
req GET /users "$SA"
check_contains "S35 daftar pengguna memuat hasil ubah" "$BODY" "Uji Kelola Berubah"

# --- (A1) token mati saat dinonaktifkan; pulih saat diaktifkan lagi
KELOLA_T="$(login kelola35@inventrack.local)"
req GET /auth/me "$KELOLA_T"
check_eq "S35 token pengguna aktif → 200" "200" "$CODE"
req PUT "/users/$KELOLA_ID" "$SA" '{"aktif":false}'
check_eq "S35 nonaktifkan pengguna → 200" "200" "$CODE"
req GET /auth/me "$KELOLA_T"
check_eq "S35 token pengguna yang dinonaktifkan langsung mati → 401" "401" "$CODE"
req POST /auth/login "" '{"email":"kelola35@inventrack.local","kata_sandi":"inventrack123"}'
check_eq "S35 login saat nonaktif → 401" "401" "$CODE"
req PUT "/users/$KELOLA_ID" "$SA" '{"aktif":true}'
check_eq "S35 aktifkan lagi → 200" "200" "$CODE"
KELOLA_T="$(login kelola35@inventrack.local)"
[ -n "$KELOLA_T" ] && ok "S35 login pulih sesudah diaktifkan lagi" || fail "S35 login pulih sesudah diaktifkan lagi"

# --- (A2) reset kata sandi oleh Owner
req PUT "/users/$KELOLA_ID" "$SA" '{"kata_sandi":"sandiReset35"}'
check_eq "S35 Owner mereset sandi akun turunan → 200" "200" "$CODE"
req POST /auth/login "" '{"email":"kelola35@inventrack.local","kata_sandi":"inventrack123"}'
check_eq "S35 sandi lama sesudah direset → 401" "401" "$CODE"
req POST /auth/login "" '{"email":"kelola35@inventrack.local","kata_sandi":"sandiReset35"}'
check_eq "S35 sandi hasil reset → 200" "200" "$CODE"
KELOLA_T="$(jqget '.data.token // empty')"
req PUT "/users/$KELOLA_ID" "$SA" '{"kata_sandi":"pendek"}'
check_eq "S35 reset sandi kurang dari 8 karakter → 422" "422" "$CODE"

# --- Isolasi: Owner perusahaan lain tidak dapat menyentuh pengguna ini
req POST /auth/register "" '{"nama_perusahaan":"PT Uji Tetangga","nama":"Tetangga Uji","email":"ownertetangga35@uji.local","kata_sandi":"inventrack123"}'
check_eq "S35 register perusahaan tetangga → 201" "201" "$CODE"
OT35="$(jqget '.data.token // empty')"
req PUT "/users/$KELOLA_ID" "$OT35" '{"nama":"Dibajak Tetangga"}'
check_eq "S35 Owner perusahaan lain ubah pengguna tenant ini → 404" "404" "$CODE"

# --- (A3) ganti kata sandi MANDIRI (PUT /auth/sandi)
req PUT /auth/sandi "" '{"sandi_saat_ini":"sandiReset35","sandi_baru":"sandiMandiri35"}'
check_eq "S35 ganti sandi mandiri tanpa token → 401" "401" "$CODE"
req PUT /auth/sandi "$KELOLA_T" '{"sandi_saat_ini":"bukan-sandi-saya","sandi_baru":"sandiMandiri35"}'
check_eq "S35 sandi saat ini salah → 401" "401" "$CODE"
check_contains "S35 pesan 401: kata sandi saat ini salah" "$BODY" "Kata sandi saat ini salah"
req PUT /auth/sandi "$KELOLA_T" '{"sandi_saat_ini":"sandiReset35","sandi_baru":"pendek"}'
check_eq "S35 sandi baru kurang dari 8 karakter → 422" "422" "$CODE"
req PUT /auth/sandi "$KELOLA_T" '{"sandi_saat_ini":"sandiReset35","sandi_baru":"sandiReset35"}'
check_eq "S35 sandi baru sama dengan sandi lama → 422" "422" "$CODE"
req PUT /auth/sandi "$KELOLA_T" '{"sandi_saat_ini":"sandiReset35","sandi_baru":"        "}'
check_eq "S35 sandi baru hanya spasi → 422" "422" "$CODE"
req PUT /auth/sandi "$KELOLA_T" '{"sandi_saat_ini":"sandiReset35","sandi_baru":"sandiMandiri35"}'
check_eq "S35 ganti sandi mandiri → 200" "200" "$CODE"
check_eq "S35 pesan sukses ganti sandi mandiri" "Kata sandi berhasil diubah." "$(jqget '.data.pesan')"
req GET /auth/me "$KELOLA_T"
check_eq "S35 sesi tetap hidup sesudah ganti sandi → 200" "200" "$CODE"
req POST /auth/login "" '{"email":"kelola35@inventrack.local","kata_sandi":"sandiReset35"}'
check_eq "S35 login sandi lama sesudah ganti mandiri → 401" "401" "$CODE"
req POST /auth/login "" '{"email":"kelola35@inventrack.local","kata_sandi":"sandiMandiri35"}'
check_eq "S35 login sandi mandiri baru → 200" "200" "$CODE"
KELOLA_T="$(jqget '.data.token // empty')"
req PUT /auth/sandi "$KELOLA_T" '{"sandi_saat_ini":"sandiMandiri35","sandi_baru":"inventrack123"}'
check_eq "S35 kembalikan sandi mandiri ke bawaan → 200" "200" "$CODE"

# --- (A6) ubah nama tampil mandiri (PUT /auth/profil)
KELOLA_T="$(login kelola35@inventrack.local)"
req PUT /auth/profil "$KELOLA_T" '{"nama":""}'
check_eq "S35 ubah nama kosong → 422" "422" "$CODE"
req PUT /auth/profil "$KELOLA_T" '{"nama":"Nama Mandiri 35"}'
check_eq "S35 ubah nama mandiri → 200" "200" "$CODE"
check_eq "S35 nama pada respons berubah" "Nama Mandiri 35" "$(jqget '.data.nama')"
req GET /auth/me "$KELOLA_T"
check_eq "S35 /auth/me memuat nama mandiri baru" "Nama Mandiri 35" "$(jqget '.data.nama')"
req PUT /auth/profil "$KELOLA_T" '{"nama":"Uji Kelola Berubah"}'
check_eq "S35 kembalikan nama mandiri → 200" "200" "$CODE"

# --- (B) org.nama & kop cetak per tenant
req POST /auth/register "" '{"nama_perusahaan":"PT Kop Dinamis","nama":"Kop Uji","email":"ownerkop35@uji.local","kata_sandi":"inventrack123"}'
check_eq "S35 register perusahaan kop → 201" "201" "$CODE"
OKOP35="$(jqget '.data.token // empty')"
req GET /settings "$OKOP35"
check_eq "S35 org.nama perusahaan baru = namanya sendiri" "PT Kop Dinamis" "$(printf '%s' "$BODY" | jq -r '.data[] | select(.kunci=="org.nama") | .nilai')"
check_eq "S35 nilai bawaan org.nama yang tampil = nama sendiri" "PT Kop Dinamis" "$(printf '%s' "$BODY" | jq -r '.data[] | select(.kunci=="org.nama") | .nilai_bawaan')"
req GET /reports/kib/print "$OKOP35"
check_contains "S35 kop KIB perusahaan baru memuat namanya sendiri" "$BODY" "PT Kop Dinamis"
check_not_contains "S35 kop KIB perusahaan baru TIDAK memuat nama perusahaan pertama" "$BODY" "PT Nusantara Karya"
req PUT /settings "$OKOP35" '{"org.nama":""}'
check_eq "S35 kosongkan org.nama → 200" "200" "$CODE"
req GET /reports/kib/print "$OKOP35"
check_contains "S35 kop sesudah org.nama dikosongkan tetap nama sendiri" "$BODY" "PT Kop Dinamis"
check_not_contains "S35 kop sesudah dikosongkan TIDAK jatuh ke perusahaan pertama" "$BODY" "PT Nusantara Karya"
req PUT /settings "$OKOP35" '{"org.nama":"PT Kop Berubah"}'
check_eq "S35 ubah org.nama perusahaan → 200" "200" "$CODE"
req GET /reports/kib/print "$OKOP35"
check_contains "S35 kop mengikuti org.nama yang diubah" "$BODY" "PT Kop Berubah"

# Pembersihan S35: perusahaan uji dihapus; pengguna uji tenant 1
# dinonaktifkan (penghapusan akun memang bukan fitur — lihat §31).
req PUT "/users/$KELOLA_ID" "$SA" '{"aktif":false}' >/dev/null
bersih_perusahaan "PT Uji Tetangga"
bersih_perusahaan "PT Kop Dinamis"

# =============================================================================
section "S36 PAGINATION SERVER OPT-IN (ronde UX 2026-11-04, §32)"
# Kontrak pagination preventif: TANPA parameter halaman → array utuh
# seperti sebelumnya (konsumen lama & dropdown tidak berubah); DENGAN
# ?halaman&per_halaman → envelope {daftar,total,halaman,per_halaman}
# dengan total == jumlah array utuh, halaman di luar jangkauan →
# daftar [] (bukan null), filter tetap berlaku, dan total tenant
# lain tidak bocor (perusahaan baru mulai dari 0).
# =============================================================================
SA="$(login superadmin@inventrack.local)"

cek_paginasi() { # $1=path $2=label [$3=path legacy bila berbeda]
  req GET "${3:-$1}" "$SA"
  local legacy_n total uk1 exp baris1 baris2
  legacy_n="$(printf '%s' "$BODY" | jq -r '.data | length')"
  req GET "$1?halaman=1&per_halaman=2" "$SA"
  check_eq "S36 $2 mode halaman → 200" "200" "$CODE"
  total="$(jqget '.data.total')"
  check_eq "S36 $2 total envelope == jumlah array utuh" "$legacy_n" "$total"
  check_eq "S36 $2 per_halaman tercatat" "2" "$(jqget '.data.per_halaman')"
  exp=2; [ "$legacy_n" -lt 2 ] && exp="$legacy_n"
  uk1="$(printf '%s' "$BODY" | jq -r '.data.daftar | length')"
  check_eq "S36 $2 ukuran halaman 1" "$exp" "$uk1"
  baris1="$(printf '%s' "$BODY" | jq -c '.data.daftar[0]')"
  if [ "$legacy_n" -gt 2 ]; then
    req GET "$1?halaman=2&per_halaman=2" "$SA"
    baris2="$(printf '%s' "$BODY" | jq -c '.data.daftar[0]')"
    if [ "$baris1" != "$baris2" ] && [ "$baris2" != "null" ]; then
      ok "S36 $2 halaman 2 mulai dari baris berbeda"
    else
      fail "S36 $2 halaman 2 mulai dari baris berbeda — baris sama/null"
    fi
  fi
  req GET "$1?halaman=999&per_halaman=2" "$SA"
  check_eq "S36 $2 halaman di luar jangkauan → daftar []" "[]" "$(printf '%s' "$BODY" | jq -c '.data.daftar')"
}

cek_paginasi "/items" "items"
cek_paginasi "/loans" "loans"
cek_paginasi "/goods-receipts" "receipts"
cek_paginasi "/basts" "basts"
cek_paginasi "/approvals" "approvals"
cek_paginasi "/mutations" "mutations"
cek_paginasi "/disposals" "disposals"
cek_paginasi "/maintenance" "maintenance"
cek_paginasi "/opname" "opname"
cek_paginasi "/users" "users"
# /logs legacy dibatasi bawaan 100 baris; repo membatasi parameter
# limit pada maksimum 500 (>500 jatuh ke 100) — pembanding utuhnya
# meminta 500 agar setara dengan total envelope.
cek_paginasi "/logs" "logs" "/logs?limit=500"

# Filter tetap berlaku di mode halaman (total menyempit, bukan total utuh).
req GET "/items" "$SA"
ITEM_SEMUA="$(printf '%s' "$BODY" | jq -r '.data | length')"
KAT_S36="$(printf '%s' "$BODY" | jq -r '[.data[].kategori | select(test(" ") | not)][0] // .data[0].kategori')"
req GET "/items?kategori=$KAT_S36" "$SA"
ITEM_KAT="$(printf '%s' "$BODY" | jq -r '.data | length')"
req GET "/items?kategori=$KAT_S36&halaman=1&per_halaman=2" "$SA"
check_eq "S36 items filter kategori di mode halaman: total == array terfilter" "$ITEM_KAT" "$(jqget '.data.total')"
if [ "$ITEM_KAT" -lt "$ITEM_SEMUA" ]; then
  ok "S36 items filter kategori memang menyempitkan total"
else
  fail "S36 items filter kategori memang menyempitkan total — $ITEM_KAT !< $ITEM_SEMUA"
fi

# Isolasi tenant pada total: perusahaan yang baru terdaftar mulai 0.
req POST /auth/register "" '{"nama_perusahaan":"PT Uji Halaman 36","nama":"Halaman Uji","email":"ownerhal36@uji.local","kata_sandi":"inventrack123"}'
check_eq "S36 register perusahaan uji halaman → 201" "201" "$CODE"
OHAL36="$(jqget '.data.token // empty')"
req GET "/items?halaman=1&per_halaman=2" "$OHAL36"
check_eq "S36 total items perusahaan baru = 0 (tidak bocor dari tenant 1)" "0" "$(jqget '.data.total')"
req GET "/users?halaman=1&per_halaman=2" "$OHAL36"
check_eq "S36 total users perusahaan baru = 1 (owner-nya sendiri)" "1" "$(jqget '.data.total')"
bersih_perusahaan "PT Uji Halaman 36"

# =============================================================================
echo
echo "==================================================================="
TOTAL=$((PASS+FAIL))
echo "REGRESI GABUNGAN InvenTrack: $PASS/$TOTAL pemeriksaan lulus, $FAIL gagal."
if [ "$FAIL" -gt 0 ]; then
  echo "Pemeriksaan yang gagal:$GAGAL_LIST"
  echo "Petunjuk debug: jalankan ulang dengan KEEP=1 agar folder sementara (termasuk log server uji) tidak dihapus."
  exit 1
fi
echo "SEMUA PEMERIKSAAN LULUS."
exit 0
