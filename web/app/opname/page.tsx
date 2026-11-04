// Audit / Stock Opname (M4) — sesi opname berstatus DRAF yang
// tersimpan & dapat dilanjutkan petugas/shift lain, daftar periksa per
// barang dengan gerbang foto lokasi kosong, finalisasi menerbitkan
// Berita Acara Opname, dan selisih menjadi tindak lanjut persetujuan.
"use client";

import { useCallback, useEffect, useState } from "react";
import AppShell from "@/components/AppShell";
import { useHak } from "@/lib/hak";
import EvidenceUpload from "@/components/EvidenceUpload";
import { BarisMemuat, Pager } from "@/components/Pager";
import { api, apiM4, bukaCetak, type Halaman, type LocationOption, type OpnameSession } from "@/lib/api";
import { useAuthStore } from "@/store/auth";

const HASIL = ["Ditemukan", "Tidak Ditemukan", "Selisih Kondisi"];

export default function OpnamePage() {
  const { token, user } = useAuthStore();
  const [data, setData] = useState<Halaman<OpnameSession> | null>(null);
  const [halaman, setHalaman] = useState(1);
  const [memuat, setMemuat] = useState(true);
  const [detail, setDetail] = useState<OpnameSession | null>(null);
  const [locations, setLocations] = useState<LocationOption[]>([]);
  const [units, setUnits] = useState<{ id: number; nama: string }[]>([]);
  const [form, setForm] = useState({ judul: "", cakupan_tipe: "lokasi", cakupan_lokasi_kode: "", cakupan_unit_id: 0, tanggal: "" });
  const [marks, setMarks] = useState<Record<number, { hasil: string; kondisi: string; catatan: string }>>({});
  const [error, setError] = useState<string | null>(null);
  const [notice, setNotice] = useState<string | null>(null);
  const [sibuk, setSibuk] = useState(false); // finalisasi/tandai sedang berjalan (cegah klik ganda)
  const { boleh: izin } = useHak();
  const boleh = izin("opname.create");
  const bolehTandai = izin("opname.mark");

  const load = useCallback(() => {
    if (!token) return;
    setMemuat(true);
    apiM4.opnameSessionsHalaman(token, "", halaman).then(setData).catch((e: Error) => setError(e.message)).finally(() => setMemuat(false));
  }, [token, halaman]);
  useEffect(load, [load]);

  useEffect(() => {
    if (!token) return;
    api.locations(token).then(setLocations).catch((e: Error) => setError(e.message));
    apiM4.master(token).then((m) => setUnits(m.unit_kerja)).catch((e: Error) => setError(e.message));
  }, [token]);

  async function buatSesi(e: React.FormEvent) {
    e.preventDefault();
    if (!token) return;
    // Validasi aplikasi berbahasa Indonesia (form noValidate).
    if (form.cakupan_tipe === "lokasi" && form.cakupan_lokasi_kode === "") { setError("lokasi cakupan wajib dipilih"); return; }
    if (form.cakupan_tipe === "unit" && !form.cakupan_unit_id) { setError("unit kerja cakupan wajib dipilih"); return; }
    setError(null);
    try {
      const payload: Record<string, unknown> = { ...form };
      if (form.cakupan_tipe !== "unit") delete payload.cakupan_unit_id;
      if (form.cakupan_tipe !== "lokasi") delete payload.cakupan_lokasi_kode;
      const s = await apiM4.createOpname(token, payload);
      setNotice(`Sesi ${s.no_opname} dibuat (DRAF) — ${s.ringkasan?.total ?? 0} barang dalam daftar periksa.`);
      setDetail(s);
      load();
    } catch (err) {
      setError(err instanceof Error ? err.message : "Gagal membuat sesi");
    }
  }

  async function buka(id: number) {
    if (!token) return;
    try {
      setDetail(await apiM4.opname(token, id));
    } catch (err) {
      setError(err instanceof Error ? err.message : "Gagal membuka sesi");
    }
  }

  async function tandai(itemId: number) {
    if (!token || !detail || sibuk) return;
    const m = marks[itemId];
    if (!m?.hasil) return;
    setSibuk(true);
    setError(null);
    try {
      const s = await apiM4.markOpname(token, detail.id, {
        item_id: itemId, hasil: m.hasil, kondisi_ditemukan: m.kondisi || "", catatan: m.catatan || "",
      });
      setDetail(s);
      load();
    } catch (err) {
      setError(err instanceof Error ? err.message : "Gagal menandai");
    } finally {
      setSibuk(false);
    }
  }

  async function finalisasi() {
    if (!token || !detail || sibuk) return;
    if (!confirm("Finalisasi sesi opname ini? Berita Acara Opname terbit dan sesi terkunci — hasil pemeriksaan tidak dapat diubah lagi.")) return;
    setSibuk(true);
    setError(null);
    try {
      const s = await apiM4.finalizeOpname(token, detail.id);
      setNotice(
        `Berita Acara Opname ${s.no_ba_opname} terbit.` +
          (s.tindak_lanjut?.length ? ` Tindak lanjut selisih: ${s.tindak_lanjut.join(", ")}.` : " Tidak ada selisih.")
      );
      setDetail(s);
      load();
    } catch (err) {
      setError(err instanceof Error ? err.message : "Finalisasi gagal");
    } finally {
      setSibuk(false);
    }
  }

  const setMark = (itemId: number, k: "hasil" | "kondisi" | "catatan", v: string) =>
    setMarks((prev) => {
      const cur = { ...(prev[itemId] ?? { hasil: "", kondisi: "", catatan: "" }) };
      cur[k] = v;
      return { ...prev, [itemId]: cur };
    });

  return (
    <AppShell>
      <h1>Audit / Stock Opname</h1>
      <p className="page-sub">
        Sesi DRAF tersimpan di sistem — pekerjaan yang terputus dapat dilanjutkan petugas atau shift lain.
        Barang yang tidak ditemukan wajib dibuktikan foto lokasi kosong; selisih menjadi usulan penghapusan lewat persetujuan berjenjang.
      </p>
      {error && <div className="error">{error}</div>}
      {notice && <div className="ok-note">{notice}</div>}

      {boleh && (
        <form className="card" style={{ marginBottom: 14 }} onSubmit={buatSesi} noValidate>
          <h3 style={{ marginTop: 0 }}>Buat Sesi Opname Baru</h3>
          <div className="form-2col">
            <div className="field"><label htmlFor="op-judul">Judul sesi</label>
              <input id="op-judul" value={form.judul} onChange={(e) => setForm({ ...form, judul: e.target.value })} placeholder="cth. Opname Gudang Pusat — Oktober" /></div>
            <div className="field"><label htmlFor="op-tgl">Tanggal audit</label>
              <input id="op-tgl" type="date" value={form.tanggal} onChange={(e) => setForm({ ...form, tanggal: e.target.value })} /></div>
            <div className="field"><label htmlFor="op-cak">Cakupan</label>
              <select id="op-cak" value={form.cakupan_tipe} onChange={(e) => setForm({ ...form, cakupan_tipe: e.target.value })}>
                <option value="lokasi">Per lokasi</option>
                <option value="unit">Per unit kerja</option>
                <option value="semua">Semua barang</option>
              </select></div>
            {form.cakupan_tipe === "lokasi" && (
              <div className="field"><label htmlFor="op-lok">Lokasi</label>
                <select id="op-lok" value={form.cakupan_lokasi_kode} onChange={(e) => setForm({ ...form, cakupan_lokasi_kode: e.target.value })}>
                  <option value="">— pilih lokasi —</option>
                  {locations.map((l) => <option key={l.kode} value={l.kode}>{l.nama} ({l.jenis})</option>)}
                </select></div>
            )}
            {form.cakupan_tipe === "unit" && (
              <div className="field"><label htmlFor="op-unit">Unit kerja</label>
                <select id="op-unit" value={form.cakupan_unit_id} onChange={(e) => setForm({ ...form, cakupan_unit_id: Number(e.target.value) })}>
                  <option value={0}>— pilih unit —</option>
                  {units.map((u) => <option key={u.id} value={u.id}>{u.nama}</option>)}
                </select></div>
            )}
          </div>
          <button className="btn">Buat Sesi (DRAF)</button>
        </form>
      )}

      <div className="card" style={{ marginBottom: 14 }}>
        <h3 style={{ marginTop: 0 }}>Daftar Sesi</h3>
        <div className="table-wrap"><table>
          <thead><tr><th className="kol-kode">No Sesi</th><th>Judul</th><th>Tanggal</th><th>Pemimpin</th><th>Status</th><th>Progress</th><th>Selisih</th><th>Aksi</th></tr></thead>
          <tbody>
            {memuat && <BarisMemuat colSpan={8} />}
            {!memuat && (data?.daftar ?? []).map((s) => (
              <tr key={s.id}>
                <td className="kol-kode">{s.no_opname}</td>
                <td>{s.judul}</td>
                <td>{s.tanggal}</td>
                <td>{s.pemimpin}</td>
                <td><span className="badge">{s.status}</span>{s.no_ba_opname && <><br /><span className="hint">{s.no_ba_opname}</span></>}</td>
                <td>{s.ringkasan ? `${s.ringkasan.sudah_dicek}/${s.ringkasan.total}` : "—"}</td>
                <td>{s.ringkasan?.total_selisih ?? 0}</td>
                <td style={{ whiteSpace: "nowrap" }}>
                  <button className="btn ghost small" onClick={() => buka(s.id)}>Buka</button>{" "}
                  {s.no_ba_opname && (
                    <button className="btn ghost small" onClick={() => token && bukaCetak(token, `/opname/${s.id}/print`).catch((e: Error) => setError(e.message))}>Cetak BA</button>
                  )}
                </td>
              </tr>
            ))}
            {!memuat && (data?.total ?? 0) === 0 && <tr><td colSpan={8} className="hint">Belum ada sesi opname.</td></tr>}
          </tbody>
        </table></div>
        {data && (
          <Pager halaman={halaman} perHalaman={data.per_halaman} total={data.total} satuan="sesi" onUbah={setHalaman} />
        )}
      </div>

      {detail && token && (
        <div className="card">
          <div style={{ display: "flex", justifyContent: "space-between", flexWrap: "wrap", gap: 10 }}>
            <h3 style={{ margin: 0 }}>Daftar Periksa — {detail.no_opname} ({detail.status})</h3>
            {detail.status === "Draf" && izin("opname.finalize") && (
              <button className="btn" disabled={sibuk} onClick={finalisasi}>{sibuk ? "Memproses…" : "Finalisasi & Terbitkan BA Opname"}</button>
            )}
          </div>
          <p className="hint">
            Sudah dicek {detail.ringkasan?.sudah_dicek ?? 0} dari {detail.ringkasan?.total ?? 0} · Ditemukan {detail.ringkasan?.ditemukan ?? 0} ·
            Tidak ditemukan {detail.ringkasan?.tidak_ditemukan ?? 0} · Selisih kondisi {detail.ringkasan?.selisih_kondisi ?? 0}
            {detail.tindak_lanjut?.length ? <> · Tindak lanjut: {detail.tindak_lanjut.join(", ")}</> : null}
          </p>
          <div className="table-wrap"><table>
            <thead><tr><th className="kol-kode">Kode</th><th>Barang</th><th>Lokasi Tercatat</th><th>Hasil Saat Ini</th><th>Diperiksa Oleh</th>{detail.status === "Draf" && bolehTandai && <th>Tandai Hasil</th>}</tr></thead>
            <tbody>
              {(detail.daftar_periksa || []).map((r) => {
                const m = marks[r.item_id] || { hasil: "", kondisi: "", catatan: "" };
                return (
                  <tr key={r.id}>
                    <td className="kol-kode">{r.kode_barang}</td>
                    <td>{r.nama_barang}</td>
                    <td>{r.lokasi_kode}</td>
                    <td><span className="badge">{r.hasil}</span>{r.kondisi_ditemukan && <><br /><span className="hint">kondisi: {r.kondisi_ditemukan}</span></>}</td>
                    <td>{r.diperiksa_oleh || "—"}</td>
                    {detail.status === "Draf" && bolehTandai && (
                      <td>
                        <div style={{ display: "flex", gap: 6, flexWrap: "wrap", alignItems: "end" }}>
                          <select aria-label="Hasil periksa" value={m.hasil} onChange={(e) => setMark(r.item_id, "hasil", e.target.value)}>
                            <option value="">— hasil —</option>
                            {HASIL.map((x) => <option key={x} value={x}>{x}</option>)}
                          </select>
                          <input aria-label="Kondisi ditemukan" placeholder="Kondisi ditemukan" value={m.kondisi}
                            onChange={(e) => setMark(r.item_id, "kondisi", e.target.value)} style={{ width: 130 }} />
                          <button className="btn small" disabled={sibuk} onClick={() => tandai(r.item_id)}>Tandai</button>
                        </div>
                        <div style={{ display: "flex", gap: 10, flexWrap: "wrap", marginTop: 6 }}>
                          <EvidenceUpload token={token} refTipe="opname" refId={detail.no_opname} jenis="foto_lokasi_kosong" kodeAset={r.kode_barang} label="Foto lokasi kosong" wajib="wajib-bersyarat" />
                          <EvidenceUpload token={token} refTipe="opname" refId={detail.no_opname} jenis="foto_temuan_opname" kodeAset={r.kode_barang} label="Foto temuan" />
                        </div>
                      </td>
                    )}
                  </tr>
                );
              })}
            </tbody>
          </table></div>
        </div>
      )}
    </AppShell>
  );
}
