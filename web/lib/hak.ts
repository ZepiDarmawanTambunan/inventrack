// Helper hak akses (RBAC dinamis) — satu pola untuk semua halaman:
//   bisa("inventaris")    → menu boleh DILIHAT (menyaring sidebar & rute)
//   boleh("items.create") → aksi boleh DILAKUKAN (menyaring tombol)
//
// Sumbernya hak_akses efektif dari server (GET /auth/me): gabungan
// peran utama + tambahan menurut pembagian izin di database — Super
// Admin dapat mengubahnya dari Pengaturan dan perubahan berlaku
// tanpa login ulang (AppShell memuat ulang /me saat sesi dimuat).
// Frontend hanya MENYARING TAMPILAN; penegakan sesungguhnya selalu
// di server (403) — menyembunyikan tombol bukan pengganti penjagaan.

import { useAuthStore } from "@/store/auth";

/** Versi hook untuk komponen (bereaksi saat profil dimuat ulang). */
export function useHak() {
  const user = useAuthStore((s) => s.user);
  const menu = user?.hak_akses?.menu ?? [];
  const aksi = user?.hak_akses?.aksi ?? [];
  return {
    dimuat: !!user?.hak_akses,
    bisa: (m: string) => menu.includes(m),
    boleh: (a: string) => aksi.includes(a),
  };
}
