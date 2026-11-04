// Antrean Tiket Pengaduan (SaaS Fase 4, panel Master): semua
// tiket dari seluruh perusahaan — kartu hitungan per status,
// saringan status/prioritas/pencarian, tabel berpaginasi.
// Membuka satu tiket menuju halaman pengerjaan (balas + kemajuan).
"use client";

import Link from "next/link";
import { useCallback, useEffect, useState } from "react";
import {
  BilahProgres,
  ChipStatusTiket,
  LencanaPrioritas,
  PRIORITAS_TIKET,
  STATUS_TIKET_SEMUA,
  labelStatusTiket,
  waktuTiket,
} from "@/components/tiket-ui";
import { apiMaster, type DaftarTiket } from "@/lib/api";
import { useDebounce } from "@/lib/useDebounce";
import { useAuthStore } from "@/store/auth";

export default function PlatformTiketPage() {
  const { token } = useAuthStore();
  const [data, setData] = useState<DaftarTiket | null>(null);
  const [q, setQ] = useState("");
  const [status, setStatus] = useState("");
  const [prioritas, setPrioritas] = useState("");
  const [halaman, setHalaman] = useState(1);
  const [gagal, setGagal] = useState<string | null>(null);

  // Pencarian ditunda 300 ms — sebelumnya satu request per ketikan.
  const qStabil = useDebounce(q);
  const muat = useCallback(() => {
    if (!token) return;
    apiMaster
      .daftarTiket(token, {
        q: qStabil || undefined,
        status: status || undefined,
        prioritas: prioritas || undefined,
        halaman,
      })
      .then(setData)
      .catch((e) =>
        setGagal(e instanceof Error ? e.message : "Gagal memuat tiket")
      );
  }, [token, qStabil, status, prioritas, halaman]);

  useEffect(() => {
    muat();
  }, [muat]);

  const totalHalaman = data ? Math.max(1, Math.ceil(data.total / data.per_halaman)) : 1;
  const hitungan = data?.hitungan ?? {};

  return (
    <div>
      <h1 style={{ fontSize: 22, margin: "0 0 4px" }}>Tiket Pengaduan</h1>
      <p className="hint" style={{ marginTop: 0 }}>
        Pengaduan dari perusahaan pengguna platform. Buka tiket untuk
        membalas dan memperbarui kemajuan pengerjaannya.
      </p>
      {gagal && <div className="error">{gagal}</div>}

      <div
        style={{
          display: "grid",
          gridTemplateColumns: "repeat(auto-fit, minmax(130px, 1fr))",
          gap: 10,
          margin: "14px 0",
        }}
      >
        {STATUS_TIKET_SEMUA.map((s) => (
          <button
            key={s}
            className="card"
            style={{
              textAlign: "left",
              cursor: "pointer",
              borderColor: status === s ? "#2563eb" : undefined,
            }}
            onClick={() => {
              setStatus(status === s ? "" : s);
              setHalaman(1);
            }}
          >
            <div style={{ fontSize: 24, fontWeight: 700 }}>{hitungan[s] ?? 0}</div>
            <ChipStatusTiket status={s} />
          </button>
        ))}
      </div>

      <div style={{ display: "flex", gap: 8, flexWrap: "wrap", marginBottom: 12 }}>
        <input
          style={{ flex: "1 1 220px" }}
          placeholder="Cari judul tiket / nama perusahaan…"
          value={q}
          onChange={(e) => {
            setQ(e.target.value);
            setHalaman(1);
          }}
        />
        <select
          value={status}
          onChange={(e) => {
            setStatus(e.target.value);
            setHalaman(1);
          }}
        >
          <option value="">Semua status</option>
          {STATUS_TIKET_SEMUA.map((s) => (
            <option key={s} value={s}>
              {labelStatusTiket(s)}
            </option>
          ))}
        </select>
        <select
          value={prioritas}
          onChange={(e) => {
            setPrioritas(e.target.value);
            setHalaman(1);
          }}
        >
          <option value="">Semua prioritas</option>
          {PRIORITAS_TIKET.map((p) => (
            <option key={p} value={p}>
              {p}
            </option>
          ))}
        </select>
      </div>

      <div className="card" style={{ padding: 0, overflow: "hidden" }}>
        {/* Bungkus .table-wrap (ronde UX 2026-11-04): tabel 7 kolom
            ini sebelumnya terpotong overflow:hidden kartu di HP —
            audit responsif menemukannya sebagai satu-satunya
            tabel liar di 390px. Kini bisa digeser horizontal. */}
        <div className="table-wrap">
        <table className="table">
          <thead>
            <tr>
              <th>Tiket</th>
              <th>Perusahaan</th>
              <th>Kategori</th>
              <th>Prioritas</th>
              <th>Status</th>
              <th>Progres</th>
              <th>Diperbarui</th>
            </tr>
          </thead>
          <tbody>
            {(data?.daftar ?? []).map((t) => (
              <tr key={t.id}>
                <td>
                  <Link href={`/platform/tiket/${t.id}`}>
                    <b>#{t.id}</b> {t.judul}
                  </Link>
                  <br />
                  <small className="hint">
                    oleh {t.nama_pembuat ?? "—"} • {waktuTiket(t.dibuat_pada)}
                  </small>
                </td>
                <td>{t.nama_perusahaan ?? "—"}</td>
                <td>{t.kategori}</td>
                <td>
                  <LencanaPrioritas prioritas={t.prioritas} />
                </td>
                <td>
                  <ChipStatusTiket status={t.status} />
                </td>
                <td>
                  <BilahProgres progres={t.progres} />
                </td>
                <td style={{ whiteSpace: "nowrap" }}>{waktuTiket(t.diperbarui_pada)}</td>
              </tr>
            ))}
            {data && data.daftar.length === 0 && (
              <tr>
                <td colSpan={7} style={{ textAlign: "center", padding: 24 }}>
                  Tidak ada tiket yang cocok dengan saringan ini.
                </td>
              </tr>
            )}
            {!data && (
              <tr>
                <td colSpan={7} style={{ textAlign: "center", padding: 24 }}>
                  Memuat…
                </td>
              </tr>
            )}
          </tbody>
        </table>
        </div>
      </div>

      {data && data.total > data.per_halaman && (
        <div style={{ display: "flex", gap: 8, alignItems: "center", marginTop: 12 }}>
          <button
            className="btn ghost small"
            disabled={halaman <= 1}
            onClick={() => setHalaman((h) => h - 1)}
          >
            ← Sebelumnya
          </button>
          <small>
            Halaman {halaman} dari {totalHalaman} • {data.total} tiket
          </small>
          <button
            className="btn ghost small"
            disabled={halaman >= totalHalaman}
            onClick={() => setHalaman((h) => h + 1)}
          >
            Berikutnya →
          </button>
        </div>
      )}
    </div>
  );
}
