// Tombol "Lanjutkan dengan Google" (SaaS Fase 4) — dipakai
// halaman /login dan /daftar. Keaktifannya ditentukan konfigurasi
// platform PUBLIK (GET /platform/public-config tanpa sesi):
// kredensial Google belum diatur Master → tombol nonaktif dengan
// keterangan; sudah diatur → tautan navigasi penuh ke endpoint
// start API (alur OAuth mengalihkan browser keluar-masuk Google,
// bukan panggilan fetch).
"use client";

import { useEffect, useState } from "react";
import { API_URL, api } from "@/lib/api";

export default function TombolGoogle() {
  // null = sedang memuat konfigurasi.
  const [aktif, setAktif] = useState<boolean | null>(null);

  useEffect(() => {
    let hidup = true;
    api
      .konfigurasiPublik()
      .then((cfg) => {
        if (hidup) setAktif(cfg.google_terkonfigurasi);
      })
      .catch(() => {
        if (hidup) setAktif(false);
      });
    return () => {
      hidup = false;
    };
  }, []);

  return (
    <div style={{ marginTop: 14 }}>
      <div
        style={{
          display: "flex",
          alignItems: "center",
          gap: 10,
          margin: "4px 0 12px",
          color: "#6b7280",
          fontSize: 12.5,
        }}
      >
        <span style={{ flex: 1, height: 1, background: "#e5e7eb" }} />
        atau
        <span style={{ flex: 1, height: 1, background: "#e5e7eb" }} />
      </div>
      {aktif ? (
        <a
          className="btn ghost"
          style={{ width: "100%", justifyContent: "center" }}
          href={`${API_URL}/api/v1/auth/google/start`}
        >
          <b style={{ color: "#4285f4", marginRight: 2 }}>G</b> Lanjutkan dengan
          Google
        </a>
      ) : (
        <>
          <button
            className="btn ghost"
            style={{ width: "100%", justifyContent: "center" }}
            disabled
          >
            <b style={{ color: "#9ca3af", marginRight: 2 }}>G</b> Lanjutkan
            dengan Google
          </button>
          <p className="hint" style={{ textAlign: "center", marginBottom: 0 }}>
            {aktif === null
              ? "Memeriksa ketersediaan login Google…"
              : "Login Google belum diaktifkan pengelola platform."}
          </p>
        </>
      )}
    </div>
  );
}
