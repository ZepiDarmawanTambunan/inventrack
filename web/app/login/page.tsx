// Halaman login — tersambung POST /api/v1/auth/login lewat store auth.
// Akun Master platform diarahkan ke panel Master (/platform), akun
// perusahaan ke dashboard aplikasinya.
"use client";

import Link from "next/link";
import { useRouter } from "next/navigation";
import { useState } from "react";
import { useAuthStore } from "@/store/auth";

export default function LoginPage() {
  const router = useRouter();
  const { login, loading, error } = useAuthStore();
  const [email, setEmail] = useState("");
  const [sandi, setSandi] = useState("");

  async function onSubmit(e: React.FormEvent) {
    e.preventDefault();
    if (await login(email, sandi)) {
      const u = useAuthStore.getState().user;
      router.replace(u?.jenis_akun === "master" ? "/platform" : "/dashboard");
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
        <h1 style={{ fontSize: 20, margin: "0 0 4px" }}>Masuk</h1>
        <p className="hint" style={{ marginTop: 0 }}>
          Masuk dengan akun yang diberikan admin Anda.
        </p>
        {error && <div className="error">{error}</div>}
        <div className="field">
          <label htmlFor="email">Email</label>
          <input
            id="email"
            type="email"
            value={email}
            onChange={(e) => setEmail(e.target.value)}
            required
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
            placeholder="••••••••"
          />
        </div>
        <button className="btn" style={{ width: "100%", justifyContent: "center" }} disabled={loading}>
          {loading ? "Memeriksa…" : "Masuk"}
        </button>
        <p className="hint" style={{ textAlign: "center", marginBottom: 0 }}>
          Perusahaan Anda belum memakai InvenTrack?{" "}
          <Link href="/daftar">Buat akun perusahaan</Link> — gratis 30 hari.
        </p>
      </form>
    </div>
  );
}
