// Penerapan branding efektif di klien (2026-10-31).
//
// Backend adalah SATU sumber resolusi (perusahaan → global →
// bawaan kode); modul ini hanya MENERAPKAN hasilnya ke dokumen:
//   - variabel CSS --primary & --secondary di akar dokumen
//     (seluruh komponen memakai variabel ini, jadi warna berganti
//     di mana-mana tanpa render ulang struktur);
//   - document.title = judul efektif;
//   - favicon diganti dari berkas efektif (diambil sebagai blob
//     karena endpoint tenant ber-token, lalu dijadikan object URL);
//   - logo diambil sebagai blob untuk ditampilkan di sidebar.
import { useEffect, useState } from "react";
import { ambilBlobURL, type BrandingInfo } from "@/lib/api";

let faviconObjURL = "";

/** Inisial lencana merek cadangan (tanpa logo): "InvenTrack" →
 *  "IT", "Toko Saya" → "TS". */
export function inisialMerek(judul?: string): string {
  const kata = (judul ?? "InvenTrack").trim().split(/\s+/).filter(Boolean);
  if (kata.length === 0) return "IT";
  if (kata.length === 1) return kata[0].slice(0, 2).toUpperCase();
  return (kata[0][0] + kata[1][0]).toUpperCase();
}

/** Terapkan warna & judul (sinkron, murah — aman dipanggil ulang). */
export function terapkanWarnaDanJudul(b: BrandingInfo): void {
  const root = document.documentElement;
  root.style.setProperty("--primary", b.warna_primer);
  root.style.setProperty("--secondary", b.warna_sekunder);
  document.title = b.judul;
}

/** Ganti favicon dokumen dari berkas branding efektif. */
export async function terapkanFavicon(b: BrandingInfo, token: string | null): Promise<void> {
  if (!b.favicon_url) return;
  const url = await ambilBlobURL(token, b.favicon_url);
  if (!url) return;
  let link = document.querySelector<HTMLLinkElement>("link[rel='icon']");
  if (!link) {
    link = document.createElement("link");
    link.rel = "icon";
    document.head.appendChild(link);
  }
  if (faviconObjURL) URL.revokeObjectURL(faviconObjURL);
  faviconObjURL = url;
  link.href = url;
}

/** Terapkan branding penuh (warna, judul, favicon). */
export function terapkanBranding(b: BrandingInfo | undefined, token: string | null): void {
  if (!b) return;
  terapkanWarnaDanJudul(b);
  void terapkanFavicon(b, token);
}

/**
 * Hook cangkang aplikasi: terapkan branding setiap profil berubah
 * (termasuk sesudah Owner menyimpan branding baru — AppShell memuat
 * ulang /auth/me) dan kembalikan object URL logo efektif untuk
 * ditampilkan di sidebar (null = pakai lencana inisial).
 */
export function useBrandingEfek(
  b: BrandingInfo | undefined,
  token: string | null
): string | null {
  const [logoURL, setLogoURL] = useState<string | null>(null);

  useEffect(() => {
    terapkanBranding(b, token);
  }, [b, token]);

  useEffect(() => {
    let hidup = true;
    if (!b?.logo_url) {
      setLogoURL(null);
      return;
    }
    ambilBlobURL(token, b.logo_url).then((u) => {
      if (hidup) setLogoURL(u);
    });
    return () => {
      hidup = false;
    };
  }, [b, token]);

  return logoURL;
}
