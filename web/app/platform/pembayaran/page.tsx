// Pembayaran lintas perusahaan panel Master (SaaS Fase 3): kartu
// ringkasan (total lunas, lunas bulan ini, jumlah per status),
// tabel semua pembayaran platform, dan saring status.
"use client";

import { useCallback, useEffect, useState } from "react";
import { apiMaster, rp, type PembayaranMaster } from "@/lib/api";
import {
  LABEL_STATUS_BAYAR,
  gayaLencana,
  gayaStatusBayar,
} from "@/lib/platform";
import { useAuthStore } from "@/store/auth";

const PER_HALAMAN = 20;

interface RingkasanBayar {
  total_lunas: number;
  lunas_bulan_ini: number;
  per_status: Record<string, number>;
}

export default function PlatformPembayaranPage() {
  const { token } = useAuthStore();
  const [daftar, setDaftar] = useState<PembayaranMaster[]>([]);
  const [ringkasan, setRingkasan] = useState<RingkasanBayar | null>(null);
  const [total, setTotal] = useState(0);
  const [halaman, setHalaman] = useState(1);
  const [status, setStatus] = useState("");
  const [gagal, setGagal] = useState<string | null>(null);

  const muat = useCallback(() => {
    if (!token) return;
    apiMaster
      .daftarPembayaran(token, { status: status || undefined, halaman })
      .then((v) => {
        setDaftar(v.daftar);
        setTotal(v.total);
        setRingkasan(v.ringkasan);
        setGagal(null);
      })
      .catch((e) =>
        setGagal(e instanceof Error ? e.message : "Gagal memuat pembayaran")
      );
  }, [token, status, halaman]);

  useEffect(() => {
    muat();
  }, [muat]);

  const totalHalaman = Math.max(1, Math.ceil(total / PER_HALAMAN));

  const kartu: { label: string; nilai: string }[] = [
    {
      label: "Total Pendapatan (Lunas)",
      nilai: ringkasan ? rp(ringkasan.total_lunas) : "…",
    },
    {
      label: "Lunas Bulan Ini",
      nilai: ringkasan ? rp(ringkasan.lunas_bulan_ini) : "…",
    },
    {
      label: "Transaksi Lunas",
      nilai: ringkasan ? String(ringkasan.per_status.lunas ?? 0) : "…",
    },
    {
      label: "Menunggu Pembayaran",
      nilai: ringkasan ? String(ringkasan.per_status.menunggu ?? 0) : "…",
    },
    {
      label: "Gagal + Kedaluwarsa",
      nilai: ringkasan
        ? String(
            (ringkasan.per_status.gagal ?? 0) +
              (ringkasan.per_status.kedaluwarsa ?? 0)
          )
        : "…",
    },
  ];

  return (
    <div>
      <h1 style={{ fontSize: 22, margin: "0 0 4px" }}>Pembayaran</h1>
      <p className="hint" style={{ marginTop: 0 }}>
        Semua transaksi langganan dari seluruh perusahaan (Midtrans).
      </p>
      {gagal && <div className="error">{gagal}</div>}

      <div
        style={{
          display: "grid",
          gap: 12,
          gridTemplateColumns: "repeat(auto-fit, minmax(180px, 1fr))",
          marginBottom: 16,
        }}
      >
        {kartu.map((k) => (
          <div key={k.label} className="card" style={{ textAlign: "center" }}>
            <div style={{ fontSize: 22, fontWeight: 700 }}>{k.nilai}</div>
            <div className="hint" style={{ margin: 0 }}>{k.label}</div>
          </div>
        ))}
      </div>

      <div className="toolbar">
        <div className="field">
          <label htmlFor="fstatus">Status pembayaran</label>
          <select
            id="fstatus"
            value={status}
            onChange={(e) => {
              setStatus(e.target.value);
              setHalaman(1);
            }}
          >
            <option value="">Semua status</option>
            <option value="menunggu">Menunggu Pembayaran</option>
            <option value="lunas">Lunas</option>
            <option value="gagal">Gagal</option>
            <option value="kedaluwarsa">Kedaluwarsa</option>
          </select>
        </div>
      </div>

      <div className="card">
        <div className="table-wrap">
          <table className="table">
            <thead>
              <tr>
                <th>Dibuat</th>
                <th>Perusahaan</th>
                <th>Paket</th>
                <th>Order ID</th>
                <th>Jumlah</th>
                <th>Status</th>
                <th>Dibayar</th>
              </tr>
            </thead>
            <tbody>
              {daftar.map((p) => (
                <tr key={p.id}>
                  <td>{p.dibuat_pada ? p.dibuat_pada.slice(0, 10) : "—"}</td>
                  <td>{p.perusahaan.nama}</td>
                  <td>{p.nama_paket ?? "—"}</td>
                  <td style={{ fontSize: 12 }}>{p.order_id}</td>
                  <td>{rp(p.jumlah)}</td>
                  <td>
                    <span style={{ ...gayaLencana, ...gayaStatusBayar(p.status) }}>
                      {LABEL_STATUS_BAYAR[p.status] ?? p.status}
                    </span>
                  </td>
                  <td>{p.paid_at ? p.paid_at.slice(0, 10) : "—"}</td>
                </tr>
              ))}
              {daftar.length === 0 && (
                <tr>
                  <td colSpan={7} className="hint" style={{ textAlign: "center" }}>
                    Belum ada pembayaran yang cocok.
                  </td>
                </tr>
              )}
            </tbody>
          </table>
        </div>
        <div
          style={{
            display: "flex",
            gap: 8,
            alignItems: "center",
            justifyContent: "flex-end",
            marginTop: 10,
          }}
        >
          <span className="hint" style={{ margin: 0 }}>
            Halaman {halaman} dari {totalHalaman} • {total} transaksi
          </span>
          <button
            className="btn ghost small"
            disabled={halaman <= 1}
            onClick={() => setHalaman((h) => h - 1)}
          >
            ← Sebelumnya
          </button>
          <button
            className="btn ghost small"
            disabled={halaman >= totalHalaman}
            onClick={() => setHalaman((h) => h + 1)}
          >
            Berikutnya →
          </button>
        </div>
      </div>
    </div>
  );
}
