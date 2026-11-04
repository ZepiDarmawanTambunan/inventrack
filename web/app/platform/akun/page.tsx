// Daftar akun lintas perusahaan panel Master (SaaS Fase 3):
// hanya akun TENANT (akun Master tidak dicampur), dengan pencarian,
// saring perusahaan & status aktif, dan tindakan nonaktifkan /
// aktifkan. Menonaktifkan akun langsung membunuh token aktifnya
// (AuthChecked di server). Penjaga server: akun Master & akun
// sendiri tidak dapat dinonaktifkan — tombolnya pun tidak tampil
// untuk baris yang terlarang.
"use client";

import { useCallback, useEffect, useState } from "react";
import {
  apiMaster,
  type AkunMaster,
  type PerusahaanMaster,
} from "@/lib/api";
import { useAuthStore } from "@/store/auth";
import { useDebounce } from "@/lib/useDebounce";

const PER_HALAMAN = 20;

export default function PlatformAkunPage() {
  const { token, user } = useAuthStore();
  const [daftar, setDaftar] = useState<AkunMaster[]>([]);
  const [total, setTotal] = useState(0);
  const [halaman, setHalaman] = useState(1);
  const [q, setQ] = useState("");
  const [perusahaanId, setPerusahaanId] = useState(0);
  const [aktif, setAktif] = useState<string>("");
  const [perusahaan, setPerusahaan] = useState<PerusahaanMaster[]>([]);
  const [gagal, setGagal] = useState<string | null>(null);
  const [pesan, setPesan] = useState<string | null>(null);
  const [sibukId, setSibukId] = useState<number | null>(null);

  // Pencarian ditunda 300 ms — sebelumnya satu request per ketikan.
  const qStabil = useDebounce(q);
  const muat = useCallback(() => {
    if (!token) return;
    apiMaster
      .daftarAkun(token, {
        q: qStabil || undefined,
        perusahaan_id: perusahaanId || undefined,
        aktif: aktif === "" ? undefined : aktif === "true",
        halaman,
      })
      .then((v) => {
        setDaftar(v.daftar);
        setTotal(v.total);
        setGagal(null);
      })
      .catch((e) =>
        setGagal(e instanceof Error ? e.message : "Gagal memuat daftar akun")
      );
  }, [token, qStabil, perusahaanId, aktif, halaman]);

  useEffect(() => {
    muat();
  }, [muat]);

  // Pilihan saring perusahaan (halaman pertama daftar perusahaan).
  useEffect(() => {
    if (!token) return;
    apiMaster
      .daftarPerusahaan(token, {})
      .then((v) => setPerusahaan(v.daftar))
      .catch(() => undefined);
  }, [token]);

  async function ubahAktif(a: AkunMaster) {
    if (!token) return;
    const yakin = window.confirm(
      a.aktif
        ? `Nonaktifkan akun ${a.nama} (${a.email})?\n\nSesi & token aktif akun ini langsung mati dan ia tidak dapat masuk sampai diaktifkan kembali oleh Master atau Owner-nya.`
        : `Aktifkan kembali akun ${a.nama} (${a.email})?`
    );
    if (!yakin) return;
    setSibukId(a.id);
    setPesan(null);
    try {
      if (a.aktif) await apiMaster.nonaktifkanAkun(token, a.id);
      else await apiMaster.aktifkanAkun(token, a.id);
      setPesan(
        a.aktif
          ? `Akun ${a.email} telah dinonaktifkan.`
          : `Akun ${a.email} telah diaktifkan kembali.`
      );
      muat();
    } catch (e) {
      setPesan(e instanceof Error ? e.message : "Tindakan gagal");
    } finally {
      setSibukId(null);
    }
  }

  const totalHalaman = Math.max(1, Math.ceil(total / PER_HALAMAN));

  return (
    <div>
      <h1 style={{ fontSize: 22, margin: "0 0 4px" }}>Akun Pengguna</h1>
      <p className="hint" style={{ marginTop: 0 }}>
        {total} akun tenant dari semua perusahaan. Akun Master platform
        tidak ditampilkan di daftar ini.
      </p>
      {gagal && <div className="error">{gagal}</div>}
      {pesan && <div className="ok-note">{pesan}</div>}

      <div className="toolbar">
        <div className="field">
          <label htmlFor="q">Pencarian</label>
          <input
            id="q"
            type="text"
            placeholder="Nama, email, atau perusahaan…"
            value={q}
            onChange={(e) => {
              setQ(e.target.value);
              setHalaman(1);
            }}
          />
        </div>
        <div className="field">
          <label htmlFor="fperusahaan">Perusahaan</label>
          <select
            id="fperusahaan"
            value={perusahaanId}
            onChange={(e) => {
              setPerusahaanId(Number(e.target.value));
              setHalaman(1);
            }}
          >
            <option value={0}>Semua perusahaan</option>
            {perusahaan.map((p) => (
              <option key={p.id} value={p.id}>
                {p.nama}
              </option>
            ))}
          </select>
        </div>
        <div className="field">
          <label htmlFor="faktif">Status akun</label>
          <select
            id="faktif"
            value={aktif}
            onChange={(e) => {
              setAktif(e.target.value);
              setHalaman(1);
            }}
          >
            <option value="">Semua status</option>
            <option value="true">Aktif</option>
            <option value="false">Nonaktif</option>
          </select>
        </div>
      </div>

      <div className="card">
        <div className="table-wrap">
          <table className="table">
            <thead>
              <tr>
                <th>Nama</th>
                <th>Email</th>
                <th>Perusahaan</th>
                <th>Peran</th>
                <th>Dibuat</th>
                <th>Status</th>
                <th>Tindakan</th>
              </tr>
            </thead>
            <tbody>
              {daftar.map((a) => {
                // Penjaga tercermin di tampilan: akun sendiri tidak
                // dapat diubah dari panel ini (server juga menolak).
                const terlarang = user?.id === a.id;
                return (
                  <tr key={a.id}>
                    <td><b>{a.nama}</b></td>
                    <td>{a.email}</td>
                    <td>{a.perusahaan?.nama ?? "—"}</td>
                    <td>
                      {a.peran}
                      {a.peran_tambahan ? ` + ${a.peran_tambahan}` : ""}
                    </td>
                    <td>{a.dibuat_pada ? a.dibuat_pada.slice(0, 10) : "—"}</td>
                    <td>{a.aktif ? "Aktif" : "Nonaktif"}</td>
                    <td>
                      {terlarang ? (
                        <span className="hint" style={{ margin: 0 }}>akun Anda</span>
                      ) : (
                        <button
                          className="btn ghost small"
                          disabled={sibukId === a.id}
                          onClick={() => ubahAktif(a)}
                        >
                          {a.aktif ? "Nonaktifkan" : "Aktifkan"}
                        </button>
                      )}
                    </td>
                  </tr>
                );
              })}
              {daftar.length === 0 && (
                <tr>
                  <td colSpan={7} className="hint" style={{ textAlign: "center" }}>
                    Tidak ada akun yang cocok.
                  </td>
                </tr>
              )}
            </tbody>
          </table>
        </div>
        <div
          style={{
            display: "flex",
            gap: 8,
            alignItems: "center",
            justifyContent: "flex-end",
            marginTop: 10,
          }}
        >
          <span className="hint" style={{ margin: 0 }}>
            Halaman {halaman} dari {totalHalaman}
          </span>
          <button
            className="btn ghost small"
            disabled={halaman <= 1}
            onClick={() => setHalaman((h) => h - 1)}
          >
            ← Sebelumnya
          </button>
          <button
            className="btn ghost small"
            disabled={halaman >= totalHalaman}
            onClick={() => setHalaman((h) => h + 1)}
          >
            Berikutnya →
          </button>
        </div>
      </div>
    </div>
  );
}
