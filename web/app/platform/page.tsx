// Dashboard panel Master (SaaS Fase 3) — kartu statistik platform
// (perusahaan per status, akun, pendapatan), daftar perusahaan
// yang langganannya berakhir ≤ 7 hari, pendaftaran terbaru, dan
// pembayaran terbaru. Data: GET /master/ringkasan (diperluas).
// Kerangka & penjagaan sesi ditangani MasterShell (layout).
//
// Jalur ini /platform — BUKAN /master, karena /master sudah lama
// menjadi halaman Data Master milik tenant.
"use client";

import Link from "next/link";
import { useEffect, useState } from "react";
import { apiMaster, rp, type RingkasanMaster } from "@/lib/api";
import {
  LABEL_STATUS_BAYAR,
  LABEL_STATUS_LANGGANAN,
  gayaLencana,
  gayaStatusBayar,
  gayaStatusLangganan,
} from "@/lib/platform";
import { useAuthStore } from "@/store/auth";

export default function PlatformDashboardPage() {
  const { token } = useAuthStore();
  const [r, setR] = useState<RingkasanMaster | null>(null);
  const [gagal, setGagal] = useState<string | null>(null);

  useEffect(() => {
    if (!token) return;
    apiMaster
      .ringkasan(token)
      .then(setR)
      .catch((e) =>
        setGagal(e instanceof Error ? e.message : "Gagal memuat ringkasan")
      );
  }, [token]);

  const kartu: { label: string; nilai: string }[] = [
    { label: "Total Perusahaan", nilai: r ? String(r.total_perusahaan) : "…" },
    { label: "Sedang Trial", nilai: r ? String(r.trial) : "…" },
    { label: "Langganan Aktif", nilai: r ? String(r.aktif) : "…" },
    { label: "Kedaluwarsa", nilai: r ? String(r.kedaluwarsa) : "…" },
    { label: "Ditangguhkan", nilai: r ? String(r.suspend) : "…" },
    { label: "Total Akun Pengguna", nilai: r ? String(r.total_akun) : "…" },
    {
      label: "Pendapatan Bulan Ini",
      nilai: r ? rp(r.pendapatan.bulan_ini) : "…",
    },
    {
      label: "Total Pendapatan (Lunas)",
      nilai: r ? rp(r.pendapatan.total_lunas) : "…",
    },
  ];

  return (
    <div>
      <h1 style={{ fontSize: 22, margin: "0 0 4px" }}>Dashboard Platform</h1>
      <p className="hint" style={{ marginTop: 0 }}>
        Ringkasan seluruh perusahaan, langganan, dan pendapatan InvenTrack.
      </p>
      {gagal && <div className="error">{gagal}</div>}
      <div
        style={{
          display: "grid",
          gap: 12,
          gridTemplateColumns: "repeat(auto-fit, minmax(180px, 1fr))",
          marginBottom: 20,
        }}
      >
        {kartu.map((k) => (
          <div key={k.label} className="card" style={{ textAlign: "center" }}>
            <div style={{ fontSize: 24, fontWeight: 700 }}>{k.nilai}</div>
            <div className="hint" style={{ margin: 0 }}>{k.label}</div>
          </div>
        ))}
      </div>

      <div
        style={{
          display: "grid",
          gap: 16,
          gridTemplateColumns: "repeat(auto-fit, minmax(320px, 1fr))",
          alignItems: "start",
        }}
      >
        <div className="card">
          <h2 style={{ fontSize: 16, marginTop: 0 }}>
            Berakhir ≤ 7 Hari ({r?.berakhir_7_hari.length ?? 0})
          </h2>
          {!r || r.berakhir_7_hari.length === 0 ? (
            <p className="hint" style={{ margin: 0 }}>
              Tidak ada langganan yang berakhir dalam 7 hari ke depan.
            </p>
          ) : (
            <div className="table-wrap">
              <table className="table">
                <thead>
                  <tr>
                    <th>Perusahaan</th>
                    <th>Berakhir</th>
                    <th>Sisa</th>
                  </tr>
                </thead>
                <tbody>
                  {r.berakhir_7_hari.map((b) => (
                    <tr key={b.id}>
                      <td>
                        <Link href={`/platform/perusahaan/${b.id}`}>{b.nama}</Link>
                      </td>
                      <td>{b.berakhir.slice(0, 10)}</td>
                      <td>{b.sisa_hari} hari</td>
                    </tr>
                  ))}
                </tbody>
              </table>
            </div>
          )}
        </div>

        <div className="card">
          <h2 style={{ fontSize: 16, marginTop: 0 }}>Pendaftaran Terbaru</h2>
          {!r || r.pendaftaran_terbaru.length === 0 ? (
            <p className="hint" style={{ margin: 0 }}>Belum ada perusahaan.</p>
          ) : (
            <div className="table-wrap">
              <table className="table">
                <thead>
                  <tr>
                    <th>Perusahaan</th>
                    <th>Status</th>
                    <th>Terdaftar</th>
                  </tr>
                </thead>
                <tbody>
                  {r.pendaftaran_terbaru.map((p) => (
                    <tr key={p.id}>
                      <td>
                        <Link href={`/platform/perusahaan/${p.id}`}>{p.nama}</Link>
                      </td>
                      <td>
                        <span style={{ ...gayaLencana, ...gayaStatusLangganan(p.status_efektif) }}>
                          {LABEL_STATUS_LANGGANAN[p.status_efektif] ?? p.status_efektif}
                        </span>
                      </td>
                      <td>{p.dibuat_pada.slice(0, 10)}</td>
                    </tr>
                  ))}
                </tbody>
              </table>
            </div>
          )}
        </div>

        <div className="card">
          <h2 style={{ fontSize: 16, marginTop: 0 }}>Pembayaran Terbaru</h2>
          {!r || r.pembayaran_terbaru.length === 0 ? (
            <p className="hint" style={{ margin: 0 }}>
              Belum ada pembayaran tercatat.
            </p>
          ) : (
            <div className="table-wrap">
              <table className="table">
                <thead>
                  <tr>
                    <th>Perusahaan</th>
                    <th>Jumlah</th>
                    <th>Status</th>
                  </tr>
                </thead>
                <tbody>
                  {r.pembayaran_terbaru.map((p) => (
                    <tr key={p.id}>
                      <td>{p.perusahaan.nama}</td>
                      <td>{rp(p.jumlah)}</td>
                      <td>
                        <span style={{ ...gayaLencana, ...gayaStatusBayar(p.status) }}>
                          {LABEL_STATUS_BAYAR[p.status] ?? p.status}
                        </span>
                      </td>
                    </tr>
                  ))}
                </tbody>
              </table>
            </div>
          )}
        </div>
      </div>
    </div>
  );
}
