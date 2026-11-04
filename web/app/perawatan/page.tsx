// Perawatan & Servis (M3) — tiket perawatan dengan gerbang bukti
// (foto sebelum wajib saat membuka; foto sesudah + invoice vendor wajib
// saat menutup; sertifikat kalibrasi wajib untuk tiket kalibrasi),
// pengingat garansi 90/30/7 hari, dan ringkasan biaya per barang.
"use client";

import { useCallback, useEffect, useState } from "react";
import AppShell from "@/components/AppShell";
import { useHak } from "@/lib/hak";
import EvidenceUpload from "@/components/EvidenceUpload";
import { BarisMemuat, Pager } from "@/components/Pager";
import {
  api, apiM3, rp, type Halaman, type Item, type MaintenanceCost, type MaintenanceTicket,
  type Vendor, type WarrantyAlert,
} from "@/lib/api";
import { useAuthStore } from "@/store/auth";

const JENIS: Record<string, string> = {
  servis_berkala: "Servis Berkala",
  kalibrasi: "Kalibrasi",
  perbaikan: "Perbaikan",
};

export default function PerawatanPage() {
  const { token, user } = useAuthStore();
  const [data, setData] = useState<Halaman<MaintenanceTicket> | null>(null);
  const [halaman, setHalaman] = useState(1);
  const [memuat, setMemuat] = useState(true);
  const [garansi, setGaransi] = useState<WarrantyAlert[]>([]);
  const [biaya, setBiaya] = useState<MaintenanceCost[]>([]);
  const [items, setItems] = useState<Item[]>([]);
  const [showForm, setShowForm] = useState(false);
  const [tutupId, setTutupId] = useState<number | null>(null);
  const [biayaTutup, setBiayaTutup] = useState("");
  const [error, setError] = useState<string | null>(null);
  const [notice, setNotice] = useState<string | null>(null);
  const { boleh } = useHak();
  const bolehTulis = boleh("maintenance.create");

  const load = useCallback(() => {
    if (!token) return;
    setMemuat(true);
    apiM3.ticketsHalaman(token, halaman).then(setData).catch((e: Error) => setError(e.message)).finally(() => setMemuat(false));
    apiM3.warranty(token).then(setGaransi).catch((e: Error) => setError(e.message));
    apiM3.maintenanceCosts(token).then(setBiaya).catch((e: Error) => setError(e.message));
    api.items(token).then(setItems).catch((e: Error) => setError(e.message));
  }, [token, halaman]);
  useEffect(load, [load]);

  async function tutup(t: MaintenanceTicket) {
    if (!token) return;
    setError(null);
    try {
      const hasil = await apiM3.closeTicket(token, t.id, Number(biayaTutup) || 0);
      setNotice(`Tiket ${hasil.no_tiket} ditutup — biaya ${rp(hasil.biaya)} tercatat, status barang pulih.`);
      setTutupId(null);
      load();
    } catch (e) {
      setError(e instanceof Error ? e.message : "Penutupan gagal");
    }
  }

  const tiketTutup = (data?.daftar ?? []).find((t) => t.id === tutupId);

  return (
    <AppShell>
      <div style={{ display: "flex", justifyContent: "space-between", alignItems: "start", flexWrap: "wrap", gap: 10 }}>
        <div>
          <h1>Perawatan & Servis</h1>
          <p className="page-sub">Tiket servis/kalibrasi/perbaikan dengan bukti foto sebelum–sesudah dan invoice vendor.</p>
        </div>
        {bolehTulis && <button className="btn" onClick={() => setShowForm(true)}>+ Buka Tiket</button>}
      </div>
      {error && <div className="error">{error}</div>}
      {notice && <div className="ok-note">{notice}</div>}

      <div className="card" style={{ marginBottom: 14 }}>
        <h3 style={{ marginTop: 0 }}>Pengingat Garansi — Habis / Mendekati Habis</h3>
        {garansi.length === 0 && <p className="hint">Tidak ada garansi yang habis atau mendekati habis dalam 90 hari.</p>}
        <div style={{ display: "flex", gap: 8, flexWrap: "wrap" }}>
          {garansi.map((g) => (
            <span key={g.item_id} className="badge" title={`Berakhir ${g.garansi_sampai}`}>
              {g.kelompok === "Habis" ? "⛔" : "⚠️"} {g.kode_barang} — {g.nama_barang}:{" "}
              {g.kelompok === "Habis" ? `habis ${-g.sisa_hari} hari lalu` : `sisa ${g.sisa_hari} hari (${g.kelompok})`}
            </span>
          ))}
        </div>
      </div>

      <div className="card" style={{ marginBottom: 14 }}>
        <div className="table-wrap">
          <table>
            <thead><tr><th className="kol-kode">No Tiket</th><th>Barang</th><th>Jenis</th><th>Vendor</th><th>Jadwal</th><th>Status</th><th>Biaya</th><th>Aksi</th></tr></thead>
            <tbody>
              {memuat && <BarisMemuat colSpan={8} />}
              {!memuat && (data?.daftar ?? []).map((t) => (
                <tr key={t.id}>
                  <td className="kol-kode">{t.no_tiket}</td>
                  <td>{t.kode_barang}<br /><span className="hint">{t.nama_barang}</span></td>
                  <td>{JENIS[t.jenis] || t.jenis}</td>
                  <td>{t.vendor || "—"}</td>
                  <td>{t.jadwal || "—"}</td>
                  <td><span className="badge">{t.status}</span></td>
                  <td>{t.biaya ? rp(t.biaya) : "—"}</td>
                  <td>
                    {t.status === "Dalam Perbaikan" && boleh("maintenance.close") && (
                      <button className="btn small" onClick={() => { setTutupId(t.id); setBiayaTutup(""); }}>
                        Tutup Tiket
                      </button>
                    )}
                  </td>
                </tr>
              ))}
              {!memuat && (data?.total ?? 0) === 0 && <tr><td colSpan={8} className="hint">Belum ada tiket perawatan.</td></tr>}
            </tbody>
          </table>
        </div>
        {data && (
          <Pager halaman={halaman} perHalaman={data.per_halaman} total={data.total} satuan="tiket perawatan" onUbah={setHalaman} />
        )}
      </div>

      {tiketTutup && token && (
        <div className="card" style={{ marginBottom: 14 }}>
          <h3 style={{ marginTop: 0 }}>Tutup Tiket {tiketTutup.no_tiket} — {tiketTutup.kode_barang}</h3>
          <p className="hint">
            Gerbang bukti: foto sesudah + invoice vendor wajib
            {tiketTutup.jenis === "kalibrasi" ? " + sertifikat kalibrasi wajib (jenis kalibrasi)" : ""}.
            Tanpa lengkap, penutupan ditolak sistem.
          </p>
          <div className="grid" style={{ gridTemplateColumns: "repeat(auto-fit,minmax(230px,1fr))" }}>
            <EvidenceUpload token={token} refTipe="maintenance" refId={tiketTutup.no_tiket} jenis="foto_sesudah" kodeAset={tiketTutup.kode_barang} label="Foto sesudah" wajib="wajib" />
            <EvidenceUpload token={token} refTipe="maintenance" refId={tiketTutup.no_tiket} jenis="invoice_vendor" kodeAset={tiketTutup.kode_barang} label="Invoice vendor" wajib="wajib" />
            {tiketTutup.jenis === "kalibrasi" && (
              <EvidenceUpload token={token} refTipe="maintenance" refId={tiketTutup.no_tiket} jenis="sertifikat_kalibrasi" kodeAset={tiketTutup.kode_barang} label="Sertifikat kalibrasi" wajib="wajib" />
            )}
          </div>
          <div style={{ display: "flex", gap: 10, alignItems: "end", flexWrap: "wrap", marginTop: 8 }}>
            <div className="field" style={{ margin: 0 }}>
              <label htmlFor="biaya-tutup">Biaya perawatan (Rp)</label>
              <input id="biaya-tutup" type="number" min={0} value={biayaTutup} onChange={(e) => setBiayaTutup(e.target.value)} />
            </div>
            <button className="btn" onClick={() => tutup(tiketTutup)}>Simpan & Tutup Tiket</button>
            <button className="btn ghost" onClick={() => setTutupId(null)}>Batal</button>
          </div>
        </div>
      )}

      <div className="card">
        <h3 style={{ marginTop: 0 }}>Ringkasan Biaya Perawatan per Barang</h3>
        {biaya.length === 0 && <p className="hint">Belum ada biaya perawatan tercatat.</p>}
        {biaya.map((b) => (
          <p key={b.item_id} className="hint" style={{ margin: "4px 0" }}>
            {b.kode_barang} — {b.nama_barang}: {b.jumlah_tiket} tiket · total {rp(b.total_biaya)}
          </p>
        ))}
      </div>

      {showForm && token && (
        <TicketForm
          token={token}
          items={items}
          onClose={() => setShowForm(false)}
          onSaved={(t) => {
            setShowForm(false);
            setNotice(`Tiket ${t.no_tiket} dibuka untuk ${t.kode_barang} — status barang: Dalam Perbaikan.`);
            load();
          }}
        />
      )}
    </AppShell>
  );
}

function TicketForm({ token, items, onClose, onSaved }: {
  token: string; items: Item[]; onClose: () => void; onSaved: (t: MaintenanceTicket) => void;
}) {
  const [vendors, setVendors] = useState<Vendor[]>([]);
  const [form, setForm] = useState({ item_id: 0, jenis: "perbaikan", vendor_id: 0, deskripsi: "", jadwal: "" });
  const [error, setError] = useState<string | null>(null);
  const [saving, setSaving] = useState(false);
  const set = (k: string, v: unknown) => setForm((f) => ({ ...f, [k]: v }));
  const item = items.find((i) => i.id === form.item_id);

  useEffect(() => { apiM3.vendors(token).then(setVendors).catch((e: Error) => setError(e.message)); }, [token]);

  async function submit(e: React.FormEvent) {
    e.preventDefault();
    // Validasi aplikasi berbahasa Indonesia (form noValidate).
    if (!form.item_id) { setError("barang wajib dipilih"); return; }
    setSaving(true); setError(null);
    try { onSaved(await apiM3.createTicket(token, form)); }
    catch (err) { setError(err instanceof Error ? err.message : "Gagal membuka tiket"); }
    finally { setSaving(false); }
  }

  return (
    <div className="modal-back">
      <form className="modal" onSubmit={submit} noValidate>
        <button type="button" className="modal-x" aria-label="Tutup" onClick={onClose}>×</button>
        <h3 style={{ marginTop: 0 }}>Buka Tiket Perawatan</h3>
        <p className="hint">Foto sebelum (kondisi awal) wajib diunggah dulu untuk barang yang dipilih.</p>
        {error && <div className="error">{error}</div>}
        <div className="field"><label htmlFor="t-item">Barang *</label>
          <select id="t-item" value={form.item_id} onChange={(e) => set("item_id", Number(e.target.value))}>
            <option value={0}>— pilih barang —</option>
            {items.filter((i) => i.status !== "Dihapuskan" && i.status !== "Dipinjam").map((i) => (
              <option key={i.id} value={i.id}>{i.kode} — {i.nama} ({i.status})</option>
            ))}
          </select></div>
        {item && (
          <EvidenceUpload token={token} refTipe="items" refId={item.kode} jenis="foto_sebelum" kodeAset={item.kode} label="Foto sebelum (kondisi awal)" wajib="wajib" />
        )}
        <div className="form-2col">
          <div className="field"><label htmlFor="t-jenis">Jenis *</label>
            <select id="t-jenis" value={form.jenis} onChange={(e) => set("jenis", e.target.value)}>
              {Object.entries(JENIS).map(([k, v]) => <option key={k} value={k}>{v}</option>)}
            </select></div>
          <div className="field"><label htmlFor="t-vendor">Vendor (Data Master)</label>
            <select id="t-vendor" value={form.vendor_id} onChange={(e) => set("vendor_id", Number(e.target.value))}>
              <option value={0}>— tanpa vendor —</option>
              {vendors.map((v) => <option key={v.id} value={v.id}>{v.nama} — {v.layanan}</option>)}
            </select></div>
          <div className="field"><label htmlFor="t-jadwal">Jadwal</label>
            <input id="t-jadwal" type="date" value={form.jadwal} onChange={(e) => set("jadwal", e.target.value)} /></div>
          <div className="field"><label htmlFor="t-desk">Deskripsi kerusakan / pekerjaan</label>
            <input id="t-desk" value={form.deskripsi} onChange={(e) => set("deskripsi", e.target.value)} /></div>
        </div>
        <div className="modal-actions">
          <button type="button" className="btn ghost" onClick={onClose}>Batal</button>
          <button className="btn" disabled={saving}>{saving ? "Menyimpan…" : "Buka Tiket"}</button>
        </div>
      </form>
    </div>
  );
}
