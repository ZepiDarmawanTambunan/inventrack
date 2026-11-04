// Peminjaman & Pengembalian (M2) — ajukan → setujui (Pimpinan, fondasi
// persetujuan M3) → keluar dengan foto wajib (BAST peminjaman terbit,
// status barang Dipinjam) → kembali dengan foto masuk wajib; detail
// menampilkan perbandingan foto keluar vs masuk (sebelum vs sesudah).
"use client";

import { useCallback, useEffect, useState } from "react";
import AppShell from "@/components/AppShell";
import { useHak } from "@/lib/hak";
import EvidenceUpload from "@/components/EvidenceUpload";
import { BarisMemuat, Pager } from "@/components/Pager";
import { api, type Evidence, type Halaman, type Item, type Loan } from "@/lib/api";
import { useAuthStore } from "@/store/auth";


export default function PeminjamanPage() {
  const { token, user } = useAuthStore();
  const [data, setData] = useState<Halaman<Loan> | null>(null);
  const [halaman, setHalaman] = useState(1);
  const [memuat, setMemuat] = useState(true);
  const [items, setItems] = useState<Item[]>([]);
  const [detail, setDetail] = useState<{ peminjaman: Loan; foto_keluar?: Evidence; foto_masuk?: Evidence } | null>(null);
  const [error, setError] = useState<string | null>(null);
  const [notice, setNotice] = useState<string | null>(null);
  const [showForm, setShowForm] = useState(false);
  const { boleh } = useHak();
  const bolehKeluar = boleh("loans.checkout");
  const bolehKembali = boleh("loans.return");
  const bolehSetuju = boleh("loans.approve");

  const load = useCallback(() => {
    if (!token) return;
    setMemuat(true);
    api.loansHalaman(token, halaman).then(setData).catch((e: Error) => setError(e.message)).finally(() => setMemuat(false));
    api.items(token).then(setItems).catch((e: Error) => setError(e.message));
  }, [token, halaman]);
  useEffect(load, [load]);

  const [sibuk, setSibuk] = useState(false); // satu aksi jalan pada satu waktu (cegah klik ganda checkout/return)
  async function act(fn: () => Promise<Loan>, pesan: string) {
    if (sibuk) return;
    setSibuk(true);
    setError(null);
    try { const l = await fn(); setNotice(`${l.no_peminjaman}: ${pesan}`); load(); }
    catch (e) { setError(e instanceof Error ? e.message : "Aksi gagal"); }
    finally { setSibuk(false); }
  }

  return (
    <AppShell>
      <div style={{ display: "flex", justifyContent: "space-between", alignItems: "start", flexWrap: "wrap", gap: 10 }}>
        <div>
          <h1>Peminjaman & Pengembalian</h1>
          <p className="page-sub">Pinjam pakai sementara dengan persetujuan pimpinan dan bukti foto keluar–masuk.</p>
        </div>
        {boleh("loans.create") && (
          <button className="btn" onClick={() => setShowForm(true)}>+ Ajukan Peminjaman</button>
        )}
      </div>
      {error && <div className="error">{error}</div>}
      {notice && <div className="ok-note">{notice}</div>}

      <div className="card" style={{ marginBottom: 14 }}>
        <div className="table-wrap">
          <table>
            <thead><tr><th className="kol-kode">No</th><th>Barang</th><th>Peminjam</th><th>Kembali</th><th>Status</th><th>BAST</th><th>Aksi</th></tr></thead>
            <tbody>
              {memuat && <BarisMemuat colSpan={7} />}
              {!memuat && (data?.daftar ?? []).map((l) => {
                const item = items.find((i) => i.id === l.item_id);
                return (
                  <tr key={l.id}>
                    <td className="kol-kode">{l.no_peminjaman}</td>
                    <td>{l.kode_barang}</td><td>{l.peminjam}<br /><span className="hint">{l.unit_peminjam}</span></td>
                    <td>{l.tanggal_kembali}{l.hari_terlambat > 0 && <span className="badge" style={{ marginLeft: 6 }}>telat {l.hari_terlambat} hari</span>}</td>
                    <td><span className="badge">{l.status}</span></td>
                    <td>{l.no_bast || "—"}</td>
                    <td>
                      <div style={{ display: "flex", gap: 6, flexWrap: "wrap" }}>
                        <button className="btn ghost small" onClick={() => token && api.loanDetail(token, l.id).then(setDetail).catch((e: Error) => setError(e.message))}>Detail</button>
                        {l.status === "Menunggu Persetujuan" && bolehSetuju && token && (
                          <>
                            <button className="btn small" disabled={sibuk} onClick={() => act(() => api.approveLoan(token, l.id, true), "disetujui")}>Setujui</button>
                            <button className="btn ghost small" onClick={() => {
                              const alasan = window.prompt("Alasan penolakan (wajib diisi):", "") || "";
                              act(() => api.approveLoan(token, l.id, false, alasan), "ditolak");
                            }}>Tolak</button>
                          </>
                        )}
                        {l.status === "Disetujui" && bolehKeluar && token && item && (
                          <>
                            <span style={{ minWidth: 210 }}>
                              <EvidenceUpload token={token} refTipe="items" refId={item.kode} jenis="foto_keluar" kodeAset={item.kode} label="Foto keluar" wajib="wajib" />
                            </span>
                            <button className="btn small" disabled={sibuk} onClick={() => act(() => api.checkoutLoan(token, l.id), "barang keluar — BAST peminjaman terbit")}>{sibuk ? "Memproses…" : "Keluarkan Barang"}</button>
                          </>
                        )}
                        {l.status === "Dipinjam" && bolehKembali && token && item && (
                          <>
                            <span style={{ minWidth: 210 }}>
                              <EvidenceUpload token={token} refTipe="items" refId={item.kode} jenis="foto_masuk" kodeAset={item.kode} label="Foto masuk" wajib="wajib" />
                            </span>
                            <button className="btn small" disabled={sibuk} onClick={() => act(() => api.returnLoan(token, l.id), "pengembalian tercatat")}>{sibuk ? "Memproses…" : "Terima Pengembalian"}</button>
                          </>
                        )}
                      </div>
                    </td>
                  </tr>
                );
              })}
              {!memuat && (data?.total ?? 0) === 0 && <tr><td colSpan={7} className="hint">Belum ada peminjaman.</td></tr>}
            </tbody>
          </table>
        </div>
        {data && (
          <Pager halaman={halaman} perHalaman={data.per_halaman} total={data.total} satuan="peminjaman" onUbah={setHalaman} />
        )}
      </div>

      {detail && (
        <div className="card">
          <h3 style={{ marginTop: 0 }}>Detail {detail.peminjaman.no_peminjaman} — Sebelum vs Sesudah</h3>
          <div className="grid" style={{ gridTemplateColumns: "repeat(auto-fit,minmax(240px,1fr))" }}>
            <div>
              <b>Foto Keluar</b>
              {detail.foto_keluar ? (
                <p className="hint">{detail.foto_keluar.nama_berkas}<br />Watermark: {detail.foto_keluar.watermark}<br />Keluar: {detail.peminjaman.keluar_pada || "—"}</p>
              ) : <p className="hint">Belum ada foto keluar.</p>}
            </div>
            <div>
              <b>Foto Masuk</b>
              {detail.foto_masuk ? (
                <p className="hint">{detail.foto_masuk.nama_berkas}<br />Watermark: {detail.foto_masuk.watermark}<br />Kembali: {detail.peminjaman.kembali_pada || "—"} · Terlambat: {detail.peminjaman.hari_terlambat} hari</p>
              ) : <p className="hint">Belum ada foto masuk.</p>}
            </div>
          </div>
          <button className="btn ghost small" onClick={() => setDetail(null)}>Tutup</button>
        </div>
      )}

      {showForm && token && (
        <LoanForm token={token} items={items} userName={user?.nama || ""}
          onClose={() => setShowForm(false)}
          onSaved={(l) => { setShowForm(false); setNotice(`Pengajuan ${l.no_peminjaman} terkirim — menunggu persetujuan pimpinan.`); load(); }} />
      )}
    </AppShell>
  );
}

function LoanForm({ token, items, userName, onClose, onSaved }: {
  token: string; items: Item[]; userName: string; onClose: () => void; onSaved: (l: Loan) => void;
}) {
  const [form, setForm] = useState({ item_id: 0, peminjam: userName, unit_peminjam: "", tanggal_kembali: "", keperluan: "" });
  const [error, setError] = useState<string | null>(null);
  const [saving, setSaving] = useState(false);
  const set = (k: string, v: unknown) => setForm((f) => ({ ...f, [k]: v }));

  async function submit(e: React.FormEvent) {
    e.preventDefault();
    // Validasi aplikasi berbahasa Indonesia (form noValidate).
    if (!form.item_id) { setError("barang wajib dipilih"); return; }
    if (form.peminjam.trim() === "") { setError("nama peminjam wajib diisi"); return; }
    if (form.tanggal_kembali === "") { setError("rencana pengembalian wajib diisi"); return; }
    setSaving(true); setError(null);
    try { onSaved(await api.createLoan(token, form)); }
    catch (err) { setError(err instanceof Error ? err.message : "Gagal mengajukan"); }
    finally { setSaving(false); }
  }

  return (
    <div className="modal-back">
      <form className="modal" onSubmit={submit} noValidate>
        <button type="button" className="modal-x" aria-label="Tutup" onClick={onClose}>×</button>
        <h3 style={{ marginTop: 0 }}>Ajukan Peminjaman</h3>
        <p className="hint">Pengajuan masuk antrean persetujuan pimpinan; barang baru keluar setelah disetujui.</p>
        {error && <div className="error">{error}</div>}
        <div className="field"><label htmlFor="p-item">Barang *</label>
          <select id="p-item" value={form.item_id} onChange={(e) => set("item_id", Number(e.target.value))}>
            <option value={0}>— pilih barang —</option>
            {items.filter((i) => i.status !== "Dipinjam" && i.status !== "Menunggu Pelabelan").map((i) => (
              <option key={i.id} value={i.id}>{i.kode} — {i.nama}</option>
            ))}
          </select></div>
        <div className="form-2col">
          <div className="field"><label htmlFor="p-nama">Nama peminjam *</label>
            <input id="p-nama" value={form.peminjam} onChange={(e) => set("peminjam", e.target.value)} /></div>
          <div className="field"><label htmlFor="p-unit">Unit peminjam</label>
            <input id="p-unit" value={form.unit_peminjam} onChange={(e) => set("unit_peminjam", e.target.value)} /></div>
          <div className="field"><label htmlFor="p-kembali">Rencana pengembalian *</label>
            <input id="p-kembali" type="date" value={form.tanggal_kembali} onChange={(e) => set("tanggal_kembali", e.target.value)} /></div>
          <div className="field"><label htmlFor="p-perlu">Keperluan</label>
            <input id="p-perlu" value={form.keperluan} onChange={(e) => set("keperluan", e.target.value)} /></div>
        </div>
        <div className="modal-actions">
          <button type="button" className="btn ghost" onClick={onClose}>Batal</button>
          <button className="btn" disabled={saving}>{saving ? "Mengirim…" : "Kirim Pengajuan"}</button>
        </div>
      </form>
    </div>
  );
}
