// Editor Peran & Hak Akses (RBAC dinamis) — hanya tampil untuk
// pemegang izin roles.manage (bawaan: Super Admin).
//
// Katalog izin didefinisikan di kode backend; PEMBAGIAN izin per
// peran hidup di database dan diubah di sini. Perubahan berlaku
// seketika untuk semua pengguna peran itu (dimuat ulang per request
// di server), tanpa login ulang. Pengaman anti-terkunci ditegakkan
// server: izin inti Super Admin tidak dapat dicabut, peran bawaan
// tidak dapat dihapus, peran terpakai tidak dapat dihapus (422).
"use client";

import { useCallback, useEffect, useState } from "react";
import { apiRoles, type IzinKatalog, type RoleInfo } from "@/lib/api";
import { useAuthStore } from "@/store/auth";

export default function RolesAdmin() {
  const { token, refreshMe } = useAuthStore();
  const [katalog, setKatalog] = useState<IzinKatalog[]>([]);
  const [peran, setPeran] = useState<RoleInfo[]>([]);
  const [aktif, setAktif] = useState<string>("");
  const [centang, setCentang] = useState<Set<string>>(new Set());
  const [label, setLabel] = useState("");
  const [cakupan, setCakupan] = useState("semua_unit");
  const [baru, setBaru] = useState({ nama: "", label: "", cakupan: "unit_sendiri" });
  const [error, setError] = useState<string | null>(null);
  const [notice, setNotice] = useState<string | null>(null);
  const [sibuk, setSibuk] = useState(false);

  const muat = useCallback(() => {
    if (!token) return;
    apiRoles.list(token)
      .then((r) => {
        setKatalog(r.katalog);
        setPeran(r.peran);
        setAktif((a) => (r.peran.some((x) => x.nama === a) ? a : r.peran[0]?.nama ?? ""));
      })
      .catch((e: Error) => setError(e.message));
  }, [token]);
  useEffect(muat, [muat]);

  const terpilih = peran.find((r) => r.nama === aktif);
  useEffect(() => {
    if (terpilih) {
      setCentang(new Set(terpilih.izin));
      setLabel(terpilih.label);
      setCakupan(terpilih.cakupan);
    }
  }, [terpilih?.nama]); // eslint-disable-line react-hooks/exhaustive-deps

  const grup: [string, IzinKatalog[]][] = [];
  for (const k of katalog) {
    const g = grup.find(([n]) => n === k.grup);
    if (g) g[1].push(k);
    else grup.push([k.grup, [k]]);
  }

  async function simpanIzin() {
    if (!token || !terpilih) return;
    setSibuk(true); setError(null); setNotice(null);
    try {
      await apiRoles.setPermissions(token, terpilih.nama, Array.from(centang));
      setNotice(`Matriks izin peran "${terpilih.nama}" disimpan — berlaku seketika untuk semua penggunanya.`);
      muat();
      void refreshMe();
    } catch (e) {
      setError(e instanceof Error ? e.message : "Gagal menyimpan");
    } finally { setSibuk(false); }
  }

  async function simpanMeta() {
    if (!token || !terpilih) return;
    setSibuk(true); setError(null); setNotice(null);
    try {
      await apiRoles.update(token, terpilih.nama, { label, cakupan });
      setNotice(`Peran "${terpilih.nama}" diperbarui.`);
      muat();
    } catch (e) {
      setError(e instanceof Error ? e.message : "Gagal menyimpan");
    } finally { setSibuk(false); }
  }

  async function buatPeran(e: React.FormEvent) {
    e.preventDefault();
    if (!token) return;
    // Validasi aplikasi berbahasa Indonesia (form noValidate).
    if (baru.nama.trim() === "") { setError("nama peran wajib diisi"); return; }
    setSibuk(true); setError(null); setNotice(null);
    try {
      const r = await apiRoles.create(token, { ...baru, izin: [] });
      setNotice(`Peran baru "${r.nama}" dibuat — atur izinnya pada editor matriks.`);
      setBaru({ nama: "", label: "", cakupan: "unit_sendiri" });
      muat();
      setAktif(r.nama);
    } catch (err) {
      setError(err instanceof Error ? err.message : "Gagal membuat peran");
    } finally { setSibuk(false); }
  }

  async function hapusPeran() {
    if (!token || !terpilih) return;
    if (!confirm(`Hapus peran "${terpilih.nama}"? Tindakan ini tidak dapat dibatalkan.`)) return;
    setSibuk(true); setError(null); setNotice(null);
    try {
      await apiRoles.remove(token, terpilih.nama);
      setNotice(`Peran "${terpilih.nama}" dihapus.`);
      setAktif("");
      muat();
    } catch (e) {
      setError(e instanceof Error ? e.message : "Gagal menghapus");
    } finally { setSibuk(false); }
  }

  if (!token) return null;

  return (
    <div className="card">
      <h2 style={{ marginTop: 0 }}>Peran &amp; Hak Akses</h2>
      <p className="hint">
        Pembagian izin tersimpan di database dan berlaku <b>seketika</b> — pengguna peran itu tidak perlu
        login ulang. Izin adalah <i>aksi</i>, cakupan adalah <i>wilayah</i> (semua unit / unit sendiri);
        pemisahan tugas (pengusul ≠ pemutus) selalu berlaku dan tidak dapat dimatikan dari sini.
      </p>
      {terpilih?.sistem && (
        <p className="hint" style={{ color: "#92400e" }}>
          ⚠ Peran bawaan sistem. {terpilih.nama === "Super Admin"
            ? "Izin intinya (Kelola Peran, Kelola Pengguna, Ubah Pengaturan) tidak dapat dicabut dan cakupannya terkunci — pengaman anti-terkunci."
            : "Perannya tidak dapat dihapus, tetapi pembagian izinnya dapat diubah."}
        </p>
      )}
      {error && <div className="error">{error}</div>}
      {notice && <div className="ok-note">{notice}</div>}

      <div className="toolbar" style={{ flexWrap: "wrap" }}>
        {/* Field peran dibuat jauh lebih lebar: teks opsi panjang
            ("Super Admin (sistem) — 1 pengguna") terpotong pada lebar
            toolbar bawaan (temuan uji browser). */}
        <div className="field" style={{ flex: "2 1 340px", minWidth: 300 }}>
          <label htmlFor="peran-pilih">Peran yang diedit</label>
          <select id="peran-pilih" value={aktif} onChange={(e) => setAktif(e.target.value)}>
            {peran.map((r) => (
              <option key={r.nama} value={r.nama}>
                {r.nama}{r.sistem ? " (sistem)" : ""} — {r.jumlah_pengguna} pengguna
              </option>
            ))}
          </select>
        </div>
        {terpilih && (
          <>
            <div className="field">
              <label htmlFor="peran-label">Label tampil</label>
              <input id="peran-label" value={label} onChange={(e) => setLabel(e.target.value)} />
            </div>
            <div className="field">
              <label htmlFor="peran-cakupan">Cakupan data</label>
              <select
                id="peran-cakupan"
                value={cakupan}
                disabled={terpilih.nama === "Super Admin"}
                onChange={(e) => setCakupan(e.target.value)}
              >
                <option value="semua_unit">Semua unit</option>
                <option value="unit_sendiri">Unit sendiri</option>
              </select>
            </div>
            <button className="btn ghost" disabled={sibuk} onClick={simpanMeta}>Simpan Label &amp; Cakupan</button>
            {!terpilih.sistem && (
              <button className="btn ghost" disabled={sibuk} onClick={hapusPeran}>Hapus Peran Ini</button>
            )}
          </>
        )}
      </div>

      {terpilih && (
        <>
          <div style={{ display: "grid", gridTemplateColumns: "repeat(auto-fill,minmax(260px,1fr))", gap: 12 }}>
            {grup.map(([namaGrup, daftar]) => (
              <fieldset key={namaGrup} style={{ border: "1px solid #e5e7eb", borderRadius: 8 }}>
                <legend><b>{namaGrup}</b></legend>
                {daftar.map((k) => (
                  <label key={k.kunci} className="izin-item">
                    <input
                      type="checkbox"
                      checked={centang.has(k.kunci)}
                      onChange={(e) => {
                        const n = new Set(centang);
                        if (e.target.checked) n.add(k.kunci);
                        else n.delete(k.kunci);
                        setCentang(n);
                      }}
                    />
                    <span>{k.label} <small style={{ color: "#6b7280" }}>({k.kunci})</small></span>
                  </label>
                ))}
              </fieldset>
            ))}
          </div>
          <div style={{ marginTop: 12 }}>
            <button className="btn" disabled={sibuk} onClick={simpanIzin}>
              Simpan Matriks Izin "{terpilih.nama}" ({centang.size} izin)
            </button>
          </div>
        </>
      )}

      <hr style={{ margin: "18px 0" }} />
      <h3 style={{ marginTop: 0 }}>Buat Peran Baru</h3>
      <form onSubmit={buatPeran} noValidate>
        <div className="toolbar" style={{ flexWrap: "wrap" }}>
          <div className="field">
            <label htmlFor="baru-nama">Nama peran *</label>
            <input id="baru-nama" value={baru.nama} onChange={(e) => setBaru({ ...baru, nama: e.target.value })} placeholder="mis. Kepala Gudang" />
          </div>
          <div className="field">
            <label htmlFor="baru-label">Label tampil</label>
            <input id="baru-label" value={baru.label} onChange={(e) => setBaru({ ...baru, label: e.target.value })} />
          </div>
          <div className="field">
            <label htmlFor="baru-cakupan">Cakupan data</label>
            <select id="baru-cakupan" value={baru.cakupan} onChange={(e) => setBaru({ ...baru, cakupan: e.target.value })}>
              <option value="semua_unit">Semua unit</option>
              <option value="unit_sendiri">Unit sendiri</option>
            </select>
          </div>
          <button className="btn" disabled={sibuk} type="submit">+ Buat Peran</button>
        </div>
        <p className="hint">Peran baru mulai tanpa izin — centang izinnya pada editor matriks di atas, lalu tetapkan ke pengguna lewat menu Organisasi &amp; Unit.</p>
      </form>
    </div>
  );
}
