// Daftar perusahaan panel Master (SaaS Fase 3): pencarian (nama
// perusahaan / nama / email owner), chip saring status efektif,
// paginasi, dan klik baris menuju halaman detail perusahaan.
"use client";

import { useRouter } from "next/navigation";
import { useCallback, useEffect, useState } from "react";
import { apiMaster, type PerusahaanMaster } from "@/lib/api";
import { useDebounce } from "@/lib/useDebounce";
import {
  LABEL_STATUS_LANGGANAN,
  gayaLencana,
  gayaStatusLangganan,
} from "@/lib/platform";
import { useAuthStore } from "@/store/auth";

const CHIP: { kunci: string; label: string }[] = [
  { kunci: "", label: "Semua" },
  { kunci: "trial", label: "Trial" },
  { kunci: "aktif", label: "Aktif" },
  { kunci: "kedaluwarsa", label: "Kedaluwarsa" },
  { kunci: "suspend", label: "Ditangguhkan" },
];

const PER_HALAMAN = 20;

export default function PlatformPerusahaanPage() {
  const router = useRouter();
  const { token } = useAuthStore();
  const [daftar, setDaftar] = useState<PerusahaanMaster[]>([]);
  const [total, setTotal] = useState(0);
  const [halaman, setHalaman] = useState(1);
  const [q, setQ] = useState("");
  const [status, setStatus] = useState("");
  const [gagal, setGagal] = useState<string | null>(null);
  const [memuat, setMemuat] = useState(true);

  // Pencarian ditunda 300 ms — sebelumnya satu request per ketikan.
  const qStabil = useDebounce(q);
  const muat = useCallback(() => {
    if (!token) return;
    setMemuat(true);
    apiMaster
      .daftarPerusahaan(token, {
        q: qStabil || undefined,
        status: status || undefined,
        halaman,
      })
      .then((v) => {
        setDaftar(v.daftar);
        setTotal(v.total);
        setGagal(null);
      })
      .catch((e) =>
        setGagal(e instanceof Error ? e.message : "Gagal memuat perusahaan")
      )
      .finally(() => setMemuat(false));
  }, [token, qStabil, status, halaman]);

  useEffect(() => {
    muat();
  }, [muat]);

  const totalHalaman = Math.max(1, Math.ceil(total / PER_HALAMAN));

  return (
    <div>
      <h1 style={{ fontSize: 22, margin: "0 0 4px" }}>Perusahaan</h1>
      <p className="hint" style={{ marginTop: 0 }}>
        {total} perusahaan terdaftar. Klik baris untuk melihat detail,
        akun, riwayat langganan & pembayaran, serta tindakan Master.
      </p>
      {gagal && <div className="error">{gagal}</div>}

      <div className="toolbar">
        <div className="field">
          <label htmlFor="q">Pencarian</label>
          <input
            id="q"
            type="text"
            placeholder="Nama perusahaan, nama atau email owner…"
            value={q}
            onChange={(e) => {
              setQ(e.target.value);
              setHalaman(1);
            }}
          />
        </div>
      </div>

      <div style={{ display: "flex", gap: 6, flexWrap: "wrap", marginBottom: 12 }}>
        {CHIP.map((c) => (
          <button
            key={c.kunci || "semua"}
            className={status === c.kunci ? "btn small" : "btn ghost small"}
            onClick={() => {
              setStatus(c.kunci);
              setHalaman(1);
            }}
          >
            {c.label}
          </button>
        ))}
      </div>

      <div className="card">
        <div className="table-wrap">
          <table className="table">
            <thead>
              <tr>
                <th>Perusahaan</th>
                <th>Owner</th>
                <th>Akun</th>
                <th>Barang</th>
                <th>Langganan</th>
                <th>Berakhir</th>
                <th>Terdaftar</th>
              </tr>
            </thead>
            <tbody>
              {daftar.map((p) => (
                <tr
                  key={p.id}
                  onClick={() => router.push(`/platform/perusahaan/${p.id}`)}
                  style={{ cursor: "pointer" }}
                >
                  <td>
                    <b>{p.nama}</b>
                  </td>
                  <td>
                    {p.owner?.nama ?? "—"}
                    {p.owner_email && (
                      <div className="hint" style={{ margin: 0 }}>{p.owner_email}</div>
                    )}
                  </td>
                  <td>{p.jml_akun}</td>
                  <td>{p.jml_barang}</td>
                  <td>
                    <span
                      style={{
                        ...gayaLencana,
                        ...gayaStatusLangganan(p.langganan.status_efektif),
                      }}
                    >
                      {LABEL_STATUS_LANGGANAN[p.langganan.status_efektif] ??
                        p.langganan.status_efektif}
                    </span>
                  </td>
                  <td>
                    {p.langganan.berakhir
                      ? `${p.langganan.berakhir.slice(0, 10)} (${p.langganan.sisa_hari} hari)`
                      : "—"}
                  </td>
                  <td>{p.dibuat_pada.slice(0, 10)}</td>
                </tr>
              ))}
              {daftar.length === 0 && (
                <tr>
                  <td colSpan={7} className="hint" style={{ textAlign: "center" }}>
                    {memuat ? "Memuat…" : "Tidak ada perusahaan yang cocok."}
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
            Halaman {halaman} dari {totalHalaman}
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
