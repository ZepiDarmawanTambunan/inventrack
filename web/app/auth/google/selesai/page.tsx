// Halaman penyelesaian Login dengan Google (SaaS Fase 4) — tujuan
// pengalihan API seusai callback OAuth berhasil. Token tiba di
// FRAGMENT URL (#token=...) sehingga tidak pernah dikirim ke
// server & tidak masuk log; halaman ini membacanya, segera
// membersihkan fragment dari riwayat browser, menukar token
// menjadi sesi lewat /auth/me (store.masukDenganToken), lalu
// mengarahkan: Master → /platform, tenant → /dashboard (layar
// kunci AppShell menangani perusahaan yang terkunci).
"use client";

import { useRouter } from "next/navigation";
import { useEffect, useRef } from "react";
import { useAuthStore } from "@/store/auth";

export default function GoogleSelesaiPage() {
  const router = useRouter();
  const masukDenganToken = useAuthStore((s) => s.masukDenganToken);
  const jalan = useRef(false);

  useEffect(() => {
    if (jalan.current) return;
    jalan.current = true;
    const frag = new URLSearchParams(
      window.location.hash.replace(/^#/, "")
    );
    const token = frag.get("token");
    // Bersihkan fragment secepatnya — token tidak boleh menetap
    // di bilah alamat/riwayat.
    window.history.replaceState(null, "", window.location.pathname);
    if (!token) {
      router.replace("/login?error=google_gagal");
      return;
    }
    void (async () => {
      const user = await masukDenganToken(token);
      if (!user) {
        router.replace("/login?error=google_gagal");
        return;
      }
      router.replace(user.jenis_akun === "master" ? "/platform" : "/dashboard");
    })();
  }, [masukDenganToken, router]);

  return (
    <div className="login-wrap">
      <div className="card login-card" style={{ textAlign: "center" }}>
        <div className="brand" style={{ marginBottom: 14, justifyContent: "center" }}>
          <span className="brand-badge">IT</span>
          <div>
            <b>InvenTrack</b>
            <small>Manajemen Inventaris</small>
          </div>
        </div>
        <p style={{ fontSize: 15, margin: "8px 0 4px" }}>
          Menyelesaikan login Google…
        </p>
        <p className="hint" style={{ marginBottom: 0 }}>
          Anda akan diarahkan otomatis begitu sesi siap.
        </p>
      </div>
    </div>
  );
}
