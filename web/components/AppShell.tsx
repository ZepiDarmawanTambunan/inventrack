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
];

const FLASH_KEY = "inventrack-flash";

export default function AppShell({ children }: { children: ReactNode }) {
  const pathname = usePathname();
  const router = useRouter();
  const { user, token, logout, refreshMe, sesiSiap } = useAuthStore();
  const [flash, setFlash] = useState<string | null>(null);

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
  // pembagian izin dari Super Admin berlaku tanpa login ulang.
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
          <span className="brand-badge">IT</span>
          <div>
            <b>InvenTrack</b>
            <small>PT Nusantara Karya</small>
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
        {flash && (
          <div className="card" style={{ borderColor: "#d97706", background: "#fffbeb", marginBottom: 12 }}>
            <p style={{ margin: 0 }}>🔒 {flash}</p>
            <button className="btn ghost small" onClick={() => setFlash(null)}>Tutup</button>
          </div>
        )}
        {children}
      </main>
    </div>
  );
}
