// Halaman pendaftaran perusahaan (SaaS Fase 1) — POST
// /api/v1/auth/register membuat perusahaan + akun Owner pertama +
// langganan trial 30 hari, lalu langsung masuk (auto-login).
"use client";

import Link from "next/link";
import { useRouter } from "next/navigation";
import { useState } from "react";
import TombolGoogle from "@/components/TombolGoogle";
import { useAuthStore } from "@/store/auth";

export default function DaftarPage() {
  const router = useRouter();
  const { register, loading, error } = useAuthStore();
  const [perusahaan, setPerusahaan] = useState("");
  const [nama, setNama] = useState("");
  const [email, setEmail] = useState("");
  const [sandi, setSandi] = useState("");

  async function onSubmit(e: React.FormEvent) {
    e.preventDefault();
    if (await register(perusahaan, nama, email, sandi)) {
      router.replace("/dashboard");
    }
  }

  return (
    <div className="login-wrap">
      <form className="card login-card" onSubmit={onSubmit}>
        <div className="brand" style={{ marginBottom: 14 }}>
          <span className="brand-badge">IT</span>
          <div>
            <b>InvenTrack</b>
            <small>Manajemen Inventaris</small>
          </div>
        </div>
        <h1 style={{ fontSize: 20, margin: "0 0 4px" }}>Buat Akun Perusahaan</h1>
        <p className="hint" style={{ marginTop: 0 }}>
          Gratis <b>uji coba 30 hari</b>. Anda menjadi <b>Owner</b> — pemilik
          akun perusahaan yang dapat membuat akun untuk tim Anda.
        </p>
        {error && <div className="error">{error}</div>}
        <div className="field">
          <label htmlFor="perusahaan">Nama perusahaan</label>
          <input
            id="perusahaan"
            value={perusahaan}
            onChange={(e) => setPerusahaan(e.target.value)}
            required
            placeholder="cth. PT Maju Bersama"
          />
        </div>
        <div className="field">
          <label htmlFor="nama">Nama Anda</label>
          <input
            id="nama"
            value={nama}
            onChange={(e) => setNama(e.target.value)}
            required
            placeholder="Nama lengkap Anda"
          />
        </div>
        <div className="field">
          <label htmlFor="email">Email</label>
          <input
            id="email"
            type="email"
            value={email}
            onChange={(e) => setEmail(e.target.value)}
            required
            placeholder="nama@perusahaan.id"
          />
        </div>
        <div className="field">
          <label htmlFor="sandi">Kata sandi</label>
          <input
            id="sandi"
            type="password"
            value={sandi}
            onChange={(e) => setSandi(e.target.value)}
            required
            minLength={8}
            placeholder="Minimal 8 karakter"
          />
        </div>
        <button className="btn" style={{ width: "100%", justifyContent: "center" }} disabled={loading}>
          {loading ? "Membuat akun…" : "Daftar & Mulai Trial"}
        </button>
        <TombolGoogle />
        <p className="hint" style={{ textAlign: "center" }}>
          Dengan Google, perusahaan dibuat otomatis dari nama akun
          Google Anda (dapat diganti kemudian) dan trial 30 hari
          langsung berjalan.
        </p>
        <p className="hint" style={{ textAlign: "center", marginBottom: 0 }}>
          Sudah punya akun? <Link href="/login">Masuk di sini</Link>
        </p>
      </form>
    </div>
  );
}
