// Katalog paket langganan panel Master (SaaS Fase 3): daftar SEMUA
// paket (termasuk nonaktif), buat/edit lewat modal dengan validasi
// Bahasa Indonesia, sakelar aktif, dan hapus berpengaman — paket
// yang sudah memiliki riwayat pembayaran/langganan DITOLAK server
// (422 "paket sudah memiliki riwayat — nonaktifkan saja") dan
// pesannya ditampilkan apa adanya.
"use client";

import { useCallback, useEffect, useState } from "react";
import { apiMaster, rp, type PaketLangganan } from "@/lib/api";
import { gayaLencana } from "@/lib/platform";
import { useAuthStore } from "@/store/auth";

interface FormPaket {
  nama: string;
  durasi_bulan: string;
  harga: string;
  keterangan: string;
  urutan: string;
}

const FORM_AWAL: FormPaket = {
  nama: "",
  durasi_bulan: "1",
  harga: "",
  keterangan: "",
  urutan: "0",
};

export default function PlatformPaketPage() {
  const { token } = useAuthStore();
  const [daftar, setDaftar] = useState<PaketLangganan[]>([]);
  const [gagal, setGagal] = useState<string | null>(null);
  const [pesan, setPesan] = useState<string | null>(null);
  const [modal, setModal] = useState(false);
  const [editId, setEditId] = useState<number | null>(null);
  const [form, setForm] = useState<FormPaket>(FORM_AWAL);
  const [salah, setSalah] = useState<Partial<Record<keyof FormPaket, string>>>({});
  const [sibuk, setSibuk] = useState(false);

  const muat = useCallback(() => {
    if (!token) return;
    apiMaster
      .daftarPaket(token)
      .then((v) => {
        setDaftar(v);
        setGagal(null);
      })
      .catch((e) =>
        setGagal(e instanceof Error ? e.message : "Gagal memuat paket")
      );
  }, [token]);

  useEffect(() => {
    muat();
  }, [muat]);

  function bukaBuat() {
    setEditId(null);
    setForm(FORM_AWAL);
    setSalah({});
    setModal(true);
  }

  function bukaEdit(p: PaketLangganan) {
    setEditId(p.id);
    setForm({
      nama: p.nama,
      durasi_bulan: String(p.durasi_bulan),
      harga: String(p.harga),
      keterangan: p.keterangan ?? "",
      urutan: String(p.urutan),
    });
    setSalah({});
    setModal(true);
  }

  function validasi(): boolean {
    const s: Partial<Record<keyof FormPaket, string>> = {};
    if (!form.nama.trim()) s.nama = "Nama paket wajib diisi.";
    const durasi = Number(form.durasi_bulan);
    if (!form.durasi_bulan || Number.isNaN(durasi) || durasi <= 0 || !Number.isInteger(durasi))
      s.durasi_bulan = "Durasi harus bilangan bulat lebih dari 0 bulan.";
    const harga = Number(form.harga);
    if (form.harga === "" || Number.isNaN(harga) || harga < 0)
      s.harga = "Harga tidak boleh negatif (isi 0 untuk paket gratis).";
    setSalah(s);
    return Object.keys(s).length === 0;
  }

  async function simpan() {
    if (!token || !validasi()) return;
    setSibuk(true);
    setPesan(null);
    const body = {
      nama: form.nama.trim(),
      durasi_bulan: Number(form.durasi_bulan),
      harga: Number(form.harga),
      keterangan: form.keterangan,
      urutan: Number(form.urutan) || 0,
    };
    try {
      if (editId) {
        await apiMaster.ubahPaket(token, editId, body);
        setPesan(`Paket "${body.nama}" telah diperbarui.`);
      } else {
        await apiMaster.buatPaket(token, body);
        setPesan(`Paket "${body.nama}" telah dibuat.`);
      }
      setModal(false);
      muat();
    } catch (e) {
      setPesan(e instanceof Error ? e.message : "Gagal menyimpan paket");
    } finally {
      setSibuk(false);
    }
  }

  async function ubahAktif(p: PaketLangganan) {
    if (!token) return;
    setPesan(null);
    try {
      await apiMaster.ubahPaket(token, p.id, { aktif: !p.aktif });
      setPesan(
        p.aktif
          ? `Paket "${p.nama}" dinonaktifkan — tidak lagi ditawarkan ke perusahaan.`
          : `Paket "${p.nama}" diaktifkan kembali.`
      );
      muat();
    } catch (e) {
      setPesan(e instanceof Error ? e.message : "Gagal mengubah status paket");
    }
  }

  async function hapus(p: PaketLangganan) {
    if (!token) return;
    if (
      !window.confirm(
        `Hapus paket "${p.nama}" secara permanen?\n\nPaket yang sudah memiliki riwayat pembayaran/langganan tidak dapat dihapus (server akan menolak) — untuk paket seperti itu, nonaktifkan saja.`
      )
    )
      return;
    setPesan(null);
    try {
      await apiMaster.hapusPaket(token, p.id);
      setPesan(`Paket "${p.nama}" telah dihapus.`);
      muat();
    } catch (e) {
      // Pesan penjaga server (422 bersejarah) tampil apa adanya.
      setPesan(e instanceof Error ? e.message : "Gagal menghapus paket");
    }
  }

  return (
    <div>
      <div style={{ display: "flex", alignItems: "center", gap: 12 }}>
        <div style={{ flex: 1 }}>
          <h1 style={{ fontSize: 22, margin: "0 0 4px" }}>Paket Langganan</h1>
          <p className="hint" style={{ margin: 0 }}>
            Katalog paket yang ditawarkan ke perusahaan. Perubahan harga
            berlaku untuk pembelian baru; langganan berjalan tidak berubah.
          </p>
        </div>
        <button className="btn" onClick={bukaBuat}>+ Paket Baru</button>
      </div>
      {gagal && <div className="error">{gagal}</div>}
      {pesan && <div className="ok-note">{pesan}</div>}

      <div className="card" style={{ marginTop: 12 }}>
        <div className="table-wrap">
          <table className="table">
            <thead>
              <tr>
                <th>Urutan</th>
                <th>Nama Paket</th>
                <th>Durasi</th>
                <th>Harga</th>
                <th>Keterangan</th>
                <th>Status</th>
                <th>Tindakan</th>
              </tr>
            </thead>
            <tbody>
              {daftar.map((p) => (
                <tr key={p.id}>
                  <td>{p.urutan}</td>
                  <td><b>{p.nama}</b></td>
                  <td>{p.durasi_bulan} bulan</td>
                  <td>{rp(p.harga)}</td>
                  <td>{p.keterangan || "—"}</td>
                  <td>
                    <span
                      style={{
                        ...gayaLencana,
                        ...(p.aktif
                          ? { color: "#14532d", background: "#dcfce7" }
                          : { color: "#525252", background: "#e5e5e5" }),
                      }}
                    >
                      {p.aktif ? "Aktif" : "Nonaktif"}
                    </span>
                  </td>
                  <td>
                    <div style={{ display: "flex", gap: 6, flexWrap: "wrap" }}>
                      <button className="btn ghost small" onClick={() => bukaEdit(p)}>
                        Ubah
                      </button>
                      <button className="btn ghost small" onClick={() => ubahAktif(p)}>
                        {p.aktif ? "Nonaktifkan" : "Aktifkan"}
                      </button>
                      <button
                        className="btn ghost small"
                        style={{ color: "#b91c1c" }}
                        onClick={() => hapus(p)}
                      >
                        Hapus
                      </button>
                    </div>
                  </td>
                </tr>
              ))}
              {daftar.length === 0 && (
                <tr>
                  <td colSpan={7} className="hint" style={{ textAlign: "center" }}>
                    Belum ada paket.
                  </td>
                </tr>
              )}
            </tbody>
          </table>
        </div>
      </div>

      {modal && (
        <div className="modal-back" onClick={() => !sibuk && setModal(false)}>
          <div className="modal" onClick={(e) => e.stopPropagation()}>
            <button
              className="modal-x"
              onClick={() => setModal(false)}
              disabled={sibuk}
              aria-label="Tutup"
            >
              ✕
            </button>
            <h2 style={{ marginTop: 0, fontSize: 18 }}>
              {editId ? "Ubah Paket" : "Paket Langganan Baru"}
            </h2>
            <form
              noValidate
              onSubmit={(e) => {
                e.preventDefault();
                void simpan();
              }}
            >
              <div className="field">
                <label htmlFor="pk-nama">Nama paket</label>
                <input
                  id="pk-nama"
                  type="text"
                  placeholder="Mis. Paket 3 Bulan"
                  value={form.nama}
                  onChange={(e) => setForm({ ...form, nama: e.target.value })}
                />
                {salah.nama && <div className="error">{salah.nama}</div>}
              </div>
              <div className="field">
                <label htmlFor="pk-durasi">Durasi (bulan)</label>
                <input
                  id="pk-durasi"
                  type="number"
                  min={1}
                  value={form.durasi_bulan}
                  onChange={(e) => setForm({ ...form, durasi_bulan: e.target.value })}
                />
                {salah.durasi_bulan && <div className="error">{salah.durasi_bulan}</div>}
              </div>
              <div className="field">
                <label htmlFor="pk-harga">Harga (Rp)</label>
                <input
                  id="pk-harga"
                  type="number"
                  min={0}
                  placeholder="Mis. 149000"
                  value={form.harga}
                  onChange={(e) => setForm({ ...form, harga: e.target.value })}
                />
                {salah.harga && <div className="error">{salah.harga}</div>}
              </div>
              <div className="field">
                <label htmlFor="pk-keterangan">Keterangan (opsional)</label>
                <input
                  id="pk-keterangan"
                  type="text"
                  value={form.keterangan}
                  onChange={(e) => setForm({ ...form, keterangan: e.target.value })}
                />
              </div>
              <div className="field">
                <label htmlFor="pk-urutan">Urutan tampil</label>
                <input
                  id="pk-urutan"
                  type="number"
                  value={form.urutan}
                  onChange={(e) => setForm({ ...form, urutan: e.target.value })}
                />
              </div>
              <div className="modal-actions">
                <button
                  type="button"
                  className="btn ghost"
                  onClick={() => setModal(false)}
                  disabled={sibuk}
                >
                  Batal
                </button>
                <button type="submit" className="btn" disabled={sibuk}>
                  {sibuk ? "Menyimpan…" : "Simpan Paket"}
                </button>
              </div>
            </form>
          </div>
        </div>
      )}
    </div>
  );
}
