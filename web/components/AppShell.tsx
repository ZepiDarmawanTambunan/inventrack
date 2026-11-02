// Shell aplikasi: sidebar sesuai prototipe InvenTrack + area konten.
//
// Sejak RBAC dinamis, sidebar DISARING hak_akses efektif dari server
// (user.hak_akses.menu): menu yang tidak termasuk pembagian izin peran
// pengguna tidak ditampilkan. Penjaga rute sisi tampilan: membuka URL
// menu di luar hak → diarahkan ke /dashboard dengan pemberitahuan
// anggun. Ini murni cermin tampilan — penegakan sesungguhnya tetap
// di server (403 per endpoint).
"use client";

import Link from "next/link";
import { usePathname, useRouter } from "next/navigation";
import { useEffect, useState, type ReactNode } from "react";
import { useAuthStore } from "@/store/auth";
import { inisialMerek, useBrandingEfek } from "@/lib/branding";

// `kunci` harus sama persis dengan kunci menu katalog izin server
// (rbac.MenuKeys di backend) dan segmen pertama path halamannya.
const MENU = [
  { kunci: "dashboard", href: "/dashboard", label: "Dashboard" },
  { kunci: "inventaris", href: "/inventaris", label: "Data Inventaris" },
  { kunci: "denah", href: "/denah", label: "Denah & Ruangan" },
  { kunci: "gudang", href: "/gudang", label: "Gudang" },
  { kunci: "label", href: "/label", label: "Label & Cetak" },
  { kunci: "scan", href: "/scan", label: "Scan QR" },
  { kunci: "bast", href: "/bast", label: "Serah Terima / BAST" },
  { kunci: "peminjaman", href: "/peminjaman", label: "Peminjaman" },
  { kunci: "persetujuan", href: "/persetujuan", label: "Persetujuan" },
  { kunci: "migrasi", href: "/migrasi", label: "Migrasi / Mutasi" },
  { kunci: "penghapusan", href: "/penghapusan", label: "Penghapusan" },
  { kunci: "perawatan", href: "/perawatan", label: "Perawatan & Servis" },
  { kunci: "opname", href: "/opname", label: "Audit / Stock Opname" },
  { kunci: "laporan", href: "/laporan", label: "Laporan" },
  { kunci: "dokumen", href: "/dokumen", label: "Dokumen" },
  { kunci: "notifikasi", href: "/notifikasi", label: "Notifikasi" },
  { kunci: "master", href: "/master", label: "Data Master" },
  { kunci: "organisasi", href: "/organisasi", label: "Organisasi & Unit" },
  { kunci: "pengaturan", href: "/pengaturan", label: "Pengaturan" },
  // SaaS Fase 1: halaman langganan (status + paket).
  { kunci: "langganan", href: "/langganan", label: "Langganan" },
  // SaaS Fase 4: tiket pengaduan ke Master platform — kunci
  // izinnya (menu.tiket) sudah ada di katalog sejak Fase 1;
  // halamannya baru lahir di fase ini.
  { kunci: "tiket", href: "/tiket", label: "Tiket Pengaduan" },
];

// Lencana langganan di kartu pengguna sidebar: teks + warna menurut
// status efektif dari server (/auth/me → user.langganan).
function lencanaLangganan(l?: {
  status_efektif: string;
  berakhir?: string;
  sisa_hari: number;
}): { teks: string; warna: string; latar: string } | null {
  if (!l) return null;
  const tgl = l.berakhir ? l.berakhir.slice(0, 10) : "";
  switch (l.status_efektif) {
    case "trial":
      return { teks: `Trial • sisa ${l.sisa_hari} hari`, warna: "#92400e", latar: "#fef3c7" };
    case "aktif":
      return { teks: `Aktif s.d. ${tgl}`, warna: "#065f46", latar: "#d1fae5" };
    case "suspend":
      return { teks: "Ditangguhkan", warna: "#7f1d1d", latar: "#fee2e2" };
    default:
      return { teks: "Langganan berakhir", warna: "#7f1d1d", latar: "#fee2e2" };
  }
}

const FLASH_KEY = "inventrack-flash";

export default function AppShell({ children }: { children: ReactNode }) {
  const pathname = usePathname();
  const router = useRouter();
  const { user, token, logout, refreshMe, sesiSiap } = useAuthStore();
  const [flash, setFlash] = useState<string | null>(null);
  // Branding perusahaan dari /auth/me — diterapkan ke seluruh
  // aplikasi (warna CSS, judul tab, favicon) dan logo sidebar.
  // Berlaku untuk SEMUA akun perusahaan, bukan hanya Owner.
  const branding = user?.branding;
  const logoURL = useBrandingEfek(branding, token);

  const menuHak = user?.hak_akses?.menu;
  // Fallback aman: hak belum dimuat → hanya Dashboard yang ditampilkan
  // (jangan pernah menampilkan semua menu lalu mencabutnya).
  const menuTampil = MENU.filter((m) =>
    menuHak ? menuHak.includes(m.kunci) : m.kunci === "dashboard"
  );

  // Penjaga sisi klien: belum login → kembali ke halaman login.
  // WAJIB menunggu sesiSiap: rehidrasi persist berjalan asinkron, jadi
  // pada commit pertama setelah muat ulang penuh token masih null
  // walau sesi tersimpan sah — memutuskan di titik itu membuang
  // pengguna yang valid ke /login (bug balapan temuan uji browser).
  useEffect(() => {
    if (sesiSiap && !token) router.replace("/login");
  }, [sesiSiap, token, router]);

  // Segarkan profil & hak akses saat sesi dimuat: perubahan peran /
  // pembagian izin dari Owner berlaku tanpa login ulang.
  useEffect(() => {
    if (token) void refreshMe();
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [token]);

  // Penjaga rute tampilan: URL di luar hak akses → /dashboard + pesan.
  useEffect(() => {
    if (!token || !menuHak || !pathname) return;
    if (pathname === "/dashboard") return;
    const segmen = pathname.split("/")[1];
    const entri = MENU.find((m) => m.href === `/${segmen}`);
    if (entri && !menuHak.includes(entri.kunci)) {
      try {
        sessionStorage.setItem(
          FLASH_KEY,
          `Menu "${entri.label}" tidak termasuk hak akses peran Anda.`
        );
      } catch { /* abaikan */ }
      router.replace("/dashboard");
    }
  }, [token, menuHak, pathname, router]);

  // Tampilkan pemberitahuan sekali setelah pengalihan.
  useEffect(() => {
    try {
      const f = sessionStorage.getItem(FLASH_KEY);
      if (f) {
        setFlash(f);
        sessionStorage.removeItem(FLASH_KEY);
      }
    } catch { /* abaikan */ }
  }, [pathname]);

  // SaaS Fase 1 — layar kunci langganan: perusahaan kedaluwarsa /
  // disuspend TIDAK melihat aplikasi seperti biasa (API-nya sendiri
  // menjawab 402), melainkan penjelasan sopan + jalan keluar.
  // Pengecualiannya BERBEDA per status, selaras allowlist
  // SubscriptionGuard di backend (Fase 3): KEDALUWARSA boleh membuka
  // /langganan (pembayaran terjadi di sana) dan /tiket; SUSPEND
  // hanya boleh /tiket — billing-nya tertutup di server, jadi
  // /langganan tidak dikecualikan agar layar kunci tetap tampil.
  const bolehSaatTerkunci =
    (pathname?.startsWith("/tiket") ?? false) ||
    // Profil & keamanan = layanan mandiri akun (sejajar /auth/me di
    // server): tetap terbuka saat terkunci agar pengguna dapat
    // memulihkan akunnya (ganti sandi/nama) tanpa menunggu langganan.
    pathname === "/profil" ||
    (user?.langganan?.status_efektif === "kedaluwarsa" &&
      pathname === "/langganan");
  const terkunci =
    !!user &&
    user.jenis_akun !== "master" &&
    !!user.langganan &&
    (user.langganan.status_efektif === "kedaluwarsa" ||
      user.langganan.status_efektif === "suspend") &&
    !bolehSaatTerkunci;
  const lencana = lencanaLangganan(user?.langganan);

  // Selama pemulihan sesi belum dinilai, tampilkan status memulihkan —
  // bukan halaman kosong, dan BUKAN pengalihan ke /login.
  if (!sesiSiap) {
    return (
      <div className="login-wrap">
        <p className="hint" style={{ fontSize: 14 }}>Memulihkan sesi…</p>
      </div>
    );
  }
  if (!token) return null;

  return (
    <div className="shell">
      <aside className="sidebar">
        <div className="brand">
          {logoURL ? (
            // eslint-disable-next-line @next/next/no-img-element
            <img src={logoURL} alt="" className="brand-logo" />
          ) : (
            <span className="brand-badge">{inisialMerek(branding?.judul)}</span>
          )}
          <div>
            {/* Judul aplikasi dari branding efektif perusahaan;
                nama perusahaan tetap tampil sebagai konteks. */}
            <b>{branding?.judul ?? "InvenTrack"}</b>
            <small>{user?.perusahaan?.nama ?? "Perusahaan Anda"}</small>
          </div>
        </div>
        <nav>
          {menuTampil.map((m) => (
            <Link
              key={m.href}
              href={m.href}
              className={pathname === m.href ? "nav-item active" : "nav-item"}
            >
              {m.label}
            </Link>
          ))}
        </nav>
        <div className="side-user">
          <b>{user?.nama}</b>
          <small>
            {user?.peran}
            {user?.peran_tambahan ? ` + ${user.peran_tambahan}` : ""}
          </small>
          {lencana && (
            <span
              style={{
                justifySelf: "start",
                fontSize: 11.5,
                fontWeight: 600,
                padding: "2px 8px",
                borderRadius: 999,
                color: lencana.warna,
                background: lencana.latar,
              }}
            >
              {lencana.teks}
            </span>
          )}
          <Link href="/profil" className="btn ghost small" style={{ textAlign: "center" }}>
            Profil & Keamanan
          </Link>
          <button
            className="btn ghost small"
            onClick={() => {
              logout();
              router.replace("/login");
            }}
          >
            Keluar
          </button>
        </div>
      </aside>
      <main className="content">
        {terkunci ? (
          <div className="card" style={{ maxWidth: 560, margin: "48px auto", textAlign: "center" }}>
            <div style={{ fontSize: 40, marginBottom: 8 }}>🔒</div>
            <h1 style={{ fontSize: 20, margin: "0 0 8px" }}>
              {user?.langganan?.status_efektif === "suspend"
                ? "Perusahaan Ditangguhkan"
                : "Langganan Telah Berakhir"}
            </h1>
            <p className="hint" style={{ fontSize: 14 }}>
              {user?.langganan?.status_efektif === "suspend"
                ? "Akses InvenTrack perusahaan Anda sedang ditangguhkan oleh pengelola platform. Selama penangguhan, halaman langganan & pembayaran ikut tertutup — jalan keluarnya adalah menghubungi pengelola lewat Tiket Pengaduan untuk meminta penjelasan dan pengaktifan kembali. Data Anda tetap aman tersimpan."
                : "Masa langganan InvenTrack perusahaan Anda telah berakhir, sehingga data inventaris tidak dapat diakses untuk sementara. Data Anda tetap aman tersimpan — perpanjang langganan untuk melanjutkan."}
            </p>
            <div style={{ display: "flex", gap: 8, justifyContent: "center", marginTop: 16 }}>
              {user?.langganan?.status_efektif === "suspend" ? (
                <button className="btn" onClick={() => router.push("/tiket")}>
                  Buka Tiket Pengaduan
                </button>
              ) : (
                <button className="btn" onClick={() => router.push("/langganan")}>
                  Lihat Paket Langganan
                </button>
              )}
              <button
                className="btn ghost"
                onClick={() => {
                  logout();
                  router.replace("/login");
                }}
              >
                Keluar
              </button>
            </div>
          </div>
        ) : (
          <>
        {flash && (
          <div className="card" style={{ borderColor: "#d97706", background: "#fffbeb", marginBottom: 12 }}>
            <p style={{ margin: 0 }}>🔒 {flash}</p>
            <button className="btn ghost small" onClick={() => setFlash(null)}>Tutup</button>
          </div>
        )}
        {children}
          </>
        )}
      </main>
    </div>
  );
}
