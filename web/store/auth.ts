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
  login: (email: string, kata_sandi: string) => Promise<boolean>;
  /** Muat ulang profil + hak_akses efektif dari server (/auth/me) —
   *  dipakai AppShell saat sesi dimuat agar perubahan peran/izin dari
   *  Super Admin langsung tercermin di tampilan tanpa login ulang. */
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
      // Login lewat API; token & profil disimpan agar sesi bertahan saat refresh.
      login: async (email, kata_sandi) => {
        set({ loading: true, error: null });
        try {
          const res = await api.login(email, kata_sandi);
          set({ token: res.token, user: res.user, loading: false });
          return true;
        } catch (e) {
          set({
            loading: false,
            error: e instanceof Error ? e.message : "Login gagal",
          });
          return false;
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
