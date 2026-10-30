// Shell panel Master (SaaS Fase 3) — kerangka terpisah dari
// AppShell tenant: sidebar khusus platform (Dashboard, Perusahaan,
// Akun, Paket Langganan, Pembayaran, Pengaturan Platform), nama
// Master, dan tombol Keluar. Penjagaan berlapis: tanpa sesi →
// /login; akun tenant yang membuka /platform diarahkan pulang ke
// /dashboard (penegakan sesungguhnya tetap di server — RequireMaster
// menjawab 403 untuk semua /master/*).
"use client";

import Link from "next/link";
import { usePathname, useRouter } from "next/navigation";
import { useEffect, type ReactNode } from "react";
import { useAuthStore } from "@/store/auth";

const MENU = [
  { href: "/platform", label: "Dashboard" },
  { href: "/platform/perusahaan", label: "Perusahaan" },
  { href: "/platform/akun", label: "Akun" },
  { href: "/platform/paket", label: "Paket Langganan" },
  { href: "/platform/pembayaran", label: "Pembayaran" },
  { href: "/platform/pengaturan", label: "Pengaturan Platform" },
];

export default function MasterShell({ children }: { children: ReactNode }) {
  const pathname = usePathname();
  const router = useRouter();
  const { user, token, logout, refreshMe, sesiSiap } = useAuthStore();

  // Sama seperti AppShell: WAJIB menunggu sesiSiap sebelum
  // memutuskan pengalihan (rehidrasi persist asinkron — memutuskan
  // terlalu dini membuang sesi sah ke /login).
  useEffect(() => {
    if (sesiSiap && !token) router.replace("/login");
  }, [sesiSiap, token, router]);

  useEffect(() => {
    if (token) void refreshMe();
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [token]);

  // Akun tenant tidak punya urusan di panel Master.
  useEffect(() => {
    if (user && user.jenis_akun !== "master") router.replace("/dashboard");
  }, [user, router]);

  if (!sesiSiap) {
    return (
      <div className="login-wrap">
        <p className="hint" style={{ fontSize: 14 }}>Memulihkan sesi…</p>
      </div>
    );
  }
  if (!token || (user && user.jenis_akun !== "master")) return null;

  const aktif = (href: string) =>
    href === "/platform"
      ? pathname === "/platform"
      : pathname === href || (pathname?.startsWith(href + "/") ?? false);

  return (
    <div className="shell">
      <aside className="sidebar">
        <div className="brand">
          <span className="brand-badge">IT</span>
          <div>
            <b>InvenTrack</b>
            <small>Panel Master Platform</small>
          </div>
        </div>
        <nav>
          {MENU.map((m) => (
            <Link
              key={m.href}
              href={m.href}
              className={aktif(m.href) ? "nav-item active" : "nav-item"}
            >
              {m.label}
            </Link>
          ))}
        </nav>
        <div className="side-user">
          <b>{user?.nama ?? "Master"}</b>
          <small>{user?.email}</small>
          <span
            style={{
              justifySelf: "start",
              fontSize: 11.5,
              fontWeight: 600,
              padding: "2px 8px",
              borderRadius: 999,
              color: "#3730a3",
              background: "#e0e7ff",
            }}
          >
            Akun Master
          </span>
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
