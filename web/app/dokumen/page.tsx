// Dokumen (M4) — daftar dokumen resmi yang sudah diterbitkan sistem
// (BAST, Berita Acara Mutasi, Berita Acara Penghapusan, Berita Acara
// Opname) + pintu masuk cetak laporan. Daftar disusun backend dari
// tabel pemilik dokumen masing-masing, bukan tabel terpisah.
"use client";

import { useCallback, useEffect, useState } from "react";
import AppShell from "@/components/AppShell";
import { BarisMemuat, Pager } from "@/components/Pager";
import { apiM4, bukaCetak, type DocEntry } from "@/lib/api";
import { useAuthStore } from "@/store/auth";

const PER_HALAMAN = 25;

export default function DokumenPage() {
  const { token } = useAuthStore();
  const [docs, setDocs] = useState<DocEntry[]>([]);
  const [jenis, setJenis] = useState("");
  const [halaman, setHalaman] = useState(1);
  const [memuat, setMemuat] = useState(true);
  const [error, setError] = useState<string | null>(null);

  const load = useCallback(() => {
    if (!token) return;
    setMemuat(true);
    apiM4.documents(token).then(setDocs).catch((e: Error) => setError(e.message)).finally(() => setMemuat(false));
  }, [token]);
  useEffect(load, [load]);

  const jenisList = Array.from(new Set(docs.map((d) => d.jenis)));
  const tampil = jenis ? docs.filter((d) => d.jenis === jenis) : docs;
  // Pagination SISI KLIEN dengan komponen Pager yang sama: daftar
  // dokumen adalah agregat lintas tabel yang disusun server per
  // permintaan (bukan satu tabel), jadi yang dicegah di sini
  // adalah render DOM utuh — datanya sendiri sudah terbatas pada
  // dokumen yang benar-benar terbit.
  const tampilHalaman = tampil.slice((halaman - 1) * PER_HALAMAN, halaman * PER_HALAMAN);

  return (
    <AppShell>
      <h1>Dokumen</h1>
      <p className="page-sub">Seluruh berita acara & dokumen resmi yang diterbitkan sistem, beserta tautan cetaknya.</p>
      {error && <div className="error">{error}</div>}

      <div style={{ display: "flex", gap: 8, flexWrap: "wrap", marginBottom: 14 }}>
        <button className={jenis === "" ? "btn" : "btn ghost"} onClick={() => { setJenis(""); setHalaman(1); }}>Semua</button>
        {jenisList.map((j) => (
          <button key={j} className={jenis === j ? "btn" : "btn ghost"} onClick={() => { setJenis(j); setHalaman(1); }}>{j}</button>
        ))}
      </div>

      <div className="card">
        <div className="table-wrap"><table>
          <thead><tr><th>Jenis</th><th className="kol-kode">Nomor</th><th>Judul</th><th>Tanggal</th><th>Cetak</th></tr></thead>
          <tbody>
            {memuat && <BarisMemuat colSpan={5} />}
            {!memuat && tampilHalaman.map((d, i) => (
              <tr key={`${d.jenis}-${d.nomor}-${i}`}>
                <td><span className="badge">{d.jenis}</span></td>
                <td className="kol-kode">{d.nomor}</td>
                <td>{d.judul}</td>
                <td style={{ whiteSpace: "nowrap" }}>{d.tanggal || "—"}</td>
                <td>
                  <button className="btn ghost small" onClick={() => token && bukaCetak(token, d.tautan_cetak).catch((e: Error) => setError(e.message))}>
                    Cetak / PDF
                  </button>
                </td>
              </tr>
            ))}
            {!memuat && tampil.length === 0 && <tr><td colSpan={5} className="hint">Belum ada dokumen terbit untuk filter ini.</td></tr>}
          </tbody>
        </table></div>
        <Pager halaman={halaman} perHalaman={PER_HALAMAN} total={tampil.length} satuan="dokumen" onUbah={setHalaman} />
      </div>
    </AppShell>
  );
}
