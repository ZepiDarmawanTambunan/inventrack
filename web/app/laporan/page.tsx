// Laporan (M4) — laporan resmi yang dihitung dari data saat diminta:
// KIB (Kartu Inventaris Barang), DBR (Daftar Barang Ruangan), Rekap
// Semesteran, dan Rincian Penyusutan garis lurus. Semua punya tampilan
// cetak HTML bersih lewat endpoint /print backend.
"use client";

import { useCallback, useEffect, useState } from "react";
import AppShell from "@/components/AppShell";
import { apiM4, bukaCetak, rp, type DBRRoom, type DepreciationRow, type KIBReport, type SemesterReport } from "@/lib/api";
import { useAuthStore } from "@/store/auth";

type Tab = "kib" | "dbr" | "semester" | "penyusutan";

export default function LaporanPage() {
  const { token } = useAuthStore();
  const [tab, setTab] = useState<Tab>("kib");
  const [kib, setKib] = useState<KIBReport | null>(null);
  const [dbr, setDbr] = useState<DBRRoom[]>([]);
  const [sem, setSem] = useState<SemesterReport | null>(null);
  const [susut, setSusut] = useState<DepreciationRow[]>([]);
  const [kategori, setKategori] = useState("");
  const [tahun, setTahun] = useState(new Date().getFullYear());
  const [semester, setSemester] = useState(new Date().getMonth() < 6 ? 1 : 2);
  const [error, setError] = useState<string | null>(null);

  const load = useCallback(() => {
    if (!token) return;
    setError(null);
    if (tab === "kib") apiM4.kib(token, kategori).then(setKib).catch((e: Error) => setError(e.message));
    if (tab === "dbr") apiM4.dbr(token).then(setDbr).catch((e: Error) => setError(e.message));
    if (tab === "semester") apiM4.semester(token, tahun, semester).then(setSem).catch((e: Error) => setError(e.message));
    if (tab === "penyusutan") apiM4.penyusutan(token).then(setSusut).catch((e: Error) => setError(e.message));
  }, [token, tab, kategori, tahun, semester]);
  useEffect(load, [load]);

  const printPath = {
    kib: `/reports/kib/print${kategori ? `?kategori=${encodeURIComponent(kategori)}` : ""}`,
    dbr: "/reports/dbr/print",
    semester: `/reports/semester/print?tahun=${tahun}&semester=${semester}`,
    penyusutan: "/reports/penyusutan/print",
  }[tab];

  return (
    <AppShell>
      <div style={{ display: "flex", justifyContent: "space-between", alignItems: "start", flexWrap: "wrap", gap: 10 }}>
        <div>
          <h1>Laporan</h1>
          <p className="page-sub">Semua angka dihitung dari data inventaris saat laporan dibuka — tidak ada angka simpanan.</p>
        </div>
        <button className="btn" onClick={() => token && bukaCetak(token, printPath).catch((e: Error) => setError(e.message))}>Cetak / Simpan PDF</button>
      </div>
      {error && <div className="error">{error}</div>}

      <div style={{ display: "flex", gap: 8, flexWrap: "wrap", marginBottom: 14 }}>
        {([["kib", "KIB"], ["dbr", "DBR"], ["semester", "Semesteran"], ["penyusutan", "Penyusutan"]] as [Tab, string][]).map(([t, label]) => (
          <button key={t} className={tab === t ? "btn" : "btn ghost"} onClick={() => setTab(t)}>{label}</button>
        ))}
      </div>

      {tab === "kib" && (
        <div className="card">
          <div className="toolbar">
            <div className="field"><label htmlFor="lap-kat">Kategori</label>
              <select id="lap-kat" value={kategori} onChange={(e) => setKategori(e.target.value)}>
                <option value="">Semua kategori</option>
                {["Elektronik & IT", "Furnitur", "Kendaraan", "Mesin & Perkakas", "ATK & Habis Pakai"].map((k) => <option key={k} value={k}>{k}</option>)}
              </select></div>
          </div>
          <div className="table-wrap"><table>
            <thead><tr><th>Kode</th><th>Nama</th><th>Kategori</th><th>Merk</th><th>Tahun</th><th>Sumber</th><th>Nilai Perolehan</th><th>Nilai Buku</th><th>Kondisi</th><th>Lokasi</th></tr></thead>
            <tbody>
              {(kib?.baris || []).map((i) => (
                <tr key={i.id}>
                  <td style={{ fontFamily: "monospace", fontSize: 12.5 }}>{i.kode}</td>
                  <td>{i.nama}</td><td>{i.kategori}</td><td>{i.merk}</td><td>{i.tahun_perolehan}</td><td>{i.sumber_perolehan}</td>
                  <td>{rp(i.nilai_perolehan)}</td><td>{rp(i.nilai_buku)}</td><td>{i.kondisi}</td><td>{i.lokasi}</td>
                </tr>
              ))}
            </tbody>
            <tfoot><tr>
              <td colSpan={6}><b>Total {kib?.jumlah_barang ?? 0} barang</b></td>
              <td><b>{rp(kib?.total_nilai_perolehan ?? 0)}</b></td>
              <td><b>{rp(kib?.total_nilai_buku ?? 0)}</b></td><td colSpan={2}></td>
            </tr></tfoot>
          </table></div>
        </div>
      )}

      {tab === "dbr" && (
        <div style={{ display: "grid", gap: 14 }}>
          {dbr.map((room) => (
            <div className="card" key={room.lokasi.kode}>
              <h3 style={{ marginTop: 0 }}>{room.lokasi.nama} <span className="hint">· {room.lokasi.detail} · {room.lokasi.unit_kerja}</span></h3>
              <p className="hint" style={{ marginTop: 0 }}>Penanggung Jawab: <b>{room.penanggung_jawab || "—"}</b> · {room.jumlah_barang} barang</p>
              <div className="table-wrap"><table>
                <thead><tr><th>Kode</th><th>Nama</th><th>Kategori</th><th>Kondisi</th><th>Status</th></tr></thead>
                <tbody>
                  {room.barang.map((i) => (
                    <tr key={i.id}><td style={{ fontFamily: "monospace", fontSize: 12.5 }}>{i.kode}</td><td>{i.nama}</td><td>{i.kategori}</td><td>{i.kondisi}</td><td>{i.status}</td></tr>
                  ))}
                  {room.barang.length === 0 && <tr><td colSpan={5} className="hint">Tidak ada barang tercatat di lokasi ini.</td></tr>}
                </tbody>
              </table></div>
            </div>
          ))}
        </div>
      )}

      {tab === "semester" && (
        <div className="card">
          <div className="toolbar">
            <div className="field"><label htmlFor="sem-th">Tahun</label>
              <input id="sem-th" type="number" value={tahun} onChange={(e) => setTahun(Number(e.target.value))} style={{ width: 110 }} /></div>
            <div className="field"><label htmlFor="sem-s">Semester</label>
              <select id="sem-s" value={semester} onChange={(e) => setSemester(Number(e.target.value))}>
                <option value={1}>Semester 1 (Jan–Jun)</option>
                <option value={2}>Semester 2 (Jul–Des)</option>
              </select></div>
          </div>
          {sem && (
            <>
              <p className="hint">{sem.periode} · Total aset aktif {sem.total_aset_aktif} · Total nilai buku {rp(sem.total_nilai_buku)}</p>
              <div className="table-wrap"><table>
                <thead><tr><th>Kategori</th><th>Jumlah</th><th>Nilai Perolehan</th><th>Nilai Buku</th></tr></thead>
                <tbody>
                  {sem.per_kategori.map((c) => (
                    <tr key={c.kategori}><td>{c.kategori}</td><td>{c.jumlah}</td><td>{rp(c.nilai_perolehan)}</td><td>{rp(c.nilai_buku)}</td></tr>
                  ))}
                </tbody>
              </table></div>
              <div className="table-wrap" style={{ marginTop: 12 }}><table>
                <thead><tr><th>Gerak Periode</th><th>Jumlah</th></tr></thead>
                <tbody>
                  <tr><td>Penerimaan (GR)</td><td>{sem.penerimaan_jumlah} berkas · {sem.penerimaan_total_unit} unit diterima baik</td></tr>
                  <tr><td>Mutasi dieksekusi</td><td>{sem.mutasi_batch_jumlah} batch · {sem.mutasi_barang_jumlah} barang</td></tr>
                  <tr><td>Penghapusan (BA terbit)</td><td>{sem.penghapusan_jumlah} aset · nilai buku {rp(sem.penghapusan_nilai_buku)}</td></tr>
                  <tr><td>Peminjaman baru</td><td>{sem.peminjaman_jumlah} pengajuan</td></tr>
                  <tr><td>Kondisi aset</td><td>{Object.entries(sem.per_kondisi).map(([k, v]) => `${k}: ${v}`).join(" · ")}</td></tr>
                </tbody>
              </table></div>
            </>
          )}
        </div>
      )}

      {tab === "penyusutan" && (
        <div className="card">
          <p className="hint" style={{ marginTop: 0 }}>Metode garis lurus: penyusutan per tahun = nilai perolehan ÷ umur ekonomis (dibulatkan); nilai buku tidak pernah di bawah nol.</p>
          <div className="table-wrap"><table>
            <thead><tr><th>Kode</th><th>Nama</th><th>Tahun</th><th>Perolehan</th><th>Umur</th><th>Per Tahun</th><th>Pakai</th><th>Akumulasi</th><th>Nilai Buku</th><th>Sisa Umur</th></tr></thead>
            <tbody>
              {susut.map((r) => (
                <tr key={r.item_id}>
                  <td style={{ fontFamily: "monospace", fontSize: 12.5 }}>{r.kode_barang}</td>
                  <td>{r.nama_barang}</td><td>{r.tahun_perolehan}</td><td>{rp(r.nilai_perolehan)}</td>
                  <td>{r.umur_ekonomis_tahun} th</td><td>{rp(r.penyusutan_per_tahun)}</td><td>{r.tahun_pakai} th</td>
                  <td>{rp(r.akumulasi_penyusutan)}</td><td>{rp(r.nilai_buku)}</td><td>{r.sisa_umur_tahun} th</td>
                </tr>
              ))}
            </tbody>
            <tfoot><tr>
              <td colSpan={3}><b>Total</b></td>
              <td><b>{rp(susut.reduce((a, r) => a + r.nilai_perolehan, 0))}</b></td><td colSpan={3}></td>
              <td><b>{rp(susut.reduce((a, r) => a + r.akumulasi_penyusutan, 0))}</b></td>
              <td><b>{rp(susut.reduce((a, r) => a + r.nilai_buku, 0))}</b></td><td></td>
            </tr></tfoot>
          </table></div>
        </div>
      )}
    </AppShell>
  );
}
