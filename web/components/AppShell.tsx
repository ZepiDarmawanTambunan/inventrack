// Shell aplikasi: sidebar sesuai prototipe InvenTrack + area konten.
// Sejak M4 seluruh menu prototipe AKTIF — tidak ada lagi placeholder:
// setiap entri sidebar adalah halaman modul yang nyata.
"use client";

import Link from "next/link";
import { usePathname, useRouter } from "next/navigation";
import { useEffect, type ReactNode } from "react";
import { useAuthStore } from "@/store/auth";

const MENU = [
  { href: "/dashboard", label: "Dashboard" },
  { href: "/inventaris", label: "Data Inventaris" },
  { href: "/denah", label: "Denah & Ruangan" },
  { href: "/gudang", label: "Gudang" },
  { href: "/label", label: "Label & Cetak" },
  { href: "/scan", label: "Scan QR" },
  { href: "/bast", label: "Serah Terima / BAST" },
  { href: "/peminjaman", label: "Peminjaman" },
  { href: "/persetujuan", label: "Persetujuan" },
  { href: "/migrasi", label: "Migrasi / Mutasi" },
  { href: "/penghapusan", label: "Penghapusan" },
  { href: "/perawatan", label: "Perawatan & Servis" },
  { href: "/opname", label: "Audit / Stock Opname" },
  { href: "/laporan", label: "Laporan" },
  { href: "/dokumen", label: "Dokumen" },
  { href: "/notifikasi", label: "Notifikasi" },
  { href: "/master", label: "Data Master" },
  { href: "/organisasi", label: "Organisasi & Unit" },
  { href: "/pengaturan", label: "Pengaturan" },
];

export default function AppShell({ children }: { children: ReactNode }) {
  const pathname = usePathname();
  const router = useRouter();
  const { user, token, logout } = useAuthStore();

  // Penjaga sisi klien: belum login → kembali ke halaman login.
  useEffect(() => {
    if (!token) router.replace("/login");
  }, [token, router]);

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
          {MENU.map((m) => (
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
      <main className="content">{children}</main>
    </div>
  );
}
