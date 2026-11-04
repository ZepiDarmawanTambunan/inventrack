// Organisasi & Unit (M4) — hierarki unit kerja beserta ruangan &
// pengguna di bawahnya, enam peran sistem dan cakupannya, serta
// MANAJEMEN PENGGUNA khusus Owner: tambah/ubah/nonaktifkan akun,
// peran utama & peran tambahan (untuk unit kecil yang dirangkap),
// dan reset kata sandi akun turunan (formulir Ubah Pengguna —
// kata sandi baru opsional, kosong = tidak diganti; API-nya
// PUT /users/:id). Akun Owner kedua menutup catatan M3:
// usulan Owner kini bisa difinalkan Owner lain.
"use client";

import { useCallback, useEffect, useState } from "react";
import AppShell from "@/components/AppShell";
import { useHak } from "@/lib/hak";
import { BarisMemuat, Pager } from "@/components/Pager";
import { apiM4, apiRoles, type Halaman, type MasterData, type UserAdmin } from "@/lib/api";
import { useAuthStore } from "@/store/auth";

const PERAN = ["Owner", "Admin Inventaris", "Pimpinan / Kepala Unit", "Admin Unit", "Auditor", "Pegawai"];

const DESKRIPSI_PERAN: [string, string][] = [
  ["Owner", "Semua unit. Mengelola pengguna & data master, persetujuan jenjang akhir."],
  ["Admin Inventaris", "Semua unit. Operator pusat: penerimaan, registrasi, label, BAST, perawatan, master."],
  ["Pimpinan / Kepala Unit", "Unitnya + bawahan (di sini: semua unit). Menyetujui pengajuan sesuai jenjang."],
  ["Admin Unit", "Unit sendiri. Mengelola barang unitnya, mengajukan mutasi/penghapusan/peminjaman."],
  ["Auditor", "Semua unit, baca saja — kecuali memimpin Stock Opname (modul tulis satu-satunya)."],
  ["Pegawai", "Unit sendiri, baca terbatas. Mengajukan pinjam & melapor rusak lewat Scan QR."],
];

export default function OrganisasiPage() {
  const { token, user } = useAuthStore();
  const [master, setMaster] = useState<MasterData | null>(null);
  const [dataUsers, setDataUsers] = useState<Halaman<UserAdmin> | null>(null);
  const [halamanUsers, setHalamanUsers] = useState(1);
  const [memuatUsers, setMemuatUsers] = useState(true);
  // Daftar utuh tetap dimuat KHUSUS untuk kartu Hierarki Unit
  // (nama pengguna per unit) — tabel Manajemen Pengguna di bawah
  // yang terpaginasi di server; hierarki adalah ringkasan lintas
  // unit yang memang membutuhkan semua nama.
  const [usersSemua, setUsersSemua] = useState<UserAdmin[]>([]);
  const [form, setForm] = useState({ nama: "", email: "", kata_sandi: "", peran: "Pegawai", peran_tambahan: "", unit_id: 0 });
  // Formulir ubah pengguna (termasuk reset kata sandi): dipilih dari
  // tombol "Ubah" pada baris tabel. kata_sandi kosong = tidak diganti.
  const [editId, setEditId] = useState<number | null>(null);
  const [editForm, setEditForm] = useState({ nama: "", kata_sandi: "", peran: "Pegawai", peran_tambahan: "", unit_id: 0 });
  // Daftar peran untuk pilihan pengguna: sejak RBAC dinamis dibaca
  // dari database (peran buatan Owner ikut muncul); tanpa izin
  // roles.manage, enam peran bawaan menjadi cadangan tampilannya.
  const [daftarPeran, setDaftarPeran] = useState<string[]>(PERAN);
  const [error, setError] = useState<string | null>(null);
  const [notice, setNotice] = useState<string | null>(null);
  const { boleh } = useHak();
  const isSA = boleh("users.manage");

  const load = useCallback(() => {
    if (!token) return;
    apiM4.master(token).then(setMaster).catch((e: Error) => setError(e.message));
    if (boleh("users.manage")) {
      setMemuatUsers(true);
      apiM4.usersHalaman(token, halamanUsers).then(setDataUsers).catch((e: Error) => setError(e.message)).finally(() => setMemuatUsers(false));
      apiM4.users(token).then(setUsersSemua).catch((e: Error) => setError(e.message));
    }
    if (boleh("roles.manage")) {
      apiRoles.list(token).then((r) => setDaftarPeran(r.peran.map((x) => x.nama))).catch((e: Error) => setError(e.message));
    }
  }, [token, user, halamanUsers]);
  useEffect(load, [load]);

  async function buatPengguna(e: React.FormEvent) {
    e.preventDefault();
    if (!token) return;
    // Validasi aplikasi berbahasa Indonesia (form noValidate).
    if (form.nama.trim() === "") { setError("nama lengkap wajib diisi"); return; }
    if (form.email.trim() === "") { setError("email wajib diisi"); return; }
    if (form.kata_sandi === "") { setError("kata sandi wajib diisi"); return; }
    setError(null); setNotice(null);
    try {
      const u = await apiM4.createUser(token, { ...form });
      setNotice(`Pengguna ${u.nama} (${u.peran}) dibuat.`);
      setForm({ nama: "", email: "", kata_sandi: "", peran: "Pegawai", peran_tambahan: "", unit_id: 0 });
      load();
    } catch (err) {
      setError(err instanceof Error ? err.message : "Gagal membuat pengguna");
    }
  }

  function mulaiUbah(u: UserAdmin) {
    setEditId(u.id);
    setEditForm({
      nama: u.nama, kata_sandi: "", peran: u.peran,
      peran_tambahan: u.peran_tambahan || "", unit_id: u.unit_id || 0,
    });
    setError(null); setNotice(null);
  }

  async function simpanUbah(e: React.FormEvent) {
    e.preventDefault();
    if (!token || editId === null) return;
    if (editForm.nama.trim() === "") { setError("nama lengkap wajib diisi"); return; }
    if (editForm.kata_sandi !== "" && editForm.kata_sandi.length < 8) {
      setError("kata sandi baru minimal 8 karakter (kosongkan bila tidak ingin mengganti)");
      return;
    }
    setError(null); setNotice(null);
    try {
      const payload: Record<string, unknown> = {
        nama: editForm.nama, peran: editForm.peran,
        peran_tambahan: editForm.peran_tambahan, unit_id: editForm.unit_id,
      };
      if (editForm.kata_sandi !== "") payload.kata_sandi = editForm.kata_sandi;
      const u = await apiM4.updateUser(token, editId, payload);
      setNotice(
        editForm.kata_sandi !== ""
          ? `Pengguna ${u.nama} diubah — kata sandi telah direset.`
          : `Pengguna ${u.nama} diubah.`
      );
      setEditId(null);
      load();
    } catch (err) {
      setError(err instanceof Error ? err.message : "Gagal mengubah pengguna");
    }
  }

  async function toggleAktif(u: UserAdmin) {
    if (!token) return;
    if (u.aktif && !confirm(`Nonaktifkan pengguna ${u.nama}? Ia tidak dapat masuk lagi sampai diaktifkan kembali.`)) return;
    try {
      await apiM4.updateUser(token, u.id, {
        email: u.email, peran: u.peran, peran_tambahan: u.peran_tambahan || "",
        unit_id: u.unit_id || 0, aktif: !u.aktif,
      });
      load();
    } catch (err) {
      setError(err instanceof Error ? err.message : "Gagal mengubah status");
    }
  }

  return (
    <AppShell>
      <h1>Organisasi & Unit</h1>
      <p className="page-sub">{user?.perusahaan?.nama ?? "Perusahaan Anda"} — struktur unit kerja, peran sistem, dan manajemen pengguna.</p>
      {error && <div className="error">{error}</div>}
      {notice && <div className="ok-note">{notice}</div>}

      <div className="card" style={{ marginBottom: 14 }}>
        <h3 style={{ marginTop: 0 }}>Hierarki Unit Kerja</h3>
        {(master?.unit_kerja || []).map((u) => (
          <div key={u.id} style={{ padding: "8px 0", borderBottom: "1px dashed var(--line, #e5e0d8)" }}>
            <b>{u.nama}</b>
            <div className="hint">
              Ruangan: {(master?.ruangan || []).filter((r) => r.unit_id === u.id).map((r) => r.nama).join(", ") || "—"}
              {isSA && <> · Pengguna: {usersSemua.filter((x) => x.unit_id === u.id).map((x) => x.nama).join(", ") || "—"}</>}
            </div>
          </div>
        ))}
      </div>

      <div className="card" style={{ marginBottom: 14 }}>
        <h3 style={{ marginTop: 0 }}>Enam Peran Sistem</h3>
        <div className="table-wrap"><table>
          <thead><tr><th>Peran</th><th>Cakupan & Tugas</th></tr></thead>
          <tbody>
            {DESKRIPSI_PERAN.map(([p, d]) => (
              <tr key={p}><td><b>{p}</b></td><td>{d}</td></tr>
            ))}
          </tbody>
        </table></div>
        <p className="hint">Peran tambahan: di unit kecil satu orang dapat merangkap (mis. Admin Unit + Pimpinan) — peran tambahan diakui penjaga rute & mesin persetujuan, tetapi pemisahan tugas tetap berlaku per identitas orang.</p>
      </div>

      {isSA ? (
        <div className="card">
          <h3 style={{ marginTop: 0 }}>Manajemen Pengguna (khusus Owner)</h3>
          <div className="table-wrap"><table>
            <thead><tr><th>Nama</th><th>Email</th><th>Peran</th><th>Peran Tambahan</th><th>Unit</th><th>Status</th><th>Aksi</th></tr></thead>
            <tbody>
              {memuatUsers && <BarisMemuat colSpan={7} />}
              {!memuatUsers && (dataUsers?.daftar ?? []).map((u) => (
                <tr key={u.id}>
                  <td><b>{u.nama}</b></td><td>{u.email}</td><td>{u.peran}</td><td>{u.peran_tambahan || "—"}</td>
                  <td>{u.unit_kerja || "Semua unit"}</td>
                  <td><span className="badge">{u.aktif ? "Aktif" : "Nonaktif"}</span></td>
                  <td style={{ whiteSpace: "nowrap" }}>
                    <button className="btn ghost small" onClick={() => mulaiUbah(u)}>Ubah</button>{" "}
                    <button className="btn ghost small" onClick={() => toggleAktif(u)}>{u.aktif ? "Nonaktifkan" : "Aktifkan"}</button>
                  </td>
                </tr>
              ))}
              {!memuatUsers && (dataUsers?.total ?? 0) === 0 && (
                <tr><td colSpan={7} className="hint">Belum ada pengguna.</td></tr>
              )}
            </tbody>
          </table></div>
          {dataUsers && (
            <Pager halaman={halamanUsers} perHalaman={dataUsers.per_halaman} total={dataUsers.total} satuan="pengguna" onUbah={setHalamanUsers} />
          )}

          {editId !== null && (
            <form onSubmit={simpanUbah} style={{ marginTop: 14 }} noValidate>
              <h4 style={{ margin: "0 0 8px" }}>Ubah Pengguna</h4>
              <div className="form-2col">
                <div className="field"><label htmlFor="edt-nama">Nama lengkap</label>
                  <input id="edt-nama" value={editForm.nama} onChange={(e) => setEditForm({ ...editForm, nama: e.target.value })} /></div>
                <div className="field"><label htmlFor="edt-sandi">Kata sandi baru (opsional)</label>
                  <input id="edt-sandi" type="password" value={editForm.kata_sandi} onChange={(e) => setEditForm({ ...editForm, kata_sandi: e.target.value })} />
                  <p className="hint" style={{ margin: "6px 0 0" }}>Isi untuk mereset sandi pengguna ini (min. 8). Kosong = sandi tidak diganti.</p></div>
                <div className="field"><label htmlFor="edt-peran">Peran utama</label>
                  <select id="edt-peran" value={editForm.peran} onChange={(e) => setEditForm({ ...editForm, peran: e.target.value })}>
                    {daftarPeran.map((p) => <option key={p} value={p}>{p}</option>)}
                  </select></div>
                <div className="field"><label htmlFor="edt-tambah">Peran tambahan (opsional)</label>
                  <select id="edt-tambah" value={editForm.peran_tambahan} onChange={(e) => setEditForm({ ...editForm, peran_tambahan: e.target.value })}>
                    <option value="">— tidak ada —</option>
                    {daftarPeran.map((p) => <option key={p} value={p}>{p}</option>)}
                  </select></div>
                <div className="field"><label htmlFor="edt-unit">Unit kerja</label>
                  <select id="edt-unit" value={editForm.unit_id} onChange={(e) => setEditForm({ ...editForm, unit_id: Number(e.target.value) })}>
                    <option value={0}>— semua unit / tanpa unit —</option>
                    {(master?.unit_kerja || []).map((u) => <option key={u.id} value={u.id}>{u.nama}</option>)}
                  </select></div>
              </div>
              <button className="btn">Simpan Perubahan</button>{" "}
              <button type="button" className="btn ghost" onClick={() => setEditId(null)}>Batal</button>
            </form>
          )}

          <form onSubmit={buatPengguna} style={{ marginTop: 14 }} noValidate>
            <h4 style={{ margin: "0 0 8px" }}>Tambah Pengguna</h4>
            <div className="form-2col">
              <div className="field"><label htmlFor="usr-nama">Nama lengkap</label>
                <input id="usr-nama" value={form.nama} onChange={(e) => setForm({ ...form, nama: e.target.value })} /></div>
              <div className="field"><label htmlFor="usr-email">Email</label>
                <input id="usr-email" type="email" value={form.email} onChange={(e) => setForm({ ...form, email: e.target.value })} /></div>
              <div className="field"><label htmlFor="usr-sandi">Kata sandi (min. 8)</label>
                <input id="usr-sandi" type="password" value={form.kata_sandi} onChange={(e) => setForm({ ...form, kata_sandi: e.target.value })} /></div>
              <div className="field"><label htmlFor="usr-peran">Peran utama</label>
                <select id="usr-peran" value={form.peran} onChange={(e) => setForm({ ...form, peran: e.target.value })}>
                  {daftarPeran.map((p) => <option key={p} value={p}>{p}</option>)}
                </select></div>
              <div className="field"><label htmlFor="usr-tambah">Peran tambahan (opsional)</label>
                <select id="usr-tambah" value={form.peran_tambahan} onChange={(e) => setForm({ ...form, peran_tambahan: e.target.value })}>
                  <option value="">— tidak ada —</option>
                  {daftarPeran.map((p) => <option key={p} value={p}>{p}</option>)}
                </select></div>
              <div className="field"><label htmlFor="usr-unit">Unit kerja</label>
                <select id="usr-unit" value={form.unit_id} onChange={(e) => setForm({ ...form, unit_id: Number(e.target.value) })}>
                  <option value={0}>— semua unit / tanpa unit —</option>
                  {(master?.unit_kerja || []).map((u) => <option key={u.id} value={u.id}>{u.nama}</option>)}
                </select></div>
            </div>
            <button className="btn">Buat Pengguna</button>
          </form>
        </div>
      ) : (
        <div className="card">
          <h3 style={{ marginTop: 0 }}>Manajemen Pengguna</h3>
          <p className="hint">Hanya Owner yang dapat menambah/menonaktifkan pengguna — daftar akun tidak ditampilkan untuk peran lain.</p>
        </div>
      )}
    </AppShell>
  );
}
