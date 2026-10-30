// Store autentikasi global (zustand + persist ke localStorage).
// Pola InvenTrack: Halaman → Store → lib/api → Backend.
import { create } from "zustand";
import { persist } from "zustand/middleware";
import { api, type User } from "@/lib/api";

interface AuthState {
  token: string | null;
  user: User | null;
  loading: boolean;
  error: string | null;
  /** sesiSiap = pemulihan sesi dari localStorage SUDAH selesai dinilai.
   *  Rehidrasi zustand/persist berjalan ASINKRON: pada render pertama
   *  setelah muat ulang penuh / deep-link, token masih null walau sesi
   *  tersimpan sah — penjaga rute yang memutuskan dari keadaan itu
   *  membuang pengguna ke /login (bug balapan temuan uji browser).
   *  Selama sesiSiap=false TIDAK ADA keputusan pengalihan yang boleh
   *  diambil dari token; AppShell menampilkan status memulihkan. */
  sesiSiap: boolean;
  login: (email: string, kata_sandi: string) => Promise<boolean>;
  /** SaaS Fase 1: daftar perusahaan baru → langsung masuk sebagai
   *  Owner perusahaan itu (auto-login dari POST /auth/register). */
  register: (
    namaPerusahaan: string,
    nama: string,
    email: string,
    kataSandi: string
  ) => Promise<boolean>;
  /** SaaS Fase 4: masuk dengan token yang sudah diterbitkan server
   *  (alur Login dengan Google — halaman /auth/google/selesai):
   *  simpan token, lalu muat profil dari /auth/me. Mengembalikan
   *  profil pengguna (agar pemanggil dapat mengarahkan master →
   *  /platform, tenant → /dashboard); null bila token ditolak. */
  masukDenganToken: (token: string) => Promise<User | null>;
  /** Muat ulang profil + hak_akses efektif dari server (/auth/me) —
   *  dipakai AppShell saat sesi dimuat agar perubahan peran/izin dari
   *  Owner langsung tercermin di tampilan tanpa login ulang. */
  refreshMe: () => Promise<void>;
  logout: () => void;
}

export const useAuthStore = create<AuthState>()(
  persist(
    (set, get) => ({
      token: null,
      user: null,
      loading: false,
      error: null,
      sesiSiap: false,
      // Login lewat API; token & profil disimpan agar sesi bertahan saat refresh.
      login: async (email, kata_sandi) => {
        set({ loading: true, error: null });
        try {
          const res = await api.login(email, kata_sandi);
          set({ token: res.token, user: res.user, loading: false, sesiSiap: true });
          return true;
        } catch (e) {
          set({
            loading: false,
            error: e instanceof Error ? e.message : "Login gagal",
          });
          return false;
        }
      },
      register: async (namaPerusahaan, nama, email, kataSandi) => {
        set({ loading: true, error: null });
        try {
          const res = await api.register(namaPerusahaan, nama, email, kataSandi);
          set({ token: res.token, user: res.user, loading: false, sesiSiap: true });
          return true;
        } catch (e) {
          set({
            loading: false,
            error: e instanceof Error ? e.message : "Pendaftaran gagal",
          });
          return false;
        }
      },
      masukDenganToken: async (tokenBaru) => {
        set({ loading: true, error: null });
        try {
          const user = await api.me(tokenBaru);
          set({ token: tokenBaru, user, loading: false, sesiSiap: true });
          return user;
        } catch {
          set({ token: null, user: null, loading: false });
          return null;
        }
      },
      refreshMe: async () => {
        const { token } = get();
        if (!token) return;
        try {
          const user = await api.me(token);
          set({ user });
        } catch {
          /* sesi kedaluwarsa ditangani penjaga halaman lain */
        }
      },
      logout: () => set({ token: null, user: null, error: null }),
    }),
    { name: "inventrack-auth", partialize: (s) => ({ token: s.token, user: s.user }) as AuthState }
  )
);

// Tandai pemulihan sesi selesai begitu rehidrasi persist tuntas.
// onFinishHydration menutup kasus hidrasi yang masih berjalan saat
// modul ini dimuat; hasHydrated() menutup kasus sebaliknya (hidrasi
// keburu selesai lebih dulu). Tanpa keduanya, sesiSiap bisa tertinggal
// false selamanya pada salah satu urutan waktu.
// Hanya di browser: di server (prerender) localStorage tidak ada dan
// API .persist tidak terpasang — sesiSiap memang harus tetap false di
// sana agar keluaran server selalu status "memulihkan sesi".
if (typeof window !== "undefined") {
  useAuthStore.persist.onFinishHydration(() => {
    useAuthStore.setState({ sesiSiap: true });
  });
  if (useAuthStore.persist.hasHydrated()) {
    useAuthStore.setState({ sesiSiap: true });
  }
}
