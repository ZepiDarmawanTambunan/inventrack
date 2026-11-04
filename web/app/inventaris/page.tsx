// Data Inventaris — tabel + pencarian/filter (kategori, status) dari
// GET /api/v1/items, dan form Tambah Barang Lama (POST /api/v1/items).
// Gerbang bukti mengikuti aturan backend: foto keseluruhan wajib; foto
// nameplate wajib hanya bila barang bernomor seri.
"use client";

import { useCallback, useEffect, useState } from "react";
import AppShell from "@/components/AppShell";
import { BarisMemuat, Pager } from "@/components/Pager";
import { api, rp, type Evidence, type Halaman, type Item, type LocationOption } from "@/lib/api";
import { useAuthStore } from "@/store/auth";
import { useHak } from "@/lib/hak";
import { useDebounce } from "@/lib/useDebounce";

const STATUS = ["Digunakan", "Tersedia", "Dipinjam", "Perbaikan", "Disimpan", "Menunggu Pelabelan"];

export default function InventarisPage() {
  const { token, user } = useAuthStore();
  const { boleh } = useHak();
  const [data, setData] = useState<Halaman<Item> | null>(null);
  const [halaman, setHalaman] = useState(1);
  const [memuat, setMemuat] = useState(true);
  const [q, setQ] = useState("");
  const [kategori, setKategori] = useState("");
  const [status, setStatus] = useState("");
  const [lokasi, setLokasi] = useState("");
  const [categories, setCategories] = useState<{ id: number; nama: string }[]>([]);
  const [locations, setLocations] = useState<LocationOption[]>([]);
  const [error, setError] = useState<string | null>(null);
  const [showForm, setShowForm] = useState(false);
  const [detail, setDetail] = useState<Item | null>(null);
  const [gallery, setGallery] = useState<Evidence[]>([]);
  const [notice, setNotice] = useState<string | null>(null);

  // Filter awal dari tautan Denah & Ruangan (?lokasi=kode ruangan/gudang).
  useEffect(() => {
    const l = new URLSearchParams(window.location.search).get("lokasi");
    if (l) setLokasi(l);
  }, []);

  // Pencarian ditunda 300 ms (useDebounce): sebelumnya SETIAP
  // ketikan memicu satu request — terukur 18 request untuk 9
  // huruf. Daftar kini terpaginasi di server (25/halaman).
  const qStabil = useDebounce(q);
  const load = useCallback(() => {
    if (!token) return;
    setMemuat(true);
    api
      .itemsHalaman(token, { q: qStabil, kategori, status, lokasi }, halaman)
      .then(setData)
      .catch((e: Error) => setError(e.message))
      .finally(() => setMemuat(false));
  }, [token, qStabil, kategori, status, lokasi, halaman]);

  useEffect(load, [load]);

  useEffect(() => {
    if (!token) return;
    api.categories(token).then(setCategories).catch((e: Error) => setError(e.message));
    api.locations(token).then(setLocations).catch((e: Error) => setError(e.message));
  }, [token]);

  return (
    <AppShell>
      <div style={{ display: "flex", justifyContent: "space-between", alignItems: "start", flexWrap: "wrap", gap: 10 }}>
        <div>
          <h1>Data Inventaris</h1>
          <p className="page-sub">Seluruh barang tercatat beserta lokasi & penanggung jawabnya.</p>
        </div>
        {boleh("items.create") && (
          <button className="btn" onClick={() => setShowForm(true)}>+ Tambah Barang Lama</button>
        )}
      </div>

      {error && <div className="error">{error}</div>}
      {notice && <div className="ok-note">{notice}</div>}

      <div className="card" style={{ marginBottom: 14 }}>
        <div className="toolbar">
          <div className="field">
            <label htmlFor="q">Pencarian</label>
            <input id="q" placeholder="Nama, kode, merk, penanggung jawab…" value={q} onChange={(e) => { setQ(e.target.value); setHalaman(1); }} />
          </div>
          <div className="field">
            <label htmlFor="fkat">Kategori</label>
            <select id="fkat" value={kategori} onChange={(e) => { setKategori(e.target.value); setHalaman(1); }}>
              <option value="">Semua kategori</option>
              {categories.map((c) => <option key={c.id} value={c.nama}>{c.nama}</option>)}
            </select>
          </div>
          <div className="field">
            <label htmlFor="fstatus">Status</label>
            <select id="fstatus" value={status} onChange={(e) => { setStatus(e.target.value); setHalaman(1); }}>
              <option value="">Semua status</option>
              {STATUS.map((s) => <option key={s} value={s}>{s}</option>)}
            </select>
          </div>
          <div className="field">
            <label htmlFor="flokasi">Lokasi</label>
            <select id="flokasi" value={lokasi} onChange={(e) => { setLokasi(e.target.value); setHalaman(1); }}>
              <option value="">Semua lokasi</option>
              {locations.map((l) => <option key={l.kode} value={l.kode}>{l.nama}</option>)}
            </select>
          </div>
        </div>
        <div className="table-wrap">
          <table>
            <thead>
              <tr><th className="kol-kode">Kode</th><th>Barang</th><th>Kategori</th><th>Lokasi / Unit</th><th>Penanggung Jawab</th><th>Kondisi</th><th>Status</th><th>Nilai Buku</th><th></th></tr>
            </thead>
            <tbody>
              {memuat && <BarisMemuat colSpan={9} />}
              {!memuat && (data?.daftar ?? []).map((i) => (
                <tr key={i.id}>
                  <td className="kol-kode">{i.kode}</td>
                  <td><b>{i.nama}</b><br /><span className="hint">{i.merk}</span></td>
                  <td>{i.kategori}</td>
                  <td>{i.lokasi}<br /><span className="hint">{i.unit_kerja}</span></td>
                  <td>{i.penanggung_jawab}</td>
                  <td>{i.kondisi}</td>
                  <td><span className="badge">{i.status}</span></td>
                  <td>{rp(i.nilai_buku)}</td>
                  <td><button className="btn ghost small" onClick={() => { setDetail(i); if (token) api.evidenceByAsset(token, i.kode).then(setGallery).catch(() => setGallery([])); }}>Detail</button></td>
                </tr>
              ))}
              {!memuat && (data?.total ?? 0) === 0 && (
                <tr><td colSpan={9} className="hint">Tidak ada barang yang cocok dengan filter.</td></tr>
              )}
            </tbody>
          </table>
        </div>
        <p className="hint">Menampilkan {(data?.daftar ?? []).length} dari {data?.total ?? 0} barang{user && (user.peran === "Admin Unit" || user.peran === "Pegawai") ? " dalam cakupan unit Anda" : ""}.</p>
        {data && (
          <Pager halaman={halaman} perHalaman={data.per_halaman} total={data.total} satuan="barang" onUbah={setHalaman} />
        )}
      </div>

      {detail && (
        <div className="modal-back">
          <div className="modal">
            <button type="button" className="modal-x" aria-label="Tutup" onClick={() => setDetail(null)}>×</button>
            <h3 style={{ marginTop: 0 }}>Detail Barang — {detail.kode}</h3>
            <p><b>{detail.nama}</b> · {detail.kategori} · {detail.merk}</p>
            <p className="hint">Lokasi: {detail.lokasi} ({detail.unit_kerja}) · Penanggung jawab: {detail.penanggung_jawab} · Status: {detail.status} · Nilai buku: {rp(detail.nilai_buku)}</p>
            {detail.gr_ref && <p className="hint">Berasal dari penerimaan: <b>{detail.gr_ref}</b></p>}
            <h4>Galeri Bukti Kronologis</h4>
            {gallery.length === 0 && <p className="hint">Belum ada bukti terunggah untuk barang ini.</p>}
            {gallery.map((e) => (
              <div key={e.id} style={{ fontSize: 13, padding: "6px 0", borderBottom: "1px solid var(--line)" }}>
                <b>{e.jenis}</b> — {e.nama_berkas}<br /><span className="hint">Watermark: {e.watermark}</span>
              </div>
            ))}
            <div className="modal-actions">
              <button className="btn ghost" onClick={() => setDetail(null)}>Tutup</button>
            </div>
          </div>
        </div>
      )}

      {showForm && token && (
        <TambahBarangForm
          token={token}
          categories={categories}
          locations={locations}
          onClose={() => setShowForm(false)}
          onSaved={(item) => {
            setShowForm(false);
            setNotice(`Barang tersimpan: ${item.kode} — ${item.nama} (status: ${item.status}).`);
            load();
          }}
        />
      )}
    </AppShell>
  );
}

// Form tambah barang LAMA (fisik sudah ada di lokasi). Barang baru hasil
// pembelian masuk lewat Penerimaan Barang Masuk — modul M2.
function TambahBarangForm({
  token, categories, locations, onClose, onSaved,
}: {
  token: string;
  categories: { id: number; nama: string }[];
  locations: LocationOption[];
  onClose: () => void;
  onSaved: (item: Item) => void;
}) {
  const [form, setForm] = useState({
    nama: "", kategori: "Elektronik & IT", merk: "", lokasi_kode: "",
    penanggung_jawab: "", kondisi: "Baik", nilai_perolehan: 0, tahun_perolehan: 2024,
    keadaan_seri: "ya", nomor_seri: "", foto_keseluruhan: false, foto_nameplate: false,
    status_faktur: "kemudian",
  });
  const [error, setError] = useState<string | null>(null);
  const [saving, setSaving] = useState(false);
  const set = (k: string, v: unknown) => setForm((f) => ({ ...f, [k]: v }));

  async function submit(e: React.FormEvent) {
    e.preventDefault();
    // Validasi sisi aplikasi (form memakai noValidate): pesan Bahasa
    // Indonesia yang menunjuk kolom, meniru pesan server — gelembung
    // bawaan browser berbahasa Inggris tidak lagi muncul. Server tetap
    // penegak akhir untuk semua aturan ini.
    if (form.nama.trim() === "") { setError("nama barang wajib diisi"); return; }
    if (form.lokasi_kode === "") { setError("lokasi penempatan wajib dipilih"); return; }
    setSaving(true);
    setError(null);
    try {
      const item = await api.createItem(token, form);
      onSaved(item);
    } catch (err) {
      setError(err instanceof Error ? err.message : "Gagal menyimpan");
    } finally {
      setSaving(false);
    }
  }

  return (
    <div className="modal-back">
      <form className="modal" onSubmit={submit} noValidate>
        <button type="button" className="modal-x" aria-label="Tutup" onClick={onClose}>×</button>
        <h3 style={{ marginTop: 0 }}>Tambah Barang — Barang Lama</h3>
        <p className="hint">Khusus barang lama / inventarisasi awal yang fisiknya sudah ada di lokasi. Kode inventaris dibuat otomatis; status awal: Menunggu Pelabelan.</p>
        {error && <div className="error">{error}</div>}
        <div className="field">
          <label htmlFor="tb-nama">Nama barang *</label>
          <input id="tb-nama" value={form.nama} onChange={(e) => set("nama", e.target.value)} placeholder="cth. Laptop Lenovo ThinkPad T14" />
        </div>
        <div className="form-2col">
          <div className="field">
            <label htmlFor="tb-kat">Kategori</label>
            <select id="tb-kat" value={form.kategori} onChange={(e) => set("kategori", e.target.value)}>
              {categories.map((c) => <option key={c.id} value={c.nama}>{c.nama}</option>)}
            </select>
          </div>
          <div className="field">
            <label htmlFor="tb-merk">Merk / Tipe</label>
            <input id="tb-merk" value={form.merk} onChange={(e) => set("merk", e.target.value)} />
          </div>
          <div className="field">
            <label htmlFor="tb-lok">Lokasi penempatan</label>
            <select id="tb-lok" value={form.lokasi_kode} onChange={(e) => set("lokasi_kode", e.target.value)}>
              <option value="">— pilih lokasi —</option>
              {locations.map((l) => <option key={l.kode} value={l.kode}>{l.nama} · {l.unit_kerja}</option>)}
            </select>
          </div>
          <div className="field">
            <label htmlFor="tb-pj">Penanggung jawab</label>
            <input id="tb-pj" value={form.penanggung_jawab} onChange={(e) => set("penanggung_jawab", e.target.value)} />
          </div>
          <div className="field">
            <label htmlFor="tb-nilai">Nilai perolehan (Rp)</label>
            <input id="tb-nilai" type="number" min={0} value={form.nilai_perolehan} onChange={(e) => set("nilai_perolehan", Number(e.target.value))} />
          </div>
          <div className="field">
            <label htmlFor="tb-tahun">Tahun perolehan</label>
            <input id="tb-tahun" type="number" value={form.tahun_perolehan} onChange={(e) => set("tahun_perolehan", Number(e.target.value))} />
          </div>
          <div className="field">
            <label htmlFor="tb-seri">Nomor seri pabrik</label>
            <input id="tb-seri" value={form.nomor_seri} onChange={(e) => set("nomor_seri", e.target.value)} placeholder="Kosongkan bila tidak ada" />
          </div>
          <div className="field">
            <label htmlFor="tb-kseri">Keadaan nomor seri</label>
            <select id="tb-kseri" value={form.keadaan_seri} onChange={(e) => set("keadaan_seri", e.target.value)}>
              <option value="ya">Ada nameplate / nomor seri</option>
              <option value="rusak">Ada, tapi rusak / tidak terbaca</option>
              <option value="tidak">Tidak ada (furnitur / ATK)</option>
            </select>
          </div>
        </div>
        <div className="field">
          <label className="check">
            <input type="checkbox" checked={form.foto_keseluruhan} onChange={(e) => set("foto_keseluruhan", e.target.checked)} />
            <span>Foto keseluruhan barang sudah diambil <b>(wajib)</b></span>
          </label>
        </div>
        <div className="field">
          <label className="check">
            <input type="checkbox" checked={form.foto_nameplate} onChange={(e) => set("foto_nameplate", e.target.checked)} />
            <span>Foto nomor seri pabrik (nameplate) sudah diambil <b>(wajib bila bernomor seri)</b></span>
          </label>
        </div>
        <p className="hint">Untuk jalur barang lama ini bukti dicatat sebagai penanda petugas (perilaku M1 yang dipertahankan); unggahan berkas bukti asli dipakai pada alur M2 (penerimaan, BAST, label, peminjaman). Foto label aset tidak diminta di sini — label baru ada setelah barang tersimpan.</p>
        <div className="modal-actions">
          <button type="button" className="btn ghost" onClick={onClose}>Batal</button>
          <button className="btn" disabled={saving}>{saving ? "Menyimpan…" : "Simpan Barang"}</button>
        </div>
      </form>
    </div>
  );
}
