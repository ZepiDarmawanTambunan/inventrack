// Profil & Keamanan (2026-11-02) — layanan mandiri akun pengguna
// tenant: melihat identitasnya, mengubah NAMA TAMPIL sendiri
// (PUT /auth/profil), dan mengganti KATA SANDI sendiri
// (PUT /auth/sandi). Halaman ini SENGAJA tidak terikat menu RBAC:
// setiap pengguna yang masuk boleh mengelola akunnya sendiri,
// sama seperti /auth/me. Email, peran, dan unit TIDAK diubah di
// sini — itu wewenang Owner/admin (Organisasi & Unit).
//
// Ganti sandi meniru pola Master (/platform/pengaturan): sandi saat
// ini diverifikasi server (salah → 401, sesi tetap hidup — klien
// memakai fetch khusus agar 401 itu tidak memicu sesi-berakhir),
// sandi baru ≥ 8 & ≠ lama (→ 422). Lupa sandi? Belum ada pemulihan
// mandiri lewat email (pengiriman email nyata belum tersambung) —
// jalurnya: minta Owner mereset dari Organisasi & Unit.
"use client";

import { useEffect, useState } from "react";
import AppShell from "@/components/AppShell";
import { api } from "@/lib/api";
import { useAuthStore } from "@/store/auth";

export default function ProfilPage() {
  const { token, user, refreshMe } = useAuthStore();

  // Ubah nama tampil.
  const [nama, setNama] = useState("");
  const [sibukNama, setSibukNama] = useState(false);
  const [gagalNama, setGagalNama] = useState<string | null>(null);
  const [pesanNama, setPesanNama] = useState<string | null>(null);

  // Ganti kata sandi.
  const [sandiLama, setSandiLama] = useState("");
  const [sandiBaru, setSandiBaru] = useState("");
  const [sandiKonfirmasi, setSandiKonfirmasi] = useState("");
  const [sibukSandi, setSibukSandi] = useState(false);
  const [gagalSandi, setGagalSandi] = useState<string | null>(null);
  const [pesanSandi, setPesanSandi] = useState<string | null>(null);

  useEffect(() => {
    if (user?.nama) setNama(user.nama);
  }, [user?.nama]);

  async function simpanNama() {
    if (!token) return;
    setGagalNama(null);
    setPesanNama(null);
    if (nama.trim() === "") {
      setGagalNama("Nama tidak boleh kosong.");
      return;
    }
    setSibukNama(true);
    try {
      await api.ubahProfil(token, nama.trim());
      await refreshMe();
      setPesanNama("Nama tampil berhasil diubah.");
    } catch (e) {
      setGagalNama(e instanceof Error ? e.message : "Gagal mengubah nama");
    } finally {
      setSibukNama(false);
    }
  }

  async function ubahSandi() {
    if (!token) return;
    setGagalSandi(null);
    setPesanSandi(null);
    // Validasi sisi klien (server menegakkan aturan yang sama).
    if (!sandiLama || !sandiBaru || !sandiKonfirmasi) {
      setGagalSandi("Semua kolom kata sandi wajib diisi.");
      return;
    }
    if (sandiBaru.length < 8) {
      setGagalSandi("Kata sandi baru minimal 8 karakter.");
      return;
    }
    if (sandiBaru !== sandiKonfirmasi) {
      setGagalSandi("Konfirmasi kata sandi baru tidak sama.");
      return;
    }
    if (sandiBaru === sandiLama) {
      setGagalSandi("Kata sandi baru tidak boleh sama dengan kata sandi saat ini.");
      return;
    }
    setSibukSandi(true);
    try {
      const v = await api.gantiSandiSendiri(token, {
        sandi_saat_ini: sandiLama,
        sandi_baru: sandiBaru,
      });
      setPesanSandi(v.pesan || "Kata sandi berhasil diubah.");
      setSandiLama("");
      setSandiBaru("");
      setSandiKonfirmasi("");
    } catch (e) {
      setGagalSandi(e instanceof Error ? e.message : "Gagal mengubah kata sandi");
    } finally {
      setSibukSandi(false);
    }
  }

  return (
    <AppShell>
      <h1>Profil & Keamanan</h1>
      <p className="page-sub">
        {user?.perusahaan?.nama ?? "Perusahaan Anda"} — kelola nama tampil dan kata sandi akun Anda sendiri.
      </p>

      <div className="card" style={{ marginBottom: 14 }}>
        <h3 style={{ marginTop: 0 }}>Identitas Akun</h3>
        <div className="table-wrap"><table>
          <tbody>
            <tr><td style={{ width: 160 }}><b>Email</b></td><td>{user?.email}</td></tr>
            <tr><td><b>Peran</b></td><td>{user?.peran}{user?.peran_tambahan ? ` + ${user.peran_tambahan}` : ""}</td></tr>
            <tr><td><b>Unit Kerja</b></td><td>{user?.unit_kerja || "Semua unit"}</td></tr>
            <tr><td><b>Perusahaan</b></td><td>{user?.perusahaan?.nama ?? "—"}</td></tr>
          </tbody>
        </table></div>
        <p className="hint">
          Email, peran, dan unit kerja hanya dapat diubah oleh Owner/admin perusahaan Anda
          (halaman Organisasi & Unit).
        </p>

        {gagalNama && <div className="error">{gagalNama}</div>}
        {pesanNama && <div className="ok-note">{pesanNama}</div>}
        <div className="field">
          <label htmlFor="pf-nama">Nama tampil</label>
          <input
            id="pf-nama"
            value={nama}
            onChange={(e) => setNama(e.target.value)}
          />
        </div>
        <button className="btn" onClick={simpanNama} disabled={sibukNama}>
          {sibukNama ? "Menyimpan…" : "Simpan Nama"}
        </button>
      </div>

      <div className="card">
        <h3 style={{ marginTop: 0 }}>Keamanan — Ganti Kata Sandi</h3>
        <p className="hint" style={{ marginTop: 0 }}>
          Mengubah kata sandi akun Anda yang sedang masuk. Sandi saat ini
          diverifikasi server; setelah berhasil, sesi Anda tetap aktif —
          tidak perlu masuk ulang. Lupa kata sandi? Pemulihan mandiri
          lewat email belum tersedia — hubungi Owner perusahaan Anda
          untuk meresetnya dari halaman Organisasi & Unit.
        </p>
        {gagalSandi && <div className="error">{gagalSandi}</div>}
        {pesanSandi && <div className="ok-note">{pesanSandi}</div>}
        <div className="field">
          <label htmlFor="pf-sl">Sandi Saat Ini</label>
          <input
            id="pf-sl"
            type="password"
            autoComplete="current-password"
            value={sandiLama}
            onChange={(e) => setSandiLama(e.target.value)}
          />
        </div>
        <div className="field">
          <label htmlFor="pf-sb">Sandi Baru</label>
          <input
            id="pf-sb"
            type="password"
            autoComplete="new-password"
            value={sandiBaru}
            onChange={(e) => setSandiBaru(e.target.value)}
          />
          <p className="hint" style={{ margin: "6px 0 0" }}>
            Minimal 8 karakter dan tidak boleh sama dengan sandi saat ini.
          </p>
        </div>
        <div className="field">
          <label htmlFor="pf-sk">Konfirmasi Sandi Baru</label>
          <input
            id="pf-sk"
            type="password"
            autoComplete="new-password"
            value={sandiKonfirmasi}
            onChange={(e) => setSandiKonfirmasi(e.target.value)}
          />
        </div>
        <button className="btn" onClick={ubahSandi} disabled={sibukSandi}>
          {sibukSandi ? "Mengubah…" : "Ubah Kata Sandi"}
        </button>
      </div>
    </AppShell>
  );
}
