// Data Master (M4) — CRUD data acuan: kategori, unit kerja, vendor,
// jenis stok, gedung, lantai, ruangan, gudang, dan zona/rak. Pola
// prototipe: HAPUS BERPENGAMAN — data yang masih dipakai (barang,
// pengguna, tiket, stok) ditolak backend dengan alasan yang jelas.
// Tulis hanya untuk Owner & Admin Inventaris.
"use client";

import { useCallback, useEffect, useState } from "react";
import AppShell from "@/components/AppShell";
import { useHak } from "@/lib/hak";
import { apiM4, type MasterData } from "@/lib/api";
import { useAuthStore } from "@/store/auth";

type FieldDef = { key: string; label: string; type?: "text" | "number" | "select"; options?: { value: string; label: string }[]; numeric?: boolean };
type Row = Record<string, string | number | undefined>;


function MasterSection({
  title, slug, rows, fields, display, onChanged, boleh, prefill,
}: {
  title: string;
  slug: string;
  rows: Row[];
  fields: FieldDef[];
  display: (r: Row) => string;
  onChanged: () => void;
  boleh: boolean;
  prefill?: (r: Row) => Row;
}) {
  const { token } = useAuthStore();
  const [form, setForm] = useState<Row>({});
  const [editId, setEditId] = useState<number | null>(null);
  const [msg, setMsg] = useState<string | null>(null);
  const [err, setErr] = useState<string | null>(null);

  async function simpan(e: React.FormEvent) {
    e.preventDefault();
    if (!token) return;
    setErr(null); setMsg(null);
    const payload: Record<string, unknown> = {};
    for (const f of fields) {
      const v = form[f.key];
      if (f.type === "number") {
        payload[f.key] = Number(v || 0);
      } else if (f.type === "select" && f.numeric) {
        // Select numerik: nilai <select> selalu string di DOM — kirim
        // sebagai number, dan pilihan kosong sebagai null. Dulu string
        // diteruskan apa adanya sehingga binding JSON backend menolak
        // 400 "body JSON tidak valid" (Unit Kerja pertama, Gudang,
        // Lantai, Ruangan — temuan simulasi siklus hidup 2026-10-30).
        payload[f.key] = v === "" || v === undefined || v === null ? null : Number(v);
      } else {
        payload[f.key] = v ?? "";
      }
    }
    try {
      await apiM4.saveMaster(token, slug, payload, editId ?? undefined);
      setMsg(`${title} tersimpan.`);
      setForm({}); setEditId(null);
      onChanged();
    } catch (e2) {
      setErr(e2 instanceof Error ? e2.message : "Gagal menyimpan");
    }
  }

  async function hapus(r: Row) {
    if (!token) return;
    if (!confirm(`Hapus ${display(r)}? Bila masih dipakai, sistem akan menolak.`)) return;
    setErr(null); setMsg(null);
    try {
      await apiM4.deleteMaster(token, slug, Number(r.id));
      setMsg(`${display(r)} dihapus.`);
      onChanged();
    } catch (e2) {
      setErr(e2 instanceof Error ? e2.message : "Hapus ditolak");
    }
  }

  return (
    <div className="card" style={{ marginBottom: 14 }}>
      <h3 style={{ marginTop: 0 }}>{title}</h3>
      {msg && <div className="ok-note">{msg}</div>}
      {err && <div className="error">{err}</div>}
      <div className="table-wrap"><table>
        <tbody>
          {rows.map((r) => (
            <tr key={r.id}>
              <td>{display(r)}</td>
              {boleh && (
                <td style={{ whiteSpace: "nowrap", textAlign: "right" }}>
                  <button className="btn ghost small" onClick={() => { setForm(prefill ? prefill(r) : { ...r }); setEditId(Number(r.id)); }}>Ubah</button>{" "}
                  <button className="btn ghost small" onClick={() => hapus(r)}>Hapus</button>
                </td>
              )}
            </tr>
          ))}
          {rows.length === 0 && <tr><td className="hint">Belum ada data.</td></tr>}
        </tbody>
      </table></div>
      {boleh && (
        <form onSubmit={simpan} style={{ marginTop: 10 }}>
          <div className="form-2col">
            {fields.map((f) => (
              <div className="field" key={f.key}>
                <label htmlFor={`ms-${slug}-${f.key}`}>{f.label}</label>
                {f.type === "select" ? (
                  <select id={`ms-${slug}-${f.key}`} value={String(form[f.key] ?? "")}
                    onChange={(e) => setForm({ ...form, [f.key]: e.target.value })}>
                    <option value="">—</option>
                    {(f.options || []).map((o) => <option key={o.value} value={o.value}>{o.label}</option>)}
                  </select>
                ) : (
                  <input id={`ms-${slug}-${f.key}`} type={f.type === "number" ? "number" : "text"}
                    value={String(form[f.key] ?? "")}
                    onChange={(e) => setForm({ ...form, [f.key]: e.target.value })} />
                )}
              </div>
            ))}
          </div>
          <button className="btn small">{editId ? "Simpan Perubahan" : `Tambah ${title}`}</button>
          {editId && <button type="button" className="btn ghost small" onClick={() => { setEditId(null); setForm({}); }}>Batal Ubah</button>}
        </form>
      )}
    </div>
  );
}

export default function MasterPage() {
  const { token, user } = useAuthStore();
  const [data, setData] = useState<MasterData | null>(null);
  const [error, setError] = useState<string | null>(null);
  const { boleh: izin } = useHak();
  const boleh = izin("master.manage");

  const load = useCallback(() => {
    if (!token) return;
    apiM4.master(token).then(setData).catch((e: Error) => setError(e.message));
  }, [token]);
  useEffect(load, [load]);

  if (!data) {
    return (
      <AppShell>
        <h1>Data Master</h1>
        {error ? <div className="error">{error}</div> : <p className="hint">Memuat data master…</p>}
      </AppShell>
    );
  }

  const optUnits = data.unit_kerja.map((u) => ({ value: String(u.id), label: u.nama }));
  const optGedung = data.gedung.map((g) => ({ value: String(g.id), label: g.nama }));
  const optLantai = data.lantai.map((l) => ({ value: String(l.id), label: l.nama }));
  const optGudang = data.gudang.map((g) => ({ value: g.kode, label: `${g.nama} (${g.kode})` }));

  return (
    <AppShell>
      <h1>Data Master</h1>
      <p className="page-sub">Data acuan seluruh modul. Hapus berpengaman: data yang masih dipakai tidak dapat dihapus — pindahkan dulu isinya.</p>
      {error && <div className="error">{error}</div>}

      <MasterSection title="Kategori" slug="categories" boleh={boleh} onChanged={load}
        rows={data.kategori.map((k) => ({ id: k.id, nama: k.nama, prefiks_kode: k.prefiks_kode, umur_ekonomis_tahun: k.umur_ekonomis_tahun }))}
        fields={[
          { key: "nama", label: "Nama kategori" },
          { key: "prefiks_kode", label: "Prefiks kode (cth. ELK)" },
          { key: "umur_ekonomis_tahun", label: "Umur ekonomis (tahun)", type: "number" },
        ]}
        display={(r) => `${r.nama} — prefiks ${r.prefiks_kode}, umur ${r.umur_ekonomis_tahun} tahun`} />

      <MasterSection title="Unit Kerja" slug="units" boleh={boleh} onChanged={load}
        rows={data.unit_kerja.map((u) => ({ id: u.id, nama: u.nama, parent_id: u.parent_id }))}
        fields={[
          { key: "nama", label: "Nama unit" },
          { key: "parent_id", label: "Unit induk", type: "select", options: optUnits, numeric: true },
        ]}
        display={(r) => String(r.nama)} />

      <MasterSection title="Vendor" slug="vendors" boleh={boleh} onChanged={load}
        rows={data.vendor.map((v) => ({ id: v.id, nama: v.nama, layanan: v.layanan, kontak: v.kontak }))}
        fields={[
          { key: "nama", label: "Nama vendor" },
          { key: "layanan", label: "Layanan" },
          { key: "kontak", label: "Kontak" },
        ]}
        display={(r) => `${r.nama} — ${r.layanan} (${r.kontak})`} />

      <MasterSection title="Jenis Stok" slug="stocks" boleh={boleh} onChanged={load}
        rows={data.jenis_stok.map((s) => ({ id: s.id, kode: s.kode, nama: s.nama, satuan: s.satuan, jumlah: s.jumlah, minimum: s.minimum, gudang_kode: data.gudang.find((g) => g.nama === s.gudang)?.kode ?? "" }))}
        fields={[
          { key: "kode", label: "Kode stok" },
          { key: "nama", label: "Nama barang stok" },
          { key: "satuan", label: "Satuan" },
          { key: "minimum", label: "Stok minimum", type: "number" },
          { key: "gudang_kode", label: "Gudang", type: "select", options: optGudang },
        ]}
        display={(r) => `${r.kode} — ${r.nama} (${r.satuan}), jumlah ${r.jumlah}, min ${r.minimum}`} />

      <MasterSection title="Gedung" slug="buildings" boleh={boleh} onChanged={load}
        rows={data.gedung.map((g) => ({ id: g.id, nama: g.nama, alamat: g.alamat }))}
        fields={[{ key: "nama", label: "Nama gedung" }, { key: "alamat", label: "Alamat" }]}
        display={(r) => `${r.nama} — ${r.alamat || ""}`} />

      <MasterSection title="Lantai" slug="floors" boleh={boleh} onChanged={load}
        rows={data.lantai.map((l) => ({ id: l.id, gedung_id: l.gedung_id, nama: l.nama }))}
        fields={[
          { key: "gedung_id", label: "Gedung", type: "select", options: optGedung, numeric: true },
          { key: "nama", label: "Nama lantai" },
        ]}
        display={(r) => `${r.nama} (gedung: ${data.gedung.find((g) => g.id === Number(r.gedung_id))?.nama ?? r.gedung_id})`} />

      <MasterSection title="Ruangan" slug="rooms" boleh={boleh} onChanged={load}
        rows={data.ruangan.map((r) => ({ id: r.id, lantai_id: r.lantai_id, kode: r.kode, nama: r.nama, unit_id: r.unit_id, penanggung_jawab: r.penanggung_jawab }))}
        fields={[
          { key: "lantai_id", label: "Lantai", type: "select", options: optLantai, numeric: true },
          { key: "kode", label: "Kode ruangan" },
          { key: "nama", label: "Nama ruangan" },
          { key: "unit_id", label: "Unit penanggung jawab", type: "select", options: optUnits, numeric: true },
          { key: "penanggung_jawab", label: "Penanggung jawab ruangan (untuk DBR)" },
        ]}
        display={(r) => `${r.kode} — ${r.nama} · PJ: ${r.penanggung_jawab || "—"}`} />

      <MasterSection title="Gudang" slug="warehouses" boleh={boleh} onChanged={load}
        rows={data.gudang.map((g) => ({ id: g.id, kode: g.kode, nama: g.nama, alamat: g.alamat, unit_id: g.unit_id, penanggung_jawab: g.penanggung_jawab }))}
        fields={[
          { key: "kode", label: "Kode gudang" },
          { key: "nama", label: "Nama gudang" },
          { key: "alamat", label: "Alamat" },
          { key: "unit_id", label: "Unit pengelola", type: "select", options: optUnits, numeric: true },
          { key: "penanggung_jawab", label: "Penanggung jawab gudang" },
        ]}
        display={(r) => `${r.kode} — ${r.nama} (${r.alamat}) · PJ: ${r.penanggung_jawab || "—"}`} />

      <MasterSection title="Zona / Rak Gudang" slug="zones" boleh={boleh} onChanged={load}
        rows={data.gudang.flatMap((g) => (g.zona || []).map((z) => ({ id: z.id, gudang_id: z.gudang_id, nama: z.nama, kapasitas: z.kapasitas, gudang_nama: g.nama })))}
        fields={[
          { key: "gudang_id", label: "Gudang", type: "select", options: data.gudang.map((g) => ({ value: String(g.id), label: g.nama })), numeric: true },
          { key: "nama", label: "Nama zona/rak" },
          { key: "kapasitas", label: "Kapasitas", type: "number" },
        ]}
        display={(r) => `${r.gudang_nama} · ${r.nama} — kapasitas ${r.kapasitas}`} />
    </AppShell>
  );
}
