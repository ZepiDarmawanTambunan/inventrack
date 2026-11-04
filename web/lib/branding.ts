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
// href favicon bawaan dokumen (dari app/favicon.ico & icon.svg
// yang dirender Next) — ditangkap saat pertama kali diganti agar
// bisa DIPULIHKAN ketika branding efektif tidak lagi punya favicon
// (perusahaan mengosongkan faviconnya & global pun tidak punya).
let faviconBawaan = "";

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
  let link = document.querySelector<HTMLLinkElement>("link[rel='icon']");
  if (!b.favicon_url) {
    // Celah yang diperbaiki (ronde UX 2026-11-04): versi lama
    // berhenti di sini — favicon kustom yang telanjur terpasang
    // sebagai blob TETAP tampil di tab walau perusahaan sudah
    // mengosongkannya (atau pengguna pindah ke konteks global
    // tanpa favicon), sampai tab dimuat ulang penuh. Kini favicon
    // bawaan dipulihkan dan blob lama dibebaskan.
    if (link && faviconObjURL && link.href === faviconObjURL) {
      if (faviconBawaan) link.href = faviconBawaan;
      URL.revokeObjectURL(faviconObjURL);
      faviconObjURL = "";
    }
    return;
  }
  const url = await ambilBlobURL(token, b.favicon_url);
  if (!url) return;
  if (!link) {
    link = document.createElement("link");
    link.rel = "icon";
    document.head.appendChild(link);
  }
  if (!faviconBawaan && link.href && !link.href.startsWith("blob:")) {
    faviconBawaan = link.href;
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
