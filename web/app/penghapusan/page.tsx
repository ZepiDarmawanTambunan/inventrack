// Penghapusan Aset (M3) — usulkan (foto kondisi terakhir wajib) →
// persetujuan dua jenjang Pimpinan → Owner → Berita Acara
// Penghapusan terbit; barang berstatus "Dihapuskan": keluar dari aset
// aktif dashboard, tetapi datanya tetap ada & tertelusur di sini.
"use client";

import { useCallback, useEffect, useState } from "react";
import AppShell from "@/components/AppShell";
import { useHak } from "@/lib/hak";
import EvidenceUpload from "@/components/EvidenceUpload";
import { BarisMemuat, Pager } from "@/components/Pager";
import { api, apiM3, rp, bukaCetak, type Disposal, type Halaman, type Item } from "@/lib/api";
import { useAuthStore } from "@/store/auth";

const ALASAN = ["Rusak Berat", "Hilang", "Usang", "Tidak Ekonomis Diperbaiki", "Dijual / Lelang"];

export default function PenghapusanPage() {
  const { token, user } = useAuthStore();
  const [data, setData] = useState<Halaman<Disposal> | null>(null);
  const [halaman, setHalaman] = useState(1);
  const [memuat, setMemuat] = useState(true);
  const [showForm, setShowForm] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const [notice, setNotice] = useState<string | null>(null);
  const { boleh, bisa } = useHak();
  const bolehTulis = boleh("disposals.create");

  const load = useCallback(() => {
    if (!token) return;
    setMemuat(true);
    apiM3.disposalsHalaman(token, halaman).then(setData).catch((e: Error) => setError(e.message)).finally(() => setMemuat(false));
  }, [token, halaman]);
  useEffect(load, [load]);

  return (
    <AppShell>
      <div style={{ display: "flex", justifyContent: "space-between", alignItems: "start", flexWrap: "wrap", gap: 10 }}>
        <div>
          <h1>Penghapusan Aset</h1>
          <p className="page-sub">Usulan wajib berfoto kondisi terakhir dan selalu melewati dua jenjang persetujuan sebelum BA Penghapusan terbit.</p>
        </div>
        {bolehTulis && <button className="btn" onClick={() => setShowForm(true)}>+ Usulkan Penghapusan</button>}
      </div>
      {error && <div className="error">{error}</div>}
      {notice && <div className="ok-note">{notice}</div>}

      <div className="card">
        <div className="table-wrap">
          <table>
            <thead><tr><th className="kol-kode">No Usulan</th><th>Barang</th><th>Alasan</th><th>Nilai Buku</th><th>Status</th><th>BA Penghapusan</th><th>Aksi</th></tr></thead>
            <tbody>
              {memuat && <BarisMemuat colSpan={7} />}
              {!memuat && (data?.daftar ?? []).map((d) => (
                <tr key={d.id}>
                  <td className="kol-kode">{d.no_usulan}</td>
                  <td>{d.kode_barang}<br /><span className="hint">{d.nama_barang}</span></td>
                  <td>{d.alasan}<br /><span className="hint">{d.keterangan || ""}</span></td>
                  <td>{rp(d.nilai_buku)}</td>
                  <td><span className="badge">{d.status}</span></td>
                  <td>{d.no_ba_penghapusan || "—"}</td>
                  <td>
                    <div style={{ display: "flex", gap: 6, flexWrap: "wrap", alignItems: "center" }}>
                      {d.no_ba_penghapusan && (
                        <button className="btn ghost small" onClick={() => token && bukaCetak(token, `/disposals/${d.id}/print`).catch((e: Error) => setError(e.message))}>
                          Cetak BA
                        </button>
                      )}
                      {d.status === "Menunggu Persetujuan" && (d.alasan === "Rusak Berat" || d.alasan === "Dijual / Lelang") && token && bisa("penghapusan") && (
                        <span style={{ display: "inline-block", minWidth: 240 }}>
                          <EvidenceUpload
                            token={token}
                            refTipe="disposals"
                            refId={d.no_usulan}
                            jenis="foto_pemusnahan"
                            kodeAset={d.kode_barang}
                            label="Foto pemusnahan/lelang (syarat BA)"
                            wajib="wajib-bersyarat"
                          />
                        </span>
                      )}
                    </div>
                  </td>
                </tr>
              ))}
              {!memuat && (data?.total ?? 0) === 0 && <tr><td colSpan={7} className="hint">Belum ada usulan penghapusan.</td></tr>}
            </tbody>
          </table>
        </div>
        {data && (
          <Pager halaman={halaman} perHalaman={data.per_halaman} total={data.total} satuan="usulan" onUbah={setHalaman} />
        )}
      </div>

      {showForm && token && (
        <DisposalForm
          token={token}
          onClose={() => setShowForm(false)}
          onSaved={(d) => {
            setShowForm(false);
            setNotice(`Usulan ${d.no_usulan} terkirim — menunggu persetujuan dua jenjang (Pimpinan → Owner).`);
            load();
          }}
        />
      )}
    </AppShell>
  );
}

function DisposalForm({ token, onClose, onSaved }: {
  token: string; onClose: () => void; onSaved: (d: Disposal) => void;
}) {
  const [items, setItems] = useState<Item[]>([]);
  const [form, setForm] = useState({ item_id: 0, alasan: "Rusak Berat", keterangan: "" });
  const [error, setError] = useState<string | null>(null);
  const [saving, setSaving] = useState(false);
  const set = (k: string, v: unknown) => setForm((f) => ({ ...f, [k]: v }));
  const item = items.find((i) => i.id === form.item_id);

  useEffect(() => { api.items(token).then(setItems).catch((e: Error) => setError(e.message)); }, [token]);

  async function submit(e: React.FormEvent) {
    e.preventDefault();
    // Validasi aplikasi berbahasa Indonesia (form noValidate).
    if (!form.item_id) { setError("barang wajib dipilih"); return; }
    setSaving(true); setError(null);
    try { onSaved(await apiM3.createDisposal(token, form)); }
    catch (err) { setError(err instanceof Error ? err.message : "Gagal mengusulkan"); }
    finally { setSaving(false); }
  }

  return (
    <div className="modal-back">
      <form className="modal" onSubmit={submit} noValidate>
        <button type="button" className="modal-x" aria-label="Tutup" onClick={onClose}>×</button>
        <h3 style={{ marginTop: 0 }}>Usulkan Penghapusan Aset</h3>
        <p className="hint">Foto kondisi terakhir wajib diunggah dulu untuk barang yang dipilih — tanpa itu usulan ditolak sistem.</p>
        {error && <div className="error">{error}</div>}
        <div className="field"><label htmlFor="d-item">Barang *</label>
          <select id="d-item" value={form.item_id} onChange={(e) => set("item_id", Number(e.target.value))}>
            <option value={0}>— pilih barang —</option>
            {items.filter((i) => i.status !== "Dihapuskan" && i.status !== "Dipinjam").map((i) => (
              <option key={i.id} value={i.id}>{i.kode} — {i.nama} (nilai buku {rp(i.nilai_buku)})</option>
            ))}
          </select></div>
        {item && (
          <EvidenceUpload
            token={token}
            refTipe="items"
            refId={item.kode}
            jenis="foto_kondisi_terakhir"
            kodeAset={item.kode}
            label="Foto kondisi terakhir"
            wajib="wajib"
          />
        )}
        <div className="form-2col">
          <div className="field"><label htmlFor="d-alasan">Alasan penghapusan *</label>
            <select id="d-alasan" value={form.alasan} onChange={(e) => set("alasan", e.target.value)}>
              {ALASAN.map((a) => <option key={a} value={a}>{a}</option>)}
            </select></div>
          <div className="field"><label htmlFor="d-nilai">Nilai buku saat ini</label>
            <input id="d-nilai" disabled value={item ? rp(item.nilai_buku) : "—"} /></div>
        </div>
        <div className="field"><label htmlFor="d-ket">Keterangan / kronologi</label>
          <input id="d-ket" value={form.keterangan} onChange={(e) => set("keterangan", e.target.value)} placeholder="cth. Hidrolik rusak; biaya perbaikan melebihi nilai buku" /></div>
        <div className="modal-actions">
          <button type="button" className="btn ghost" onClick={onClose}>Batal</button>
          <button className="btn" disabled={saving}>{saving ? "Mengirim…" : "Kirim Usulan"}</button>
        </div>
      </form>
    </div>
  );
}
