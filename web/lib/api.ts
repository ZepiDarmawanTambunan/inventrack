// Klien API InvenTrack — satu pintu untuk semua panggilan ke backend Go.
// Token JWT diambil dari store auth (zustand); setiap respons mengikuti
// format seragam backend: sukses {"data": ...}, gagal {"error": "..."}.
// NEXT_PUBLIC_API_URL boleh berbentuk origin ("http://localhost:8080")
// atau alamat dasar lengkap ("http://localhost:8080/api/v1", bentuk yang
// ditulis di .env sebagai API_PUBLIC_URL) — keduanya dinormalkan ke
// origin, karena semua jalur di bawah selalu diawali "/api/v1".
export const API_URL = (
  process.env.NEXT_PUBLIC_API_URL || "http://localhost:8080"
)
  .replace(/\/+$/, "")
  .replace(/\/api\/v1$/, "");

/** Ringkasan langganan efektif perusahaan (SaaS Fase 1). */
export interface LanggananInfo {
  status_efektif: "trial" | "aktif" | "kedaluwarsa" | "suspend";
  jenis?: string; // trial | berbayar | manual
  berakhir?: string;
  sisa_hari: number;
}

/** Paket langganan yang dijual platform (GET /billing/paket). */
export interface PaketLangganan {
  id: number;
  nama: string;
  durasi_bulan: number;
  harga: number;
  keterangan?: string;
  aktif: boolean;
  urutan: number;
}

/** Konfigurasi publik platform (Fase 2): untuk memuat Snap JS. */
export interface KonfigurasiPublik {
  midtrans_terkonfigurasi: boolean;
  midtrans_client_key: string;
  midtrans_mode: string; // sandbox | production
  google_terkonfigurasi: boolean;
  google_client_id: string;
  google_aktif?: boolean;
  /** Branding efektif konteks pra-login: lapisan global Master
   *  (perusahaan belum diketahui sebelum masuk). */
  branding?: BrandingInfo;
}

/** Branding UI efektif (resolusi perusahaan → global → bawaan kode). */
export interface BrandingInfo {
  judul: string;
  warna_primer: string;
  warna_sekunder: string;
  logo_ada: boolean;
  favicon_ada: boolean;
  logo_url?: string;
  favicon_url?: string;
}

/** Nilai branding mentah satu lapis (perusahaan / global). */
export interface NilaiBranding {
  judul: string;
  warna_primer: string;
  warna_sekunder: string;
  logo_ada: boolean;
  favicon_ada: boolean;
}

/** Respons GET /pengaturan/branding. */
export interface BrandingView {
  efektif: BrandingInfo;
  perusahaan: NilaiBranding;
  global: NilaiBranding;
}

/** Status billing perusahaan sendiri (GET /billing/status). */
export interface StatusBilling {
  langganan: {
    status_efektif: string;
    jenis?: string;
    mulai?: string;
    berakhir?: string;
    sisa_hari: number;
    nama_paket?: string;
    plan_id?: number;
  };
  riwayat_langganan: {
    id: number;
    jenis: string;
    status: string;
    mulai: string;
    berakhir: string;
    plan_id?: number;
    nama_paket?: string;
    payment_id?: number;
  }[];
  riwayat_pembayaran: {
    id: number;
    order_id: string;
    plan_id?: number;
    nama_paket?: string;
    jumlah: number;
    status: string; // menunggu | lunas | gagal | kedaluwarsa
    dibuat_pada?: string;
    paid_at?: string;
  }[];
}

/** Hasil checkout: token untuk membuka Snap popup. */
export interface HasilCheckout {
  order_id: string;
  snap_token: string;
  redirect_url: string;
  jumlah: number;
}

/** Ringkasan monitoring platform untuk akun Master (Fase 3: diperluas). */
export interface RingkasanMaster {
  total_perusahaan: number;
  trial: number;
  aktif: number;
  kedaluwarsa: number;
  suspend: number;
  total_akun: number;
  /** SaaS Fase 4: tiket pengaduan yang masih terbuka. */
  tiket_terbuka: number;
  pendapatan: { total_lunas: number; bulan_ini: number };
  berakhir_7_hari: { id: number; nama: string; berakhir: string; sisa_hari: number }[];
  pendaftaran_terbaru: {
    id: number;
    nama: string;
    status_efektif: string;
    dibuat_pada: string;
  }[];
  pembayaran_terbaru: PembayaranMaster[];
}

// ---- Panel Master penuh (SaaS Fase 3) ----

/** Satu perusahaan pada daftar panel Master. */
export interface PerusahaanMaster {
  id: number;
  nama: string;
  status: string; // aktif | suspend (status baris companies)
  owner?: { id: number; nama: string };
  owner_email?: string;
  jml_akun: number;
  jml_barang: number;
  langganan: LanggananInfo;
  dibuat_pada: string;
}

/** Satu akun tenant pada panel Master. */
export interface AkunMaster {
  id: number;
  nama: string;
  email: string;
  peran: string;
  peran_tambahan?: string;
  aktif: boolean;
  dibuat_pada?: string;
  perusahaan?: { id: number; nama: string };
}

/** Satu pembayaran lintas perusahaan pada panel Master. */
export interface PembayaranMaster {
  id: number;
  perusahaan: { id: number; nama: string };
  plan_id?: number;
  nama_paket?: string;
  order_id: string;
  jumlah: number;
  status: string; // menunggu | lunas | gagal | kedaluwarsa
  dibuat_pada?: string;
  paid_at?: string;
}

/** Detail lengkap satu perusahaan untuk panel Master. */
export interface DetailPerusahaanMaster {
  perusahaan: { id: number; nama: string; status: string; dibuat_pada: string };
  owner?: AkunMaster;
  langganan: LanggananInfo;
  akun: AkunMaster[];
  hitungan: { barang: number; peminjaman: number; pengajuan: number };
  riwayat_langganan: {
    id: number;
    jenis: string;
    status: string;
    mulai: string;
    berakhir: string;
    plan_id?: number;
    nama_paket?: string;
    payment_id?: number;
  }[];
  riwayat_pembayaran: PembayaranMaster[];
}

/** Pengaturan platform dari sisi Master (token TER-MASKING). */
export interface StatusRahasia {
  diatur: boolean;
  ekor?: string;
}
export interface PengaturanPlatform {
  midtrans_mode: string; // sandbox | production
  midtrans_server_key: StatusRahasia;
  midtrans_client_key: StatusRahasia;
  google_client_id: string;
  google_client_secret: StatusRahasia;
  google_aktif: boolean;
  /** Fase 4: redirect_uri efektif dari konfigurasi server —
   *  daftarkan persis di Google Cloud Console. */
  google_redirect_uri?: string;
  /** Branding global (nilai mentah lapisan Master; "" = belum diatur). */
  branding_judul?: string;
  branding_warna_primer?: string;
  branding_warna_sekunder?: string;
  branding_logo_ada?: boolean;
  branding_favicon_ada?: boolean;
}

/** Body PUT /master/pengaturan (parsial; kosong = tidak berubah). */
export interface PengaturanPlatformInput {
  midtrans_mode?: string;
  midtrans_server_key?: string;
  midtrans_client_key?: string;
  google_client_id?: string;
  google_client_secret?: string;
  google_aktif?: boolean;
  /** Branding global teks: tidak dikirim = tidak berubah;
   *  "" = dibuang (kembali ke bawaan kode); nilai = divalidasi server. */
  branding_judul?: string;
  branding_warna_primer?: string;
  branding_warna_sekunder?: string;
  hapus_midtrans_server_key?: boolean;
  hapus_midtrans_client_key?: boolean;
  hapus_google_client_id?: boolean;
  hapus_google_client_secret?: boolean;
}

export interface Halaman<T> {
  daftar: T[];
  total: number;
  halaman: number;
  per_halaman: number;
}

/** Satu baris Log Aktivitas (GET /logs) — kini juga tersedia
 *  sebagai klien terpaginasi (S36) untuk konsumen daftar log. */
export interface LogAktivitas {
  id: number;
  user_id?: number;
  pengguna: string;
  aksi: string;
  entitas: string;
  entitas_id: string;
  keterangan: string;
  alasan?: string;
  perubahan?: string;
  waktu: string;
}

// ---- Tiket pengaduan (SaaS Fase 4) ----

/** Satu tiket pengaduan perusahaan ke Master platform. */
export interface Tiket {
  id: number;
  company_id: number;
  dibuat_oleh: number;
  kategori: string; // Teknis | Pembayaran | Akun | Lainnya
  prioritas: string; // Rendah | Sedang | Tinggi
  judul: string;
  status: string; // baru | diproses | menunggu | selesai | ditutup
  progres: number; // 0..100
  dibuat_pada: string;
  diperbarui_pada: string;
  ditutup_pada?: string;
  nama_pembuat?: string;
  nama_perusahaan?: string;
}

/** Satu pesan dalam utas tiket. */
export interface TiketPesan {
  id: number;
  ticket_id: number;
  pengirim_id?: number;
  sisi: string; // owner | master | sistem
  isi: string;
  dibuat_pada: string;
  nama_pengirim?: string;
}

/** Daftar tiket berpaginasi + hitungan per status. */
export type DaftarTiket = Halaman<Tiket> & {
  hitungan: Record<string, number>;
};

/** Detail tiket: tiket + utas (+ konteks untuk Master). */
export interface DetailTiket {
  tiket: Tiket;
  pesan: TiketPesan[];
  perusahaan?: { id: number; nama: string };
  pembuat?: { id: number; nama: string; email: string };
}

export interface User {
  id: number;
  nama: string;
  email: string;
  peran: string;
  peran_tambahan?: string;
  unit_id?: number;
  unit_kerja?: string;
  aktif: boolean;
  /** Hak akses efektif dari server (RBAC dinamis): kunci menu & aksi. */
  hak_akses?: { menu: string[]; aksi: string[] };
  /** SaaS: "master" untuk akun Master platform, "tenant" untuk akun perusahaan. */
  jenis_akun?: "master" | "tenant";
  /** SaaS: perusahaan pemilik akun (tidak ada untuk Master). */
  perusahaan?: { id: number; nama: string };
  /** SaaS: status langganan efektif perusahaan (tidak ada untuk Master). */
  langganan?: LanggananInfo;
  /** Branding efektif: tenant → branding perusahaannya (berlaku
   *  untuk semua akun perusahaan), Master → branding global. */
  branding?: BrandingInfo;
}

/** Peran & matriks izinnya (RBAC dinamis, dikelola Owner). */
export interface RoleInfo {
  id: number;
  nama: string;
  label: string;
  cakupan: string; // semua_unit | unit_sendiri
  sistem: boolean;
  izin: string[];
  jumlah_pengguna: number;
}
export interface IzinKatalog {
  kunci: string;
  label: string;
  grup: string;
}

export interface Item {
  id: number;
  kode: string;
  nama: string;
  kategori: string;
  merk: string;
  lokasi_kode: string;
  lokasi: string;
  lokasi_detail: string;
  unit_kerja: string;
  penanggung_jawab: string;
  kondisi: string;
  status: string;
  nilai_perolehan: number;
  nilai_buku: number;
  tahun_perolehan: number;
  sumber_perolehan: string;
  gr_ref?: string;
  label_sementara?: boolean;
  nomor_seri?: string;
  keadaan_seri?: string;
}

export interface DashboardData {
  total_aset: number;
  total_nilai_perolehan: number;
  total_nilai_buku: number;
  akumulasi_penyusutan: number;
  total_lokasi: number;
  per_kategori: { kategori: string; jumlah: number; nilai_perolehan: number; nilai_buku: number }[];
  per_kondisi: Record<string, number>;
  per_status: Record<string, number>;
  perlu_perhatian_jumlah: number;
  perlu_perhatian: Item[];
  stok_menipis: { kode: string; nama: string; satuan: string; jumlah: number; minimum: number; gudang: string }[];
}

export interface LocationOption {
  kode: string;
  nama: string;
  jenis: string;
  detail: string;
  unit_kerja: string;
}

export interface Stock {
  id: number;
  kode: string;
  nama: string;
  satuan: string;
  jumlah: number;
  minimum: number;
  gudang: string;
}

export interface Evidence {
  id: number;
  ref_tipe: string;
  ref_id: string;
  jenis: string;
  nama_berkas: string;
  tipe_konten: string;
  ukuran_byte: number;
  kode_aset?: string;
  petugas: string;
  diunggah_pada: string;
  watermark: string;
}

export interface GoodsReceipt {
  id: number;
  no_gr: string;
  no_po: string;
  pengirim: string;
  nama_barang: string;
  kategori: string;
  jenis: string;
  kode_stok?: string;
  gudang_kode: string;
  jumlah_dipesan: number;
  jumlah_diterima: number;
  jumlah_ditolak: number;
  jumlah_sisa: number;
  status_po: string;
  item_terdaftar_id?: number;
  jumlah_terdaftar: number;
  petugas: string;
  dibuat_pada: string;
}

export interface Bast {
  id: number;
  no_bast: string;
  item_id: number;
  kode_barang: string;
  jenis: string;
  dari: string;
  kepada: string;
  lokasi_tujuan?: string;
  tanggal: string;
  status: string;
  petugas: string;
}

export interface Loan {
  id: number;
  no_peminjaman: string;
  item_id: number;
  pengajuan_id?: number;
  kode_barang: string;
  peminjam: string;
  unit_peminjam: string;
  tanggal_kembali: string;
  keperluan?: string;
  status: string;
  disetujui_oleh?: string;
  no_bast?: string;
  bukti_keluar_id?: number;
  bukti_masuk_id?: number;
  keluar_pada?: string;
  kembali_pada?: string;
  hari_terlambat: number;
}

// sesiBerakhir menangani token kedaluwarsa/ditolak (401) secara
// terpusat (Ronde Review): sebelumnya 401 hanya menjadi pesan error
// abadi di halaman — pengguna terdampar dengan token mati dan harus
// keluar manual. Kini simpanan sesi dibersihkan dan pengguna
// diarahkan ke halaman login dengan anggun.
//
// Pengaman balapan (temuan uji browser): sesi HANYA diakhiri bila
// request yang menerima 401 benar-benar MEMBAWA token sesi yang saat
// ini aktif (tokenDipakai === token tersimpan). Request bootstrap
// tanpa token, atau request basi yang masih memakai token sesi
// sebelumnya, tidak boleh menendang sesi yang sah — pemanggil wajib
// menyerahkan token yang dipakainya.
export function sesiBerakhir(tokenDipakai?: string | null) {
  if (typeof window === "undefined") return;
  if (!tokenDipakai) return;
  try {
    const mentah = localStorage.getItem("inventrack-auth");
    const aktif = mentah
      ? ((JSON.parse(mentah) as { state?: { token?: string | null } }).state?.token ?? null)
      : null;
    if (aktif && tokenDipakai !== aktif) return; // 401 milik sesi lain — abaikan
    localStorage.removeItem("inventrack-auth");
  } catch { /* abaikan */ }
  if (!window.location.pathname.startsWith("/login")) {
    window.location.assign("/login");
  }
}

async function request<T>(path: string, token: string | null, init?: RequestInit): Promise<T> {
  const res = await fetch(`${API_URL}/api/v1${path}`, {
    ...init,
    headers: {
      "Content-Type": "application/json",
      ...(token ? { Authorization: `Bearer ${token}` } : {}),
      ...(init?.headers || {}),
    },
  });
  const body = await res.json().catch(() => ({}));
  if (!res.ok) {
    if (res.status === 401) sesiBerakhir(token);
    throw new Error(body.error || `Permintaan gagal (${res.status})`);
  }
  return body.data as T;
}

// bukaCetak membuka dokumen cetak (BAST/BA/laporan) di tab baru
// DENGAN token (Ronde Review): tautan <a href> polos tidak membawa
// header Authorization, sehingga semua tombol Cetak dulu berakhir
// pada halaman {"error":"token tidak ada — silakan login"}.
// Dokumen diambil sebagai blob lalu dibuka; jendela kosong dibuka
// lebih dulu (di dalam gestur klik) agar tidak diblokir popup
// blocker. path boleh "/basts/1/print" atau lengkap "/api/v1/…"
// (tautan_cetak dari endpoint dokumen sudah memuat prefiksnya).
export async function bukaCetak(token: string, path: string): Promise<void> {
  const win = typeof window !== "undefined" ? window.open("", "_blank") : null;
  try {
    const url = path.startsWith("/api/v1") ? `${API_URL}${path}` : `${API_URL}/api/v1${path}`;
    const res = await fetch(url, { headers: { Authorization: `Bearer ${token}` } });
    if (!res.ok) {
      const body = await res.json().catch(() => ({}));
      if (res.status === 401) sesiBerakhir(token);
      throw new Error(body.error || `Gagal membuka dokumen (${res.status})`);
    }
    const blob = await res.blob();
    const objUrl = URL.createObjectURL(blob);
    if (win) {
      win.location.href = objUrl;
    } else {
      window.open(objUrl, "_blank");
    }
    setTimeout(() => URL.revokeObjectURL(objUrl), 60_000);
  } catch (e) {
    if (win) win.close();
    throw e;
  }
}

export const apiRoles = {
  list: (token: string) =>
    request<{ katalog: IzinKatalog[]; peran: RoleInfo[] }>("/roles", token),
  create: (token: string, body: { nama: string; label: string; cakupan: string; izin: string[] }) =>
    request<RoleInfo>("/roles", token, { method: "POST", body: JSON.stringify(body) }),
  update: (token: string, nama: string, body: { label: string; cakupan: string }) =>
    request<RoleInfo>(`/roles/${encodeURIComponent(nama)}`, token, {
      method: "PUT",
      body: JSON.stringify(body),
    }),
  setPermissions: (token: string, nama: string, izin: string[]) =>
    request<RoleInfo>(`/roles/${encodeURIComponent(nama)}/permissions`, token, {
      method: "PUT",
      body: JSON.stringify({ izin }),
    }),
  remove: (token: string, nama: string) =>
    request<{ terhapus: string }>(`/roles/${encodeURIComponent(nama)}`, token, { method: "DELETE" }),
};

export const api = {
  login: (email: string, kata_sandi: string) =>
    request<{ token: string; user: User }>("/auth/login", null, {
      method: "POST",
      body: JSON.stringify({ email, kata_sandi }),
    }),
  // SaaS Fase 1: pendaftaran perusahaan baru (publik) — membalas
  // token + profil Owner pertama (auto-login), termasuk
  // perusahaan & langganan trial-nya.
  register: (nama_perusahaan: string, nama: string, email: string, kata_sandi: string) =>
    request<{ token: string; user: User }>("/auth/register", null, {
      method: "POST",
      body: JSON.stringify({ nama_perusahaan, nama, email, kata_sandi }),
    }),
  me: (token: string) => request<User>("/auth/me", token),
  // Layanan mandiri akun (2026-11-02): ubah nama tampil sendiri.
  // Email/peran/unit tetap wewenang admin (PUT /users/:id).
  ubahProfil: (token: string, nama: string) =>
    request<User>("/auth/profil", token, {
      method: "PUT",
      body: JSON.stringify({ nama }),
    }),
  // Ganti kata sandi sendiri (PUT /auth/sandi). Fetch khusus, BUKAN
  // request() — sama seperti gantiSandi Master: 401 dari endpoint
  // ini berarti "kata sandi saat ini salah", sesi pemanggil tetap
  // sah, jadi penangan sesi-berakhir umum TIDAK boleh dipanggil
  // (kalau dipanggil, pengguna terlempar ke /login hanya karena
  // salah mengetik sandi lamanya).
  gantiSandiSendiri: async (
    token: string,
    b: { sandi_saat_ini: string; sandi_baru: string }
  ): Promise<{ pesan: string }> => {
    const res = await fetch(`${API_URL}/api/v1/auth/sandi`, {
      method: "PUT",
      headers: {
        "Content-Type": "application/json",
        Authorization: `Bearer ${token}`,
      },
      body: JSON.stringify(b),
    });
    const body = await res.json().catch(() => ({}));
    if (!res.ok) {
      throw new Error(body.error || `Gagal mengubah kata sandi (${res.status})`);
    }
    return body.data as { pesan: string };
  },
  // SaaS Fase 1: paket langganan aktif (halaman Langganan).
  plans: (token: string) => request<PaketLangganan[]>("/billing/paket", token),
  // SaaS Fase 2: konfigurasi publik (client key Snap & mode) untuk
  // pengguna terautentikasi mana pun.
  publicConfig: (token: string) =>
    request<KonfigurasiPublik>("/platform/public-config", token),
  // SaaS Fase 4: varian ANONIM konfigurasi publik — endpoint-nya
  // memang publik (semua nilai di dalamnya publik menurut desain),
  // dibutuhkan halaman login/daftar SEBELUM sesi ada untuk
  // memutuskan tombol "Lanjutkan dengan Google" aktif atau tidak.
  konfigurasiPublik: () => request<KonfigurasiPublik>("/platform/public-config", null),
  // SaaS Fase 2: status + riwayat billing perusahaan sendiri
  // (server menjaga dengan izin billing.kelola).
  billingStatus: (token: string) => request<StatusBilling>("/billing/status", token),
  // SaaS Fase 2: mulai checkout Snap untuk satu paket.
  billingCheckout: (token: string, plan_id: number) =>
    request<HasilCheckout>("/billing/checkout", token, {
      method: "POST",
      body: JSON.stringify({ plan_id }),
    }),
  // SaaS Fase 1: ringkasan monitoring platform (khusus Master).
  masterSummary: (token: string) => request<RingkasanMaster>("/master/ringkasan", token),
  dashboard: (token: string) => request<DashboardData>("/dashboard", token),
  items: (token: string, params: Record<string, string> = {}) => {
    const qs = new URLSearchParams(
      Object.entries(params).filter(([, v]) => v !== "")
    ).toString();
    return request<Item[]>(`/items${qs ? `?${qs}` : ""}`, token);
  },
  // Varian terpaginasi (S36): server menjawab amplop Halaman<T>
  // hanya bila parameter halaman/per_halaman dikirim.
  itemsHalaman: (token: string, params: Record<string, string>, halaman: number, perHalaman = 25) => {
    const qs = new URLSearchParams(
      Object.entries(params).filter(([, v]) => v !== "")
    );
    qs.set("halaman", String(halaman));
    qs.set("per_halaman", String(perHalaman));
    return request<Halaman<Item>>(`/items?${qs.toString()}`, token);
  },
  logsHalaman: (token: string, halaman: number, perHalaman = 25) =>
    request<Halaman<LogAktivitas>>(`/logs?halaman=${halaman}&per_halaman=${perHalaman}`, token),
  locations: (token: string) => request<LocationOption[]>("/locations", token),
  categories: (token: string) =>
    request<{ id: number; nama: string }[]>("/categories", token),
  createItem: (token: string, payload: Record<string, unknown>) =>
    request<Item>("/items", token, {
      method: "POST",
      body: JSON.stringify(payload),
    }),
  item: (token: string, id: number) => request<Item>(`/items/${id}`, token),

  // ---- M2 ----
  uploadEvidence: async (
    token: string,
    fields: { ref_tipe: string; ref_id: string; jenis: string; kode_aset?: string; catatan?: string },
    file: File
  ): Promise<Evidence> => {
    const fd = new FormData();
    fd.append("berkas", file);
    for (const [k, v] of Object.entries(fields)) if (v) fd.append(k, v);
    const res = await fetch(`${API_URL}/api/v1/evidence`, {
      method: "POST",
      headers: { Authorization: `Bearer ${token}` },
      body: fd,
    });
    const body = await res.json().catch(() => ({}));
    if (!res.ok) {
      if (res.status === 401) sesiBerakhir(token);
      throw new Error(body.error || `Unggahan gagal (${res.status})`);
    }
    return body.data as Evidence;
  },
  evidenceByAsset: (token: string, kode: string) =>
    request<Evidence[]>(`/evidence?kode_aset=${encodeURIComponent(kode)}`, token),
  stocks: (token: string) => request<Stock[]>("/stocks", token),
  receipts: (token: string) => request<GoodsReceipt[]>("/goods-receipts", token),
  receiptsHalaman: (token: string, halaman: number, perHalaman = 25) =>
    request<Halaman<GoodsReceipt>>(`/goods-receipts?halaman=${halaman}&per_halaman=${perHalaman}`, token),
  createReceipt: (token: string, payload: Record<string, unknown>) =>
    request<GoodsReceipt>("/goods-receipts", token, { method: "POST", body: JSON.stringify(payload) }),
  registerReceipt: (token: string, id: number, payload: Record<string, unknown>) =>
    request<Item>(`/goods-receipts/${id}/register`, token, { method: "POST", body: JSON.stringify(payload) }),
  pendingLabels: (token: string) => request<Item[]>("/labels/pending", token),
  labelData: (token: string, id: number) =>
    request<{ kode: string; nama: string; qr_payload: string; label_teks: string }>(`/items/${id}/label`, token),
  verifyLabel: (token: string, id: number) =>
    request<Item>(`/items/${id}/label/verify`, token, { method: "POST", body: "{}" }),
  tempLabel: (token: string, id: number, catatan: string) =>
    request<Item>(`/items/${id}/label/temp`, token, { method: "POST", body: JSON.stringify({ catatan }) }),
  basts: (token: string) => request<Bast[]>("/basts", token),
  bastsHalaman: (token: string, halaman: number, perHalaman = 25) =>
    request<Halaman<Bast>>(`/basts?halaman=${halaman}&per_halaman=${perHalaman}`, token),
  createBast: (token: string, payload: Record<string, unknown>) =>
    request<Bast>("/basts", token, { method: "POST", body: JSON.stringify(payload) }),
  loans: (token: string) => request<Loan[]>("/loans", token),
  loansHalaman: (token: string, halaman: number, perHalaman = 25) =>
    request<Halaman<Loan>>(`/loans?halaman=${halaman}&per_halaman=${perHalaman}`, token),
  loanDetail: (token: string, id: number) =>
    request<{ peminjaman: Loan; foto_keluar?: Evidence; foto_masuk?: Evidence }>(`/loans/${id}`, token),
  createLoan: (token: string, payload: Record<string, unknown>) =>
    request<Loan>("/loans", token, { method: "POST", body: JSON.stringify(payload) }),
  approveLoan: (token: string, id: number, setuju: boolean, catatan = "") =>
    request<Loan>(`/loans/${id}/approve`, token, { method: "POST", body: JSON.stringify({ setuju, catatan }) }),
  checkoutLoan: (token: string, id: number) =>
    request<Loan>(`/loans/${id}/checkout`, token, { method: "POST", body: "{}" }),
  returnLoan: (token: string, id: number) =>
    request<Loan>(`/loans/${id}/return`, token, { method: "POST", body: "{}" }),
};

/** Klien panel Master (SaaS Fase 3) — semua route /master/*
 * dijaga RequireMaster di server; token akun tenant menerima 403. */
export const apiMaster = {
  ringkasan: (token: string) => request<RingkasanMaster>("/master/ringkasan", token),
  pengaturan: (token: string) => request<PengaturanPlatform>("/master/pengaturan", token),
  simpanPengaturan: (token: string, b: PengaturanPlatformInput) =>
    request<PengaturanPlatform>("/master/pengaturan", token, {
      method: "PUT",
      body: JSON.stringify(b),
    }),

  // Ganti sandi Master (PUT /master/sandi). Fetch khusus, BUKAN
  // request(): 401 dari endpoint ini berarti "kata sandi saat ini
  // salah" — sesi pemanggil tetap sah, jadi penangan sesi-berakhir
  // umum TIDAK boleh dipanggil (kalau dipanggil, Master justru
  // terlempar ke /login saat salah mengetik sandi lamanya).
  gantiSandi: async (
    token: string,
    b: { sandi_saat_ini: string; sandi_baru: string }
  ): Promise<{ pesan: string }> => {
    const res = await fetch(`${API_URL}/api/v1/master/sandi`, {
      method: "PUT",
      headers: {
        "Content-Type": "application/json",
        Authorization: `Bearer ${token}`,
      },
      body: JSON.stringify(b),
    });
    const body = await res.json().catch(() => ({}));
    if (!res.ok) {
      throw new Error(body.error || `Gagal mengubah kata sandi (${res.status})`);
    }
    return body.data as { pesan: string };
  },

  // Branding global: unggah/hapus logo & favicon global (teksnya
  // lewat simpanPengaturan dengan field branding_*).
  unggahLogoGlobal: (token: string, file: File) =>
    unggahBerkas<PengaturanPlatform>(token, "/master/pengaturan/branding/logo", file),
  unggahFaviconGlobal: (token: string, file: File) =>
    unggahBerkas<PengaturanPlatform>(token, "/master/pengaturan/branding/favicon", file),
  hapusLogoGlobal: (token: string) =>
    request<PengaturanPlatform>("/master/pengaturan/branding/logo", token, { method: "DELETE" }),
  hapusFaviconGlobal: (token: string) =>
    request<PengaturanPlatform>("/master/pengaturan/branding/favicon", token, { method: "DELETE" }),

  daftarPerusahaan: (token: string, p: { q?: string; status?: string; halaman?: number }) => {
    const u = new URLSearchParams();
    if (p.q) u.set("q", p.q);
    if (p.status) u.set("status", p.status);
    if (p.halaman) u.set("halaman", String(p.halaman));
    return request<Halaman<PerusahaanMaster>>(
      `/master/perusahaan${u.toString() ? `?${u}` : ""}`,
      token
    );
  },
  detailPerusahaan: (token: string, id: number) =>
    request<DetailPerusahaanMaster>(`/master/perusahaan/${id}`, token),
  suspendPerusahaan: (token: string, id: number, alasan: string) =>
    request<{ id: number; nama: string; status: string }>(
      `/master/perusahaan/${id}/suspend`,
      token,
      { method: "POST", body: JSON.stringify({ alasan }) }
    ),
  aktifkanPerusahaan: (token: string, id: number) =>
    request<{ id: number; nama: string; status: string }>(
      `/master/perusahaan/${id}/aktifkan`,
      token,
      { method: "POST", body: "{}" }
    ),
  perpanjangPerusahaan: (
    token: string,
    id: number,
    b: { bulan?: number; tanggal?: string; catatan?: string }
  ) =>
    request<{ berhasil: boolean; langganan: LanggananInfo }>(
      `/master/perusahaan/${id}/perpanjang`,
      token,
      { method: "POST", body: JSON.stringify(b) }
    ),
  aturJangkaWaktuPerusahaan: (
    token: string,
    id: number,
    b: {
      mode: "tambah_hari" | "tambah_bulan" | "kurangi_hari" | "kurangi_bulan" | "tetapkan_tanggal";
      hari?: number;
      bulan?: number;
      tanggal?: string;
      konfirmasi?: boolean;
      catatan?: string;
    }
  ) =>
    request<{
      berhasil: boolean;
      jenis?: string;
      mulai?: string;
      berakhir?: string;
      langganan: LanggananInfo;
    }>(
      `/master/perusahaan/${id}/langganan/atur`,
      token,
      { method: "POST", body: JSON.stringify(b) }
    ),

  daftarAkun: (
    token: string,
    p: { q?: string; perusahaan_id?: number; aktif?: boolean; halaman?: number }
  ) => {
    const u = new URLSearchParams();
    if (p.q) u.set("q", p.q);
    if (p.perusahaan_id) u.set("perusahaan_id", String(p.perusahaan_id));
    if (p.aktif !== undefined) u.set("aktif", String(p.aktif));
    if (p.halaman) u.set("halaman", String(p.halaman));
    return request<Halaman<AkunMaster>>(
      `/master/akun${u.toString() ? `?${u}` : ""}`,
      token
    );
  },
  nonaktifkanAkun: (token: string, id: number) =>
    request<AkunMaster>(`/master/akun/${id}/nonaktifkan`, token, {
      method: "POST",
      body: "{}",
    }),
  aktifkanAkun: (token: string, id: number) =>
    request<AkunMaster>(`/master/akun/${id}/aktifkan`, token, {
      method: "POST",
      body: "{}",
    }),

  daftarPaket: (token: string) => request<PaketLangganan[]>("/master/paket", token),
  buatPaket: (
    token: string,
    b: { nama: string; durasi_bulan: number; harga: number; keterangan?: string; urutan?: number }
  ) =>
    request<PaketLangganan>("/master/paket", token, {
      method: "POST",
      body: JSON.stringify(b),
    }),
  ubahPaket: (
    token: string,
    id: number,
    b: Partial<{
      nama: string;
      durasi_bulan: number;
      harga: number;
      keterangan: string;
      urutan: number;
      aktif: boolean;
    }>
  ) =>
    request<PaketLangganan>(`/master/paket/${id}`, token, {
      method: "PUT",
      body: JSON.stringify(b),
    }),
  hapusPaket: (token: string, id: number) =>
    request<{ status: string }>(`/master/paket/${id}`, token, { method: "DELETE" }),

  daftarPembayaran: (token: string, p: { status?: string; halaman?: number }) => {
    const u = new URLSearchParams();
    if (p.status) u.set("status", p.status);
    if (p.halaman) u.set("halaman", String(p.halaman));
    return request<
      Halaman<PembayaranMaster> & {
        ringkasan: {
          total_lunas: number;
          lunas_bulan_ini: number;
          per_status: Record<string, number>;
        };
      }
    >(`/master/pembayaran${u.toString() ? `?${u}` : ""}`, token);
  },

  // ---- Tiket pengaduan (Fase 4) ----
  daftarTiket: (
    token: string,
    p: { q?: string; status?: string; prioritas?: string; halaman?: number }
  ) => {
    const u = new URLSearchParams();
    if (p.q) u.set("q", p.q);
    if (p.status) u.set("status", p.status);
    if (p.prioritas) u.set("prioritas", p.prioritas);
    if (p.halaman) u.set("halaman", String(p.halaman));
    return request<DaftarTiket>(`/master/tiket${u.toString() ? `?${u}` : ""}`, token);
  },
  detailTiket: (token: string, id: number) =>
    request<DetailTiket>(`/master/tiket/${id}`, token),
  balasTiket: (token: string, id: number, isi: string) =>
    request<TiketPesan>(`/master/tiket/${id}/pesan`, token, {
      method: "POST",
      body: JSON.stringify({ isi }),
    }),
  kemajuanTiket: (
    token: string,
    id: number,
    b: { status?: string; progres?: number }
  ) =>
    request<Tiket>(`/master/tiket/${id}/kemajuan`, token, {
      method: "PUT",
      body: JSON.stringify(b),
    }),
};

/** Klien tiket pengaduan sisi TENANT (SaaS Fase 4) — route /tiket
 * dijaga izin menu.tiket / tiket.buat / tiket.balas di server dan
 * selalu tersaring perusahaan pemanggil. */
export const apiTiket = {
  daftar: (token: string, p: { status?: string; halaman?: number }) => {
    const u = new URLSearchParams();
    if (p.status) u.set("status", p.status);
    if (p.halaman) u.set("halaman", String(p.halaman));
    return request<DaftarTiket>(`/tiket${u.toString() ? `?${u}` : ""}`, token);
  },
  buat: (
    token: string,
    b: { kategori: string; prioritas: string; judul: string; isi: string }
  ) =>
    request<Tiket>("/tiket", token, {
      method: "POST",
      body: JSON.stringify(b),
    }),
  detail: (token: string, id: number) => request<DetailTiket>(`/tiket/${id}`, token),
  balas: (token: string, id: number, isi: string) =>
    request<TiketPesan>(`/tiket/${id}/pesan`, token, {
      method: "POST",
      body: JSON.stringify({ isi }),
    }),
  tutup: (token: string, id: number) =>
    request<Tiket>(`/tiket/${id}/tutup`, token, { method: "POST", body: "{}" }),
};

// ---- M3: Persetujuan, Mutasi, Penghapusan, Perawatan ----

export interface ApprovalAction {
  id: number;
  jenjang: number;
  oleh: string;
  peran: string;
  keputusan: string;
  catatan?: string;
  dibuat_pada: string;
}

export interface Approval {
  id: number;
  no_pengajuan: string;
  jenis: string;
  ref_tipe: string;
  ref_id: number;
  judul: string;
  pemohon: string;
  nilai_total: number;
  jenjang: number;
  jenjang_total: number;
  jenjang_peran: string;
  status: string;
  alasan_penolakan?: string;
  keputusan_terakhir_oleh?: string;
  dibuat_pada: string;
  riwayat_keputusan?: ApprovalAction[];
}

export interface MutationItem {
  id: number;
  item_id: number;
  kode_barang: string;
  nama_barang: string;
  lokasi_asal_kode: string;
  lokasi_tujuan_kode: string;
  bukti_verifikasi_id?: number;
}

export interface Mutation {
  id: number;
  no_mutasi: string;
  judul: string;
  lokasi_tujuan_kode: string;
  lokasi_tujuan: string;
  jadwal: string;
  catatan?: string;
  status: string;
  pengajuan_id?: number;
  no_ba_mutasi?: string;
  dieksekusi_pada?: string;
  nilai_total: number;
  petugas: string;
  barang?: MutationItem[];
}

export interface Disposal {
  id: number;
  no_usulan: string;
  item_id: number;
  kode_barang: string;
  nama_barang?: string;
  alasan: string;
  keterangan?: string;
  nilai_buku: number;
  status: string;
  pengajuan_id?: number;
  no_ba_penghapusan?: string;
  petugas: string;
}

export interface Vendor {
  id: number;
  nama: string;
  layanan: string;
  kontak: string;
}

export interface MaintenanceTicket {
  id: number;
  no_tiket: string;
  item_id: number;
  kode_barang: string;
  nama_barang?: string;
  jenis: string;
  vendor: string;
  deskripsi?: string;
  jadwal: string;
  status: string;
  biaya: number;
  dimulai_pada?: string;
  ditutup_pada?: string;
  petugas: string;
}

export interface WarrantyAlert {
  item_id: number;
  kode_barang: string;
  nama_barang: string;
  garansi_sampai: string;
  sisa_hari: number;
  kelompok: string; // Habis | 7 hari | 30 hari | 90 hari
}

export interface MaintenanceCost {
  item_id: number;
  kode_barang: string;
  nama_barang: string;
  jumlah_tiket: number;
  total_biaya: number;
}

export const apiM3 = {
  approvals: (token: string, params: Record<string, string> = {}) => {
    const qs = new URLSearchParams(
      Object.entries(params).filter(([, v]) => v !== "")
    ).toString();
    return request<Approval[]>(`/approvals${qs ? `?${qs}` : ""}`, token);
  },
  approvalsHalaman: (token: string, params: Record<string, string>, halaman: number, perHalaman = 25) => {
    const qs = new URLSearchParams(
      Object.entries(params).filter(([, v]) => v !== "")
    );
    qs.set("halaman", String(halaman));
    qs.set("per_halaman", String(perHalaman));
    return request<Halaman<Approval>>(`/approvals?${qs.toString()}`, token);
  },
  approval: (token: string, id: number) => request<Approval>(`/approvals/${id}`, token),
  decideApproval: (token: string, id: number, setuju: boolean, catatan: string) =>
    request<Approval>(`/approvals/${id}/decide`, token, {
      method: "POST",
      body: JSON.stringify({ setuju, catatan }),
    }),
  mutations: (token: string) => request<Mutation[]>("/mutations", token),
  mutationsHalaman: (token: string, halaman: number, perHalaman = 25) =>
    request<Halaman<Mutation>>(`/mutations?halaman=${halaman}&per_halaman=${perHalaman}`, token),
  mutation: (token: string, id: number) => request<Mutation>(`/mutations/${id}`, token),
  createMutation: (token: string, payload: Record<string, unknown>) =>
    request<Mutation>("/mutations", token, { method: "POST", body: JSON.stringify(payload) }),
  executeMutation: (token: string, id: number) =>
    request<Mutation>(`/mutations/${id}/execute`, token, { method: "POST", body: "{}" }),
  disposals: (token: string) => request<Disposal[]>("/disposals", token),
  disposalsHalaman: (token: string, halaman: number, perHalaman = 25) =>
    request<Halaman<Disposal>>(`/disposals?halaman=${halaman}&per_halaman=${perHalaman}`, token),
  createDisposal: (token: string, payload: Record<string, unknown>) =>
    request<Disposal>("/disposals", token, { method: "POST", body: JSON.stringify(payload) }),
  vendors: (token: string) => request<Vendor[]>("/vendors", token),
  tickets: (token: string) => request<MaintenanceTicket[]>("/maintenance", token),
  ticketsHalaman: (token: string, halaman: number, perHalaman = 25) =>
    request<Halaman<MaintenanceTicket>>(`/maintenance?halaman=${halaman}&per_halaman=${perHalaman}`, token),
  createTicket: (token: string, payload: Record<string, unknown>) =>
    request<MaintenanceTicket>("/maintenance", token, { method: "POST", body: JSON.stringify(payload) }),
  closeTicket: (token: string, id: number, biaya: number) =>
    request<MaintenanceTicket>(`/maintenance/${id}/close`, token, {
      method: "POST",
      body: JSON.stringify({ biaya }),
    }),
  warranty: (token: string) => request<WarrantyAlert[]>("/maintenance/warranty", token),
  maintenanceCosts: (token: string) => request<MaintenanceCost[]>("/maintenance/costs", token),
};

// ---- M4: Opname, Laporan, Notifikasi, Scan QR, Denah, Dokumen, Data Master, Pengguna ----

export interface OpnameItem {
  id: number;
  item_id: number;
  kode_barang: string;
  nama_barang: string;
  lokasi_kode: string;
  hasil: string;
  kondisi_ditemukan?: string;
  catatan?: string;
  bukti_id?: number;
  diperiksa_oleh?: string;
  diperiksa_pada?: string;
}

export interface OpnameStats {
  total: number;
  sudah_dicek: number;
  ditemukan: number;
  tidak_ditemukan: number;
  selisih_kondisi: number;
  total_selisih: number;
}

export interface OpnameSession {
  id: number;
  no_opname: string;
  judul: string;
  cakupan_tipe: string;
  cakupan_lokasi_kode?: string;
  cakupan_lokasi?: string;
  cakupan_unit_id?: number;
  tanggal: string;
  pemimpin: string;
  status: string;
  no_ba_opname?: string;
  difinalisasi_oleh?: string;
  dibuat_oleh: string;
  daftar_periksa?: OpnameItem[];
  ringkasan?: OpnameStats;
  tindak_lanjut?: string[];
}

export interface KIBReport {
  baris: Item[];
  jumlah_barang: number;
  total_nilai_perolehan: number;
  total_nilai_buku: number;
  kategori?: string;
}

export interface DBRRoom {
  lokasi: LocationOption & { penanggung_jawab?: string };
  penanggung_jawab: string;
  jumlah_barang: number;
  barang: Item[];
}

export interface SemesterReport {
  tahun: number;
  semester: number;
  periode: string;
  per_kategori: { kategori: string; jumlah: number; nilai_perolehan: number; nilai_buku: number }[];
  per_kondisi: Record<string, number>;
  total_aset_aktif: number;
  total_nilai_buku: number;
  penerimaan_jumlah: number;
  penerimaan_total_unit: number;
  mutasi_batch_jumlah: number;
  mutasi_barang_jumlah: number;
  penghapusan_jumlah: number;
  penghapusan_nilai_buku: number;
  peminjaman_jumlah: number;
}

export interface DepreciationRow {
  item_id: number;
  kode_barang: string;
  nama_barang: string;
  kategori: string;
  tahun_perolehan: number;
  nilai_perolehan: number;
  umur_ekonomis_tahun: number;
  penyusutan_per_tahun: number;
  tahun_pakai: number;
  akumulasi_penyusutan: number;
  nilai_buku: number;
  sisa_umur_tahun: number;
}

export interface Notif {
  id: number;
  jenis_peristiwa: string;
  judul: string;
  isi?: string;
  penerima_peran?: string;
  kanal: string;
  status: string;
  ref_tipe?: string;
  ref_id?: string;
  dibuat_pada: string;
}

export interface NotifSetting {
  id: number;
  jenis_peristiwa: string;
  label: string;
  kanal: string;
  aktif: boolean;
}

export interface DocEntry {
  jenis: string;
  nomor: string;
  judul: string;
  tanggal: string;
  tautan_cetak: string;
}

export interface ScanResult {
  barang: Item;
  aksi: string[];
  sesi_opname_aktif_id?: number;
  sesi_opname_aktif_no?: string;
}

export interface MasterData {
  kategori: { id: number; nama: string; prefiks_kode: string; umur_ekonomis_tahun: number }[];
  unit_kerja: { id: number; nama: string; parent_id?: number }[];
  vendor: Vendor[];
  jenis_stok: (Stock & { gudang_kode?: string })[];
  gedung: { id: number; nama: string; alamat: string }[];
  lantai: { id: number; gedung_id: number; nama: string }[];
  ruangan: { id: number; lantai_id: number; kode: string; nama: string; unit_id: number; penanggung_jawab?: string }[];
  gudang: {
    id: number; kode: string; nama: string; alamat: string; unit_id: number;
    penanggung_jawab?: string; jumlah_barang?: number;
    zona?: { id: number; gudang_id: number; nama: string; kapasitas: number }[];
  }[];
}

export interface Floorplan {
  lantai: {
    gedung_id: number; gedung: string; lantai_id: number; lantai: string;
    ruangan: { id: number; kode: string; nama: string; unit_id: number; penanggung_jawab?: string; jumlah_barang?: number }[];
  }[];
  gudang: MasterData["gudang"];
}

export interface UserAdmin extends User {
  peran_tambahan?: string;
}

export const apiM4 = {
  // Opname
  opnameSessions: (token: string, status = "") =>
    request<OpnameSession[]>(`/opname${status ? `?status=${status}` : ""}`, token),
  opnameSessionsHalaman: (token: string, status: string, halaman: number, perHalaman = 25) => {
    const qs = new URLSearchParams();
    if (status) qs.set("status", status);
    qs.set("halaman", String(halaman));
    qs.set("per_halaman", String(perHalaman));
    return request<Halaman<OpnameSession>>(`/opname?${qs.toString()}`, token);
  },
  opname: (token: string, id: number) => request<OpnameSession>(`/opname/${id}`, token),
  createOpname: (token: string, payload: Record<string, unknown>) =>
    request<OpnameSession>("/opname", token, { method: "POST", body: JSON.stringify(payload) }),
  markOpname: (token: string, id: number, payload: Record<string, unknown>) =>
    request<OpnameSession>(`/opname/${id}/mark`, token, { method: "POST", body: JSON.stringify(payload) }),
  finalizeOpname: (token: string, id: number) =>
    request<OpnameSession>(`/opname/${id}/finalize`, token, { method: "POST", body: "{}" }),

  // Laporan
  kib: (token: string, kategori = "") =>
    request<KIBReport>(`/reports/kib${kategori ? `?kategori=${encodeURIComponent(kategori)}` : ""}`, token),
  dbr: (token: string) => request<DBRRoom[]>("/reports/dbr", token),
  semester: (token: string, tahun = 0, semester = 0) => {
    const qs = new URLSearchParams();
    if (tahun) qs.set("tahun", String(tahun));
    if (semester) qs.set("semester", String(semester));
    const s = qs.toString();
    return request<SemesterReport>(`/reports/semester${s ? `?${s}` : ""}`, token);
  },
  penyusutan: (token: string) => request<DepreciationRow[]>("/reports/penyusutan", token),

  // Notifikasi
  notifications: (token: string) => request<Notif[]>("/notifications", token),
  readNotification: (token: string, id: number) =>
    request<{ status: string }>(`/notifications/${id}/read`, token, { method: "POST", body: "{}" }),
  checkNotifications: (token: string) =>
    request<{ status: string }>("/notifications/check", token, { method: "POST", body: "{}" }),
  notifSettings: (token: string) => request<NotifSetting[]>("/notifications/settings", token),
  updateNotifSetting: (token: string, payload: { jenis_peristiwa: string; kanal: string; aktif: boolean }) =>
    request<NotifSetting>("/notifications/settings", token, { method: "PUT", body: JSON.stringify(payload) }),

  // Scan, denah, dokumen
  scan: (token: string, kode: string) =>
    request<ScanResult>(`/scan?kode=${encodeURIComponent(kode)}`, token),
  laporRusak: (token: string, kode: string, catatan: string) =>
    request<Item>("/scan/lapor-rusak", token, { method: "POST", body: JSON.stringify({ kode, catatan }) }),
  floorplan: (token: string) => request<Floorplan>("/floorplan", token),
  documents: (token: string) => request<DocEntry[]>("/documents", token),

  // Data master & pengguna
  master: (token: string) => request<MasterData>("/master", token),
  saveMaster: (token: string, entitas: string, payload: Record<string, unknown>, id?: number) =>
    request<Record<string, unknown>>(`/master/${entitas}${id ? `/${id}` : ""}`, token, {
      method: id ? "PUT" : "POST",
      body: JSON.stringify(payload),
    }),
  deleteMaster: (token: string, entitas: string, id: number) =>
    request<{ status: string }>(`/master/${entitas}/${id}`, token, { method: "DELETE" }),
  users: (token: string) => request<UserAdmin[]>("/users", token),
  usersHalaman: (token: string, halaman: number, perHalaman = 25) =>
    request<Halaman<UserAdmin>>(`/users?halaman=${halaman}&per_halaman=${perHalaman}`, token),
  createUser: (token: string, payload: Record<string, unknown>) =>
    request<UserAdmin>("/users", token, { method: "POST", body: JSON.stringify(payload) }),
  updateUser: (token: string, id: number, payload: Record<string, unknown>) =>
    request<UserAdmin>(`/users/${id}`, token, { method: "PUT", body: JSON.stringify(payload) }),
};

// ---- Paket Dinamis: pengaturan yang dapat diubah Owner ----

export interface SettingItem {
  kunci: string;
  nilai: string;
  nilai_bawaan: string;
  tipe: string; // angka | jenjang | teks | email | daftar_hari | template
  kelompok: string; // Persetujuan | Organisasi | Notifikasi | Garansi
  keterangan: string;
  placeholder?: string[];
  diubah_oleh?: string;
  diubah_pada?: string;
}

export interface UpdateSettingsResult {
  pengaturan: SettingItem[];
  berubah: string[];
}

export const apiSettings = {
  list: (token: string) => request<SettingItem[]>("/settings", token),
  update: (token: string, payload: Record<string, string>) =>
    request<UpdateSettingsResult>("/settings", token, { method: "PUT", body: JSON.stringify(payload) }),
};

/** Unggah satu berkas multipart (field "berkas") ke endpoint API. */
async function unggahBerkas<T>(token: string, path: string, file: File): Promise<T> {
  const fd = new FormData();
  fd.append("berkas", file);
  const res = await fetch(`${API_URL}/api/v1${path}`, {
    method: "POST",
    headers: { Authorization: `Bearer ${token}` },
    body: fd,
  });
  const body = await res.json().catch(() => ({}));
  if (!res.ok) {
    if (res.status === 401) sesiBerakhir(token);
    throw new Error(body.error || `Unggahan gagal (${res.status})`);
  }
  return body.data as T;
}

/** Ambil berkas (logo/favicon branding) sebagai object URL blob —
 *  endpoint tenant ber-token sehingga <img src> polos tidak bisa. */
export async function ambilBlobURL(token: string | null, path: string): Promise<string | null> {
  try {
    const url = path.startsWith("/api/v1") ? `${API_URL}${path}` : `${API_URL}/api/v1${path}`;
    const res = await fetch(url, {
      headers: token ? { Authorization: `Bearer ${token}` } : {},
    });
    if (!res.ok) return null;
    return URL.createObjectURL(await res.blob());
  } catch {
    return null;
  }
}

/** Branding perusahaan (Pengaturan → Branding). */
export const apiBranding = {
  lihat: (token: string) => request<BrandingView>("/pengaturan/branding", token),
  simpan: (
    token: string,
    b: { judul?: string; warna_primer?: string; warna_sekunder?: string }
  ) =>
    request<BrandingView>("/pengaturan/branding", token, {
      method: "PUT",
      body: JSON.stringify(b),
    }),
  unggahLogo: (token: string, file: File) =>
    unggahBerkas<BrandingView>(token, "/pengaturan/branding/logo", file),
  unggahFavicon: (token: string, file: File) =>
    unggahBerkas<BrandingView>(token, "/pengaturan/branding/favicon", file),
  hapusLogo: (token: string) =>
    request<BrandingView>("/pengaturan/branding/logo", token, { method: "DELETE" }),
  hapusFavicon: (token: string) =>
    request<BrandingView>("/pengaturan/branding/favicon", token, { method: "DELETE" }),
};

// Format Rupiah untuk tampilan: "Rp 18.500.000" (dengan spasi).
// Gaya ini adalah konvensi bersama — backend memakainya juga lewat
// formatRp untuk semua dokumen cetak, jadi angka tampil identik di
// layar dan di cetakan.
export const rp = (n: number) => "Rp " + n.toLocaleString("id-ID");
