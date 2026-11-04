// Dashboard — semua angka diambil dari GET /api/v1/dashboard (dihitung backend
// dari data inventaris, bukan angka statis di frontend).
"use client";

import { useEffect, useState } from "react";
import AppShell from "@/components/AppShell";
import { api, rp, type DashboardData } from "@/lib/api";
import { useAuthStore } from "@/store/auth";

export default function DashboardPage() {
  const token = useAuthStore((s) => s.token);
  const [data, setData] = useState<DashboardData | null>(null);
  const [error, setError] = useState<string | null>(null);

  useEffect(() => {
    if (!token) return;
    api.dashboard(token).then(setData).catch((e: Error) => setError(e.message));
  }, [token]);

  return (
    <AppShell>
      <h1>Dashboard</h1>
      <p className="page-sub">Ringkasan aset — dihitung langsung dari data inventaris.</p>
      {error && <div className="error">{error}</div>}
      {!data && !error && <p className="hint">Memuat data…</p>}
      {data && (
        <>
          <div className="grid stats" style={{ marginBottom: 14 }}>
            <div className="card stat"><small>TOTAL ASET</small><b>{data.total_aset}</b><span className="hint">di {data.total_lokasi} lokasi</span></div>
            <div className="card stat"><small>NILAI PEROLEHAN</small><b>{rp(data.total_nilai_perolehan)}</b><span className="hint">harga beli seluruh aset</span></div>
            <div className="card stat"><small>NILAI BUKU</small><b>{rp(data.total_nilai_buku)}</b><span className="hint">setelah penyusutan garis lurus</span></div>
            <div className="card stat"><small>PERLU PERHATIAN</small><b>{data.perlu_perhatian_jumlah}</b><span className="hint">rusak / perbaikan / menunggu label</span></div>
          </div>
          <div className="grid" style={{ gridTemplateColumns: "repeat(auto-fit, minmax(300px, 1fr))" }}>
            <div className="card">
              <h3 style={{ marginTop: 0 }}>Aset per Kategori</h3>
              <div className="table-wrap">
              <table>
                <thead><tr><th>Kategori</th><th>Jumlah</th><th>Nilai Buku</th></tr></thead>
                <tbody>
                  {data.per_kategori.map((k) => (
                    <tr key={k.kategori}><td>{k.kategori}</td><td>{k.jumlah}</td><td>{rp(k.nilai_buku)}</td></tr>
                  ))}
                </tbody>
              </table>
              </div>
              <p className="hint">Akumulasi penyusutan: {rp(data.akumulasi_penyusutan)}</p>
            </div>
            <div className="card">
              <h3 style={{ marginTop: 0 }}>Perlu Perhatian</h3>
              {data.perlu_perhatian.length === 0 && <p className="hint">Tidak ada aset yang perlu perhatian.</p>}
              {data.perlu_perhatian.map((i) => (
                <p key={i.id} style={{ margin: "8px 0" }}>
                  <b>{i.nama}</b> <span className="badge">{i.status}</span>{" "}
                  <span className="badge plain">{i.kondisi}</span>
                  <br /><span className="hint">{i.kode} · {i.lokasi}</span>
                </p>
              ))}
              {data.stok_menipis.length > 0 && (
                <>
                  <h4>Stok Habis Pakai Menipis</h4>
                  {data.stok_menipis.map((s) => (
                    <p key={s.kode} style={{ margin: "6px 0" }}>
                      {s.nama} — sisa {s.jumlah} {s.satuan} (minimum {s.minimum}) · {s.gudang}
                    </p>
                  ))}
                </>
              )}
            </div>
          </div>
        </>
      )}
    </AppShell>
  );
}
