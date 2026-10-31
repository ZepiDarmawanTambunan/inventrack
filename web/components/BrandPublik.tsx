// Blok merek halaman pra-login (masuk & daftar): mengambil
// branding GLOBAL dari public-config lalu menerapkannya (judul
// tab, warna primer/sekunder, favicon, logo). Perusahaan pengguna
// belum diketahui sebelum login — sesudah masuk, AppShell
// menggantinya dengan branding perusahaan dari /auth/me.
"use client";

import { useEffect, useState } from "react";
import { ambilBlobURL, api, type BrandingInfo } from "@/lib/api";
import { inisialMerek, terapkanBranding } from "@/lib/branding";

export default function BrandPublik({ sub }: { sub: string }) {
  const [b, setB] = useState<BrandingInfo | null>(null);
  const [logo, setLogo] = useState<string | null>(null);

  useEffect(() => {
    let hidup = true;
    api
      .konfigurasiPublik()
      .then((cfg) => {
        if (!hidup || !cfg.branding) return;
        setB(cfg.branding);
        terapkanBranding(cfg.branding, null);
        if (cfg.branding.logo_url) {
          ambilBlobURL(null, cfg.branding.logo_url).then((u) => {
            if (hidup) setLogo(u);
          });
        }
      })
      .catch(() => {
        /* branding best-effort: halaman tetap tampil bawaan */
      });
    return () => {
      hidup = false;
    };
  }, []);

  return (
    <div className="brand" style={{ marginBottom: 14 }}>
      {logo ? (
        // eslint-disable-next-line @next/next/no-img-element
        <img src={logo} alt="" className="brand-logo" />
      ) : (
        <span className="brand-badge">{inisialMerek(b?.judul)}</span>
      )}
      <div>
        <b>{b?.judul ?? "InvenTrack"}</b>
        <small>{sub}</small>
      </div>
    </div>
  );
}
