// Migrasi / Mutasi Massal (M3) — buat batch (banyak barang, satu tujuan)
// → wajib persetujuan berjenjang → eksekusi dengan foto verifikasi
// penempatan per barang → Berita Acara Mutasi terbit & dapat dicetak.
"use client";

import { useCallback, useEffect, useState } from "react";
import AppShell from "@/components/AppShell";
import { useHak } from "@/lib/hak";
import EvidenceUpload from "@/components/EvidenceUpload";
import { BarisMemuat, Pager } from "@/components/Pager";
import { api, apiM3, rp, bukaCetak, type Halaman, type Item, type LocationOption, type Mutation } from "@/lib/api";
import { useAuthStore } from "@/store/auth";


export default function MigrasiPage() {
  const { token, user } = useAuthStore();
  const [data, setData] = useState<Halaman<Mutation> | null>(null);
  const [halaman, setHalaman] = useState(1);
  const [memuat, setMemuat] = useState(true);
  const [detail, setDetail] = useState<Mutation | null>(null);
  const [showForm, setShowForm] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const [notice, setNotice] = useState<string | null>(null);
  const { boleh } = useHak();
  const bolehTulis = boleh("mutations.create");
  const bolehEksekusi = boleh("mutations.execute");

  const load = useCallback(() => {
    if (!token) return;
    setMemuat(true);
    apiM3.mutationsHalaman(token, halaman).then(setData).catch((e: Error) => setError(e.message)).finally(() => setMemuat(false));
  }, [token, halaman]);
  useEffect(load, [load]);

  const [sibukEksekusi, setSibukEksekusi] = useState<number | null>(null);
  async function eksekusi(m: Mutation) {
    if (!token || sibukEksekusi !== null) return;
    if (!confirm(`Eksekusi batch ${m.no_mutasi}? Seluruh barang berpindah ke lokasi tujuan dan Berita Acara Mutasi terbit — tindakan ini tidak dapat dibatalkan.`)) return;
    setSibukEksekusi(m.id);
    setError(null);
    try {
      const hasil = await apiM3.executeMutation(token, m.id);
      setNotice(`${hasil.no_mutasi} dieksekusi — Berita Acara Mutasi ${hasil.no_ba_mutasi} terbit.`);
      setDetail(hasil);
      load();
    } catch (e) {
      setError(e instanceof Error ? e.message : "Eksekusi gagal");
    } finally {
      setSibukEksekusi(null);
    }
  }

  return (
    <AppShell>
      <div style={{ display: "flex", justifyContent: "space-between", alignItems: "start", flexWrap: "wrap", gap: 10 }}>
        <div>
          <h1>Migrasi / Mutasi Massal</h1>
          <p className="page-sub">Pindah lokasi banyak barang sekaligus: buat batch → disetujui → eksekusi dengan foto verifikasi → BA Mutasi.</p>
        </div>
        {bolehTulis && <button className="btn" onClick={() => setShowForm(true)}>+ Buat Batch Mutasi</button>}
      </div>
      {error && <div className="error">{error}</div>}
      {notice && <div className="ok-note">{notice}</div>}

      <div className="card">
        <div className="table-wrap">
          <table>
            <thead><tr><th className="kol-kode">No</th><th>Judul</th><th>Tujuan</th><th>Jadwal</th><th>Nilai Buku</th><th>Status</th><th>BA</th><th>Aksi</th></tr></thead>
            <tbody>
              {memuat && <BarisMemuat colSpan={8} />}
              {!memuat && (data?.daftar ?? []).map((m) => (
                <tr key={m.id}>
                  <td className="kol-kode">{m.no_mutasi}</td>
                  <td>{m.judul}</td>
                  <td>{m.lokasi_tujuan}</td>
                  <td>{m.jadwal || "—"}</td>
                  <td>{rp(m.nilai_total)}</td>
                  <td><span className="badge">{m.status}</span></td>
                  <td>{m.no_ba_mutasi || "—"}</td>
                  <td>
                    <div style={{ display: "flex", gap: 6, flexWrap: "wrap" }}>
                      <button className="btn ghost small" onClick={() => token && apiM3.mutation(token, m.id).then(setDetail).catch((e: Error) => setError(e.message))}>Detail</button>
                      {m.status === "Disetujui" && bolehEksekusi && (
                        <button className="btn small" disabled={sibukEksekusi !== null} onClick={() => eksekusi(m)}>{sibukEksekusi === m.id ? "Mengeksekusi…" : "Eksekusi"}</button>
                      )}
                      {m.no_ba_mutasi && (
                        <button className="btn ghost small" onClick={() => token && bukaCetak(token, `/mutations/${m.id}/print`).catch((e: Error) => setError(e.message))}>
                          Cetak BA
                        </button>
                      )}
                    </div>
                  </td>
                </tr>
              ))}
              {!memuat && (data?.total ?? 0) === 0 && <tr><td colSpan={8} className="hint">Belum ada batch mutasi.</td></tr>}
            </tbody>
          </table>
        </div>
        {data && (
          <Pager halaman={halaman} perHalaman={data.per_halaman} total={data.total} satuan="mutasi" onUbah={setHalaman} />
        )}
      </div>

      {detail && token && (
        <div className="card" style={{ marginTop: 14 }}>
          <h3 style={{ marginTop: 0 }}>{detail.no_mutasi} — {detail.judul}</h3>
          <p className="hint">Status: {detail.status}. Unggah foto verifikasi penempatan untuk SETIAP barang sebelum eksekusi.</p>
          <div className="table-wrap">
            <table>
              <thead><tr><th className="kol-kode">Kode</th><th>Nama</th><th>Asal</th><th>Foto Verifikasi Penempatan</th></tr></thead>
              <tbody>
                {(detail.barang || []).map((r) => (
                  <tr key={r.id}>
                    <td>{r.kode_barang}</td>
                    <td>{r.nama_barang}</td>
                    <td>{r.lokasi_asal_kode}</td>
                    <td>
                      {r.bukti_verifikasi_id ? (
                        <span className="badge">✓ terunggah</span>
                      ) : detail.status === "Disetujui" && bolehEksekusi ? (
                        <span style={{ display: "inline-block", minWidth: 240 }}>
                          <EvidenceUpload
                            token={token}
                            refTipe="mutations"
                            refId={detail.no_mutasi}
                            jenis="foto_verifikasi_mutasi"
                            kodeAset={r.kode_barang}
                            label="Foto penempatan"
                            wajib="wajib"
                            onUploaded={() => apiM3.mutation(token, detail.id).then(setDetail).catch((e: Error) => setError(e.message))}
                          />
                        </span>
                      ) : (
                        <span className="hint">menunggu persetujuan</span>
                      )}
                    </td>
                  </tr>
                ))}
              </tbody>
            </table>
          </div>
          <button className="btn ghost small" onClick={() => setDetail(null)}>Tutup</button>
        </div>
      )}

      {showForm && token && (
        <MutationForm
          token={token}
          onClose={() => setShowForm(false)}
          onSaved={(m) => {
            setShowForm(false);
            setNotice(`Batch ${m.no_mutasi} dibuat — masuk antrean persetujuan (pengajuan ${m.pengajuan_id ? "terbit" : ""}).`);
            load();
          }}
        />
      )}
    </AppShell>
  );
}

function MutationForm({ token, onClose, onSaved }: {
  token: string; onClose: () => void; onSaved: (m: Mutation) => void;
}) {
  const [items, setItems] = useState<Item[]>([]);
  const [locs, setLocs] = useState<LocationOption[]>([]);
  const [pilih, setPilih] = useState<Record<number, boolean>>({});
  const [form, setForm] = useState({ judul: "", lokasi_tujuan_kode: "", jadwal: "", catatan: "" });
  const [error, setError] = useState<string | null>(null);
  const [saving, setSaving] = useState(false);
  const set = (k: string, v: unknown) => setForm((f) => ({ ...f, [k]: v }));

  useEffect(() => {
    api.items(token).then(setItems).catch((e: Error) => setError(e.message));
    api.locations(token).then(setLocs).catch((e: Error) => setError(e.message));
  }, [token]);

  async function submit(e: React.FormEvent) {
    e.preventDefault();
    // Validasi aplikasi berbahasa Indonesia (form noValidate).
    if (form.lokasi_tujuan_kode === "") { setError("lokasi tujuan wajib dipilih"); return; }
    const ids = Object.entries(pilih).filter(([, v]) => v).map(([k]) => Number(k));
    if (ids.length === 0) { setError("Pilih minimal satu barang."); return; }
    setSaving(true); setError(null);
    try { onSaved(await apiM3.createMutation(token, { ...form, item_ids: ids })); }
    catch (err) { setError(err instanceof Error ? err.message : "Gagal membuat batch"); }
    finally { setSaving(false); }
  }

  const bisaDimutasi = items.filter(
    (i) => !["Dihapuskan", "Dipinjam", "Dalam Perbaikan"].includes(i.status)
  );

  return (
    <div className="modal-back">
      <form className="modal" onSubmit={submit} noValidate>
        <button type="button" className="modal-x" aria-label="Tutup" onClick={onClose}>×</button>
        <h3 style={{ marginTop: 0 }}>Buat Batch Mutasi</h3>
        <p className="hint">Batch masuk antrean persetujuan dulu — lokasi barang baru berpindah saat eksekusi setelah disetujui.</p>
        {error && <div className="error">{error}</div>}
        <div className="field"><label htmlFor="m-judul">Judul batch</label>
          <input id="m-judul" value={form.judul} onChange={(e) => set("judul", e.target.value)} placeholder="cth. Pindah furnitur ke Gedung B Lt. 1" /></div>
        <div className="form-2col">
          <div className="field"><label htmlFor="m-tujuan">Lokasi tujuan *</label>
            <select id="m-tujuan" value={form.lokasi_tujuan_kode} onChange={(e) => set("lokasi_tujuan_kode", e.target.value)}>
              <option value="">— pilih lokasi —</option>
              {locs.map((l) => <option key={l.kode} value={l.kode}>{l.nama} · {l.detail}</option>)}
            </select></div>
          <div className="field"><label htmlFor="m-jadwal">Jadwal pelaksanaan</label>
            <input id="m-jadwal" type="date" value={form.jadwal} onChange={(e) => set("jadwal", e.target.value)} /></div>
        </div>
        <div className="field"><label>Barang yang dimutasi *</label>
          <div style={{ maxHeight: 180, overflowY: "auto", border: "1px solid var(--line)", borderRadius: 10, padding: 8 }}>
            {bisaDimutasi.map((i) => (
              <label key={i.id} style={{ display: "flex", gap: 8, padding: "3px 2px", fontWeight: 400 }}>
                <input
                  type="checkbox"
                  checked={!!pilih[i.id]}
                  onChange={(e) => setPilih((p) => ({ ...p, [i.id]: e.target.checked }))}
                />
                {i.kode} — {i.nama} <span className="hint">({i.lokasi})</span>
              </label>
            ))}
          </div></div>
        <div className="modal-actions">
          <button type="button" className="btn ghost" onClick={onClose}>Batal</button>
          <button className="btn" disabled={saving}>{saving ? "Menyimpan…" : "Buat Batch & Ajukan"}</button>
        </div>
      </form>
    </div>
  );
}
