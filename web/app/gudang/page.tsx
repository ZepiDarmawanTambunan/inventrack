// Gudang (M2) — stok habis pakai + Penerimaan Barang Masuk (GR).
// Alur penerimaan: unggah bukti DULU (foto penerimaan & surat jalan wajib;
// foto kerusakan wajib bila ada penolakan) dengan ref nomor PO, lalu catat
// penerimaan. Habis pakai → stok naik sejumlah diterima baik. Aset baru →
// GR menjadi draf registrasi yang dilanjutkan ke pendaftaran aset.
"use client";

import { useCallback, useEffect, useState } from "react";
import AppShell from "@/components/AppShell";
import { useHak } from "@/lib/hak";
import EvidenceUpload from "@/components/EvidenceUpload";
import { BarisMemuat, Pager } from "@/components/Pager";
import { api, type GoodsReceipt, type Halaman, type Stock } from "@/lib/api";
import { useAuthStore } from "@/store/auth";


export default function GudangPage() {
  const { token, user } = useAuthStore();
  const [stocks, setStocks] = useState<Stock[]>([]);
  const [dataGR, setDataGR] = useState<Halaman<GoodsReceipt> | null>(null);
  const [halamanGR, setHalamanGR] = useState(1);
  const [memuatGR, setMemuatGR] = useState(true);
  const [error, setError] = useState<string | null>(null);
  const [notice, setNotice] = useState<string | null>(null);
  const [showForm, setShowForm] = useState(false);
  const { boleh } = useHak();
  const bolehTulis = boleh("receipts.create");

  const load = useCallback(() => {
    if (!token) return;
    api.stocks(token).then(setStocks).catch((e: Error) => setError(e.message));
    setMemuatGR(true);
    api.receiptsHalaman(token, halamanGR).then(setDataGR).catch((e: Error) => setError(e.message)).finally(() => setMemuatGR(false));
  }, [token, halamanGR]);
  useEffect(load, [load]);

  return (
    <AppShell>
      <div style={{ display: "flex", justifyContent: "space-between", alignItems: "start", flexWrap: "wrap", gap: 10 }}>
        <div>
          <h1>Gudang & Penerimaan</h1>
          <p className="page-sub">Stok barang habis pakai dan penerimaan barang masuk (GR) dari pembelian.</p>
        </div>
        {bolehTulis && <button className="btn" onClick={() => setShowForm(true)}>+ Catat Barang Masuk</button>}
      </div>
      {error && <div className="error">{error}</div>}
      {notice && <div className="ok-note">{notice}</div>}

      <div className="card" style={{ marginBottom: 14 }}>
        <h3 style={{ marginTop: 0 }}>Stok Habis Pakai</h3>
        <div className="table-wrap">
          <table>
            <thead><tr><th className="kol-kode">Kode</th><th>Nama</th><th>Gudang</th><th>Jumlah</th><th>Minimum</th><th>Status</th></tr></thead>
            <tbody>
              {stocks.map((s) => (
                <tr key={s.id}>
                  <td className="kol-kode">{s.kode}</td>
                  <td>{s.nama}</td><td>{s.gudang}</td>
                  <td>{s.jumlah} {s.satuan}</td><td>{s.minimum}</td>
                  <td>{s.jumlah < s.minimum ? <span className="badge">Menipis</span> : <span className="badge plain">Aman</span>}</td>
                </tr>
              ))}
            </tbody>
          </table>
        </div>
      </div>

      <div className="card">
        <h3 style={{ marginTop: 0 }}>Riwayat Penerimaan (GR)</h3>
        <div className="table-wrap">
          <table>
            <thead><tr><th className="kol-kode">No. GR</th><th>PO / Pengirim</th><th>Barang</th><th>Jenis</th><th>Dipesan</th><th>Diterima</th><th>Ditolak</th><th>Status PO</th><th>Aksi</th></tr></thead>
            <tbody>
              {memuatGR && <BarisMemuat colSpan={9} />}
              {!memuatGR && (dataGR?.daftar ?? []).map((g) => (
                <tr key={g.id}>
                  <td className="kol-kode">{g.no_gr}</td>
                  <td>{g.no_po}<br /><span className="hint">{g.pengirim}</span></td>
                  <td>{g.nama_barang}</td>
                  <td>{g.jenis === "aset_baru" ? "Aset baru" : "Habis pakai"}</td>
                  <td>{g.jumlah_dipesan}</td><td>{g.jumlah_diterima}</td><td>{g.jumlah_ditolak}</td>
                  <td><span className="badge">{g.status_po}</span>
                    {g.status_po === "Belum Tuntas" && <span className="hint"> · sisa {g.jumlah_sisa} menyusul</span>}</td>
                  <td>
                    {g.jenis === "aset_baru" && g.jumlah_terdaftar < g.jumlah_diterima && boleh("receipts.register") ? (
                      <RegisterButton token={token!} gr={g} onDone={(kode) => { setNotice(`Aset terdaftar dari ${g.no_gr}: ${kode} — status Menunggu Pelabelan.`); load(); }} onError={setError} />
                    ) : g.jenis === "aset_baru" ? <span className="hint">Terdaftar {g.jumlah_terdaftar}/{g.jumlah_diterima}</span> : <span className="hint">Stok bertambah</span>}
                  </td>
                </tr>
              ))}
              {!memuatGR && (dataGR?.total ?? 0) === 0 && <tr><td colSpan={9} className="hint">Belum ada penerimaan tercatat.</td></tr>}
            </tbody>
          </table>
        </div>
        {dataGR && (
          <Pager halaman={halamanGR} perHalaman={dataGR.per_halaman} total={dataGR.total} satuan="penerimaan" onUbah={setHalamanGR} />
        )}
      </div>

      {showForm && token && (
        <ReceiptForm token={token} stocks={stocks}
          onClose={() => setShowForm(false)}
          onSaved={(g) => { setShowForm(false); setNotice(`Penerimaan ${g.no_gr} tercatat — status PO: ${g.status_po}${g.jenis === "aset_baru" ? " (draf registrasi siap dilanjutkan)" : ""}.`); load(); }} />
      )}
    </AppShell>
  );
}

function ReceiptForm({ token, stocks, onClose, onSaved }: {
  token: string; stocks: Stock[]; onClose: () => void; onSaved: (g: GoodsReceipt) => void;
}) {
  const [form, setForm] = useState({
    no_po: "", pengirim: "", nama_barang: "", kategori: "Elektronik & IT",
    jenis: "habis_pakai", kode_stok: "", gudang_kode: "gudang-pusat",
    jumlah_dipesan: 0, jumlah_diterima: 0, jumlah_ditolak: 0, catatan: "",
  });
  const [error, setError] = useState<string | null>(null);
  const [saving, setSaving] = useState(false);
  const set = (k: string, v: unknown) => setForm((f) => ({ ...f, [k]: v }));

  async function submit(e: React.FormEvent) {
    e.preventDefault();
    // Validasi aplikasi berbahasa Indonesia (form noValidate) — lihat
    // pola yang sama di formulir Tambah Barang; server penegak akhir.
    if (form.no_po.trim() === "") { setError("nomor PO wajib diisi"); return; }
    if (form.nama_barang.trim() === "") { setError("nama barang wajib diisi"); return; }
    setSaving(true); setError(null);
    try { onSaved(await api.createReceipt(token, form)); }
    catch (err) { setError(err instanceof Error ? err.message : "Gagal menyimpan"); }
    finally { setSaving(false); }
  }

  return (
    <div className="modal-back">
      <form className="modal" onSubmit={submit} noValidate>
        <button type="button" className="modal-x" aria-label="Tutup" onClick={onClose}>×</button>
        <h3 style={{ marginTop: 0 }}>Catat Barang Masuk (Penerimaan)</h3>
        <p className="hint">Khusus barang <b>baru</b> hasil pembelian/pengiriman. Unggah buktinya dulu — foto penerimaan & surat jalan wajib sebelum menyimpan.</p>
        {error && <div className="error">{error}</div>}
        <div className="form-2col">
          <div className="field"><label htmlFor="gr-po">Nomor PO *</label>
            <input id="gr-po" value={form.no_po} onChange={(e) => set("no_po", e.target.value)} placeholder="cth. PO-2026-118" /></div>
          <div className="field"><label htmlFor="gr-dari">Pengirim / Vendor</label>
            <input id="gr-dari" value={form.pengirim} onChange={(e) => set("pengirim", e.target.value)} /></div>
          <div className="field"><label htmlFor="gr-nama">Nama barang *</label>
            <input id="gr-nama" value={form.nama_barang} onChange={(e) => set("nama_barang", e.target.value)} /></div>
          <div className="field"><label htmlFor="gr-jenis">Jenis penerimaan</label>
            <select id="gr-jenis" value={form.jenis} onChange={(e) => set("jenis", e.target.value)}>
              <option value="habis_pakai">Habis pakai → tambah stok</option>
              <option value="aset_baru">Aset baru → draf registrasi</option>
            </select></div>
          {form.jenis === "habis_pakai" ? (
            <div className="field"><label htmlFor="gr-stok">Jenis stok tujuan</label>
              <select id="gr-stok" value={form.kode_stok} onChange={(e) => set("kode_stok", e.target.value)}>
                <option value="">— pilih stok —</option>
                {stocks.map((s) => <option key={s.kode} value={s.kode}>{s.kode} — {s.nama}</option>)}
              </select></div>
          ) : (
            <div className="field"><label htmlFor="gr-kat">Kategori aset</label>
              <input id="gr-kat" value={form.kategori} onChange={(e) => set("kategori", e.target.value)} /></div>
          )}
          <div className="field"><label htmlFor="gr-gudang">Gudang tujuan</label>
            <select id="gr-gudang" value={form.gudang_kode} onChange={(e) => set("gudang_kode", e.target.value)}>
              <option value="gudang-pusat">Gudang Pusat</option><option value="gudang-it">Gudang IT</option>
            </select></div>
          <div className="field"><label htmlFor="gr-dipesan">Jumlah dipesan</label>
            <input id="gr-dipesan" type="number" min={0} value={form.jumlah_dipesan} onChange={(e) => set("jumlah_dipesan", Number(e.target.value))} /></div>
          <div className="field"><label htmlFor="gr-diterima">Diterima baik</label>
            <input id="gr-diterima" type="number" min={0} value={form.jumlah_diterima} onChange={(e) => set("jumlah_diterima", Number(e.target.value))} /></div>
          <div className="field"><label htmlFor="gr-ditolak">Ditolak (rusak/salah)</label>
            <input id="gr-ditolak" type="number" min={0} value={form.jumlah_ditolak} onChange={(e) => set("jumlah_ditolak", Number(e.target.value))} /></div>
        </div>
        <p className="hint">Diterima + ditolak kurang dari dipesan = penerimaan sebagian; sisanya tercatat menyusul (PO Belum Tuntas).</p>
        <EvidenceUpload token={token} refTipe="goods_receipts" refId={form.no_po} jenis="foto_penerimaan" label="Foto penerimaan barang" wajib="wajib" />
        <EvidenceUpload token={token} refTipe="goods_receipts" refId={form.no_po} jenis="surat_jalan" label="Surat jalan (foto/PDF)" wajib="wajib" />
        {form.jumlah_ditolak > 0 && (
          <EvidenceUpload token={token} refTipe="goods_receipts" refId={form.no_po} jenis="foto_kerusakan" label="Foto kerusakan barang ditolak" wajib="wajib-bersyarat" />
        )}
        <div className="modal-actions">
          <button type="button" className="btn ghost" onClick={onClose}>Batal</button>
          <button className="btn" disabled={saving}>{saving ? "Menyimpan…" : "Simpan Penerimaan"}</button>
        </div>
      </form>
    </div>
  );
}

// Lanjutkan draf registrasi GR menjadi aset terdaftar — data penerimaan
// terbawa; petugas hanya melengkapi penempatan & penanggung jawab.
function RegisterButton({ token, gr, onDone, onError }: {
  token: string; gr: GoodsReceipt; onDone: (kode: string) => void; onError: (m: string) => void;
}) {
  const [busy, setBusy] = useState(false);
  async function go() {
    setBusy(true);
    try {
      const item = await api.registerReceipt(token, gr.id, {
        nama: gr.nama_barang, kategori: gr.kategori, lokasi_kode: gr.gudang_kode,
        penanggung_jawab: "Unit Umum", kondisi: "Baik", nilai_perolehan: 0,
        tahun_perolehan: new Date().getFullYear(), keadaan_seri: "tidak",
      });
      onDone(item.kode);
    } catch (e) {
      onError(e instanceof Error ? e.message : "Gagal mendaftarkan");
    } finally { setBusy(false); }
  }
  return <button className="btn small" disabled={busy} onClick={go}>{busy ? "…" : "Daftarkan Aset"}</button>;
}
