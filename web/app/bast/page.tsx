// Serah Terima / BAST (M2) — satu jalur: penyerahan & mutasi antar unit.
// Peminjaman/pengembalian TIDAK di sini (modul Peminjaman). BAST hanya
// terbit bila foto kondisi + foto nomor seri barang sudah diunggah —
// gerbang bukti ditegakkan backend; pesan 422-nya ditampilkan apa adanya.
"use client";

import { useCallback, useEffect, useState } from "react";
import AppShell from "@/components/AppShell";
import { useHak } from "@/lib/hak";
import EvidenceUpload from "@/components/EvidenceUpload";
import { BarisMemuat, Pager } from "@/components/Pager";
import { api, bukaCetak, type Bast, type Halaman, type Item, type LocationOption } from "@/lib/api";
import { useAuthStore } from "@/store/auth";


export default function BastPage() {
  const { token, user } = useAuthStore();
  const [data, setData] = useState<Halaman<Bast> | null>(null);
  const [halaman, setHalaman] = useState(1);
  const [memuat, setMemuat] = useState(true);
  const [items, setItems] = useState<Item[]>([]);
  const [locations, setLocations] = useState<LocationOption[]>([]);
  const [error, setError] = useState<string | null>(null);
  const [notice, setNotice] = useState<string | null>(null);
  const [showForm, setShowForm] = useState(false);
  const { boleh } = useHak();
  const bolehTulis = boleh("basts.create");

  const load = useCallback(() => {
    if (!token) return;
    setMemuat(true);
    api.bastsHalaman(token, halaman).then(setData).catch((e: Error) => setError(e.message)).finally(() => setMemuat(false));
    api.items(token).then(setItems).catch((e: Error) => setError(e.message));
    api.locations(token).then(setLocations).catch((e: Error) => setError(e.message));
  }, [token, halaman]);
  useEffect(load, [load]);

  return (
    <AppShell>
      <div style={{ display: "flex", justifyContent: "space-between", alignItems: "start", flexWrap: "wrap", gap: 10 }}>
        <div>
          <h1>Serah Terima / BAST</h1>
          <p className="page-sub">Dokumen penyerahan & mutasi antar unit. Untuk pinjam/kembali gunakan menu Peminjaman.</p>
        </div>
        {bolehTulis && <button className="btn" onClick={() => setShowForm(true)}>+ Buat BAST</button>}
      </div>
      {error && <div className="error">{error}</div>}
      {notice && <div className="ok-note">{notice}</div>}
      <div className="card">
        <div className="table-wrap">
          <table>
            <thead><tr><th className="kol-kode">No. BAST</th><th>Barang</th><th>Jenis</th><th>Dari → Kepada</th><th>Tanggal</th><th>Status</th><th></th></tr></thead>
            <tbody>
              {memuat && <BarisMemuat colSpan={7} />}
              {!memuat && (data?.daftar ?? []).map((b) => (
                <tr key={b.id}>
                  <td className="kol-kode">{b.no_bast}</td>
                  <td>{b.kode_barang}</td><td>{b.jenis}</td>
                  <td>{b.dari} → {b.kepada}</td><td>{b.tanggal}</td>
                  <td><span className="badge">{b.status}</span></td>
                  <td><button className="btn ghost small" onClick={() => token && bukaCetak(token, `/basts/${b.id}/print`).catch((e: Error) => setError(e.message))}>Cetak</button></td>
                </tr>
              ))}
              {!memuat && (data?.total ?? 0) === 0 && <tr><td colSpan={7} className="hint">Belum ada BAST terbit.</td></tr>}
            </tbody>
          </table>
        </div>
        {data && (
          <Pager halaman={halaman} perHalaman={data.per_halaman} total={data.total} satuan="BAST" onUbah={setHalaman} />
        )}
      </div>

      {showForm && token && (
        <BastForm token={token} items={items} locations={locations}
          userName={user?.nama || ""}
          onClose={() => setShowForm(false)}
          onSaved={(b) => { setShowForm(false); setNotice(`BAST ${b.no_bast} terbit untuk ${b.kode_barang}.`); load(); }} />
      )}
    </AppShell>
  );
}

function BastForm({ token, items, locations, userName, onClose, onSaved }: {
  token: string; items: Item[]; locations: LocationOption[]; userName: string;
  onClose: () => void; onSaved: (b: Bast) => void;
}) {
  const [form, setForm] = useState({
    item_id: 0, jenis: "penyerahan", dari: userName, kepada: "",
    lokasi_tujuan: "", tanggal: new Date().toISOString().slice(0, 10), catatan: "",
  });
  const [error, setError] = useState<string | null>(null);
  const [saving, setSaving] = useState(false);
  const set = (k: string, v: unknown) => setForm((f) => ({ ...f, [k]: v }));
  const item = items.find((i) => i.id === form.item_id);

  async function submit(e: React.FormEvent) {
    e.preventDefault();
    // Validasi aplikasi berbahasa Indonesia (form noValidate).
    if (!form.item_id) { setError("barang wajib dipilih"); return; }
    if (form.kepada.trim() === "") { setError("yang menerima wajib diisi"); return; }
    setSaving(true); setError(null);
    try { onSaved(await api.createBast(token, form)); }
    catch (err) { setError(err instanceof Error ? err.message : "Gagal menerbitkan BAST"); }
    finally { setSaving(false); }
  }

  return (
    <div className="modal-back">
      <form className="modal" onSubmit={submit} noValidate>
        <button type="button" className="modal-x" aria-label="Tutup" onClick={onClose}>×</button>
        <h3 style={{ marginTop: 0 }}>Buat Serah Terima (BAST)</h3>
        <p className="hint">Foto kondisi & foto nomor seri barang wajib diunggah dulu — tanpa keduanya BAST ditolak sistem.</p>
        {error && <div className="error">{error}</div>}
        <div className="field"><label htmlFor="b-item">Barang *</label>
          <select id="b-item" value={form.item_id} onChange={(e) => set("item_id", Number(e.target.value))}>
            <option value={0}>— pilih barang —</option>
            {items.map((i) => <option key={i.id} value={i.id}>{i.kode} — {i.nama}</option>)}
          </select></div>
        <div className="form-2col">
          <div className="field"><label htmlFor="b-jenis">Jenis</label>
            <select id="b-jenis" value={form.jenis} onChange={(e) => set("jenis", e.target.value)}>
              <option value="penyerahan">Penyerahan</option>
              <option value="mutasi">Mutasi Antar Unit</option>
            </select></div>
          <div className="field"><label htmlFor="b-tgl">Tanggal</label>
            <input id="b-tgl" type="date" value={form.tanggal} onChange={(e) => set("tanggal", e.target.value)} /></div>
          <div className="field"><label htmlFor="b-dari">Yang menyerahkan</label>
            <input id="b-dari" value={form.dari} onChange={(e) => set("dari", e.target.value)} /></div>
          <div className="field"><label htmlFor="b-kepada">Yang menerima *</label>
            <input id="b-kepada" value={form.kepada} onChange={(e) => set("kepada", e.target.value)} /></div>
          {form.jenis === "mutasi" && (
            <div className="field"><label htmlFor="b-lok">Lokasi tujuan</label>
              <select id="b-lok" value={form.lokasi_tujuan} onChange={(e) => set("lokasi_tujuan", e.target.value)}>
                <option value="">— pilih lokasi —</option>
                {locations.map((l) => <option key={l.kode} value={l.kode}>{l.nama} · {l.unit_kerja}</option>)}
              </select></div>
          )}
        </div>
        {item && (
          <>
            <EvidenceUpload token={token} refTipe="items" refId={item.kode} jenis="foto_kondisi_bast" kodeAset={item.kode} label="Foto kondisi barang" wajib="wajib" />
            <EvidenceUpload token={token} refTipe="items" refId={item.kode} jenis="foto_seri_bast" kodeAset={item.kode} label="Foto nomor seri barang" wajib="wajib" />
          </>
        )}
        <div className="modal-actions">
          <button type="button" className="btn ghost" onClick={onClose}>Batal</button>
          <button className="btn" disabled={saving}>{saving ? "Menerbitkan…" : "Terbitkan BAST"}</button>
        </div>
      </form>
    </div>
  );
}
