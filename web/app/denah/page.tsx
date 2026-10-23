// Denah & Ruangan (M4) — visual denah dari data lokasi nyata:
// gedung → lantai → ruangan (+ jumlah barang per ruangan), dan gudang
// beserta zona/rak & kapasitasnya. Klik ruangan membuka Data
// Inventaris yang terfilter lokasi itu.
"use client";

import Link from "next/link";
import { useCallback, useEffect, useState } from "react";
import AppShell from "@/components/AppShell";
import { apiM4, type Floorplan } from "@/lib/api";
import { useAuthStore } from "@/store/auth";

export default function DenahPage() {
  const { token } = useAuthStore();
  const [data, setData] = useState<Floorplan | null>(null);
  const [error, setError] = useState<string | null>(null);

  const load = useCallback(() => {
    if (!token) return;
    apiM4.floorplan(token).then(setData).catch((e: Error) => setError(e.message));
  }, [token]);
  useEffect(load, [load]);

  return (
    <AppShell>
      <h1>Denah & Ruangan</h1>
      <p className="page-sub">Susunan gedung, lantai, dan ruangan beserta isi barangnya — dihitung langsung dari data inventaris. Klik ruangan untuk melihat barang di dalamnya.</p>
      {error && <div className="error">{error}</div>}

      {(data?.lantai || []).map((f) => (
        <div className="card" key={f.lantai_id} style={{ marginBottom: 14 }}>
          <h3 style={{ marginTop: 0 }}>{f.gedung} — {f.lantai}</h3>
          <div style={{ display: "grid", gridTemplateColumns: "repeat(auto-fill,minmax(180px,1fr))", gap: 10 }}>
            {f.ruangan.map((r) => (
              <Link
                key={r.id}
                href={`/inventaris?lokasi=${encodeURIComponent(r.kode)}`}
                style={{
                  border: "1px solid var(--line, #e5e0d8)", borderRadius: 10, padding: "12px 14px",
                  textDecoration: "none", color: "inherit", background: "var(--surface-2, #faf7f2)",
                }}
              >
                <b>{r.nama}</b>
                <div className="hint">{r.kode}</div>
                <div style={{ fontSize: 22, fontWeight: 700, margin: "6px 0 2px" }}>{r.jumlah_barang ?? 0}</div>
                <div className="hint">barang · PJ: {r.penanggung_jawab || "—"}</div>
              </Link>
            ))}
          </div>
        </div>
      ))}

      <div className="card">
        <h3 style={{ marginTop: 0 }}>Gudang & Zona / Rak</h3>
        <div style={{ display: "grid", gridTemplateColumns: "repeat(auto-fill,minmax(260px,1fr))", gap: 12 }}>
          {(data?.gudang || []).map((g) => (
            <div key={g.id} style={{ border: "1px solid var(--line, #e5e0d8)", borderRadius: 10, padding: "12px 14px" }}>
              <Link href={`/inventaris?lokasi=${encodeURIComponent(g.kode)}`} style={{ color: "inherit", textDecoration: "none" }}>
                <b>{g.nama}</b>
              </Link>
              <div className="hint">{g.alamat} · {g.jumlah_barang ?? 0} barang tercatat · PJ: {g.penanggung_jawab || "—"}</div>
              <div style={{ marginTop: 8, display: "grid", gap: 4 }}>
                {(g.zona || []).map((z) => (
                  <div key={z.id} className="hint" style={{ display: "flex", justifyContent: "space-between" }}>
                    <span>{z.nama}</span><span>kapasitas {z.kapasitas}</span>
                  </div>
                ))}
                {(g.zona || []).length === 0 && <div className="hint">Belum ada zona/rak — tambahkan di Data Master.</div>}
              </div>
            </div>
          ))}
        </div>
      </div>
    </AppShell>
  );
}
