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
import { useEffect, useState, type ReactNode } from "react";
import { apiMaster } from "@/lib/api";
import { inisialMerek, useBrandingEfek } from "@/lib/branding";
import { useAuthStore } from "@/store/auth";

const MENU = [
  { href: "/platform", label: "Dashboard" },
  { href: "/platform/perusahaan", label: "Perusahaan" },
  { href: "/platform/akun", label: "Akun" },
  { href: "/platform/paket", label: "Paket Langganan" },
  { href: "/platform/pembayaran", label: "Pembayaran" },
  // SaaS Fase 4: antrean tiket pengaduan perusahaan — dengan
  // lencana jumlah yang masih terbuka (dari ringkasan Master).
  { href: "/platform/tiket", label: "Tiket Pengaduan", lencana: "tiket" as const },
  { href: "/platform/pengaturan", label: "Pengaturan Platform" },
];

export default function MasterShell({ children }: { children: ReactNode }) {
  const pathname = usePathname();
  const router = useRouter();
  const { user, token, logout, refreshMe, sesiSiap } = useAuthStore();
  const [tiketTerbuka, setTiketTerbuka] = useState(0);
  // Panel Master memakai branding GLOBAL platform (dari /auth/me).
  const branding = user?.branding;
  const logoURL = useBrandingEfek(branding, token);

  // Lencana tiket terbuka untuk menu Tiket Pengaduan — dimuat dari
  // ringkasan Master dan disegarkan tiap pindah halaman panel.
  useEffect(() => {
    if (!token || user?.jenis_akun !== "master") return;
    let hidup = true;
    apiMaster
      .ringkasan(token)
      .then((r) => {
        if (hidup) setTiketTerbuka(r.tiket_terbuka ?? 0);
      })
      .catch(() => { /* lencana best-effort */ });
    return () => {
      hidup = false;
    };
  }, [token, user, pathname]);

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
          {logoURL ? (
            // eslint-disable-next-line @next/next/no-img-element
            <img src={logoURL} alt="" className="brand-logo" />
          ) : (
            <span className="brand-badge">{inisialMerek(branding?.judul)}</span>
          )}
          <div>
            <b>{branding?.judul ?? "InvenTrack"}</b>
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
              {"lencana" in m && tiketTerbuka > 0 && (
                <span
                  style={{
                    marginLeft: 8,
                    fontSize: 11,
                    fontWeight: 700,
                    padding: "1px 7px",
                    borderRadius: 999,
                    color: "#fff",
                    background: "#dc2626",
                  }}
                >
                  {tiketTerbuka}
                </span>
              )}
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
