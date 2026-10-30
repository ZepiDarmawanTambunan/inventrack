// Panel Master platform (SaaS Fase 1) — ringkasan monitoring
// sederhana dari GET /master/ringkasan. Shell mandiri (BUKAN
// AppShell tenant): akun Master tidak punya perusahaan, menu
// tenant, atau langganan. Panel penuh (paket, token Midtrans &
// Google, daftar perusahaan) menyusul di Fase 3.
//
// Jalur ini /platform — BUKAN /master, karena /master sudah lama
// menjadi halaman Data Master milik tenant.
"use client";

import { useRouter } from "next/navigation";
import { useEffect, useState } from "react";
import { api, type RingkasanMaster } from "@/lib/api";
import { useAuthStore } from "@/store/auth";

export default function PlatformPage() {
  const router = useRouter();
  const { token, user, logout, sesiSiap } = useAuthStore();
  const [ringkasan, setRingkasan] = useState<RingkasanMaster | null>(null);
  const [gagal, setGagal] = useState<string | null>(null);

  useEffect(() => {
    if (!sesiSiap) return;
    if (!token) {
      router.replace("/login");
      return;
    }
    if (user && user.jenis_akun !== "master") {
      router.replace("/dashboard");
      return;
    }
    api
      .masterSummary(token)
      .then(setRingkasan)
      .catch((e) => setGagal(e instanceof Error ? e.message : "Gagal memuat ringkasan"));
  }, [sesiSiap, token, user, router]);

  if (!sesiSiap) {
    return (
      <div className="login-wrap">
        <p className="hint" style={{ fontSize: 14 }}>Memulihkan sesi…</p>
      </div>
    );
  }

  const kartu: { label: string; nilai: number | undefined }[] = [
    { label: "Total Perusahaan", nilai: ringkasan?.total_perusahaan },
    { label: "Sedang Trial", nilai: ringkasan?.trial },
    { label: "Langganan Aktif", nilai: ringkasan?.aktif },
    { label: "Kedaluwarsa", nilai: ringkasan?.kedaluwarsa },
    { label: "Ditangguhkan", nilai: ringkasan?.suspend },
    { label: "Total Akun Pengguna", nilai: ringkasan?.total_akun },
  ];

  return (
    <div style={{ maxWidth: 880, margin: "0 auto", padding: 24 }}>
      <div style={{ display: "flex", alignItems: "center", gap: 12, marginBottom: 4 }}>
        <span className="brand-badge">IT</span>
        <div style={{ flex: 1 }}>
          <b style={{ fontSize: 18 }}>Panel Master — InvenTrack</b>
          <div className="hint" style={{ margin: 0 }}>
            {user?.nama} • Akun Master Platform
          </div>
        </div>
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
      <p className="hint">
        Ringkasan platform saat ini. Pengelolaan paket & biaya, token Midtrans
        dan Google Auth, serta daftar perusahaan per baris menyusul pada fase
        panel Master berikutnya.
      </p>
      {gagal && <div className="error">{gagal}</div>}
      <div
        style={{
          display: "grid",
          gap: 12,
          gridTemplateColumns: "repeat(auto-fit, minmax(180px, 1fr))",
        }}
      >
        {kartu.map((k) => (
          <div key={k.label} className="card" style={{ textAlign: "center" }}>
            <div style={{ fontSize: 30, fontWeight: 700 }}>
              {k.nilai === undefined ? "…" : k.nilai}
            </div>
            <div className="hint" style={{ margin: 0 }}>{k.label}</div>
          </div>
        ))}
      </div>
    </div>
  );
}
