// Detail perusahaan panel Master (SaaS Fase 3): info perusahaan &
// Owner, hitungan ringkas, daftar akun, riwayat langganan &
// pembayaran, dan tindakan Master — Suspend/Aktifkan (confirm
// berpenjelasan) serta Perpanjang manual (modal: pilihan cepat
// 1/6/12 bulan atau tanggal khusus + catatan).
"use client";

import { useParams } from "next/navigation";
import { useCallback, useEffect, useState } from "react";
import {
  apiMaster,
  rp,
  type DetailPerusahaanMaster,
} from "@/lib/api";
import {
  LABEL_JENIS_LANGGANAN,
  LABEL_STATUS_BAYAR,
  LABEL_STATUS_LANGGANAN,
  gayaLencana,
  gayaStatusBayar,
  gayaStatusLangganan,
} from "@/lib/platform";
import { useAuthStore } from "@/store/auth";

type ModeAtur =
  | "tambah_hari"
  | "tambah_bulan"
  | "kurangi_hari"
  | "kurangi_bulan"
  | "tetapkan_tanggal";

// --- Pembantu tanggal untuk pratinjau modal Atur Jangka Waktu ---
// Semua hitungan memakai tanggal kalender lokal (tanpa jam) agar
// pratinjau di klien selaras dengan tanggal berakhir dari server.
function parseTanggal(s: string): Date {
  const [y, m, d] = s.split("-").map(Number);
  return new Date(y || 1970, (m || 1) - 1, d || 1);
}

function formatTanggal(t: Date): string {
  const pad = (n: number) => String(n).padStart(2, "0");
  return `${t.getFullYear()}-${pad(t.getMonth() + 1)}-${pad(t.getDate())}`;
}

function tambahHariKe(t: Date, n: number): Date {
  const r = new Date(t);
  r.setDate(r.getDate() + n);
  return r;
}

function tambahBulanKe(t: Date, n: number): Date {
  const r = new Date(t);
  const hari = r.getDate();
  r.setDate(1);
  r.setMonth(r.getMonth() + n);
  const hariTerakhir = new Date(r.getFullYear(), r.getMonth() + 1, 0).getDate();
  r.setDate(Math.min(hari, hariTerakhir));
  return r;
}

export default function PlatformDetailPerusahaanPage() {
  const params = useParams<{ id: string }>();
  const id = Number(params.id);
  const { token } = useAuthStore();
  const [d, setD] = useState<DetailPerusahaanMaster | null>(null);
  const [gagal, setGagal] = useState<string | null>(null);
  const [sibuk, setSibuk] = useState(false);
  const [pesan, setPesan] = useState<string | null>(null);

  // Modal perpanjang.
  const [modal, setModal] = useState(false);
  const [mode, setMode] = useState<"bulan" | "tanggal">("bulan");
  const [bulan, setBulan] = useState(1);
  const [tanggal, setTanggal] = useState("");
  const [catatan, setCatatan] = useState("");
  const [salahModal, setSalahModal] = useState<string | null>(null);

  // Modal atur jangka waktu (penyesuaian manual dua arah).
  const [modalAtur, setModalAtur] = useState(false);
  const [modeAtur, setModeAtur] = useState<ModeAtur>("tambah_hari");
  const [jumlahAtur, setJumlahAtur] = useState(1);
  const [tanggalAtur, setTanggalAtur] = useState("");
  const [catatanAtur, setCatatanAtur] = useState("");
  const [salahAtur, setSalahAtur] = useState<string | null>(null);

  const muat = useCallback(() => {
    if (!token || !id) return;
    apiMaster
      .detailPerusahaan(token, id)
      .then((v) => {
        setD(v);
        setGagal(null);
      })
      .catch((e) =>
        setGagal(e instanceof Error ? e.message : "Gagal memuat detail perusahaan")
      );
  }, [token, id]);

  useEffect(() => {
    muat();
  }, [muat]);

  async function ubahStatus() {
    if (!token || !d) return;
    const suspend = d.perusahaan.status !== "suspend";
    const yakin = window.confirm(
      suspend
        ? `Tangguhkan ${d.perusahaan.nama}?\n\nSelama ditangguhkan, SEMUA akun perusahaan ini tidak dapat memakai InvenTrack (termasuk halaman langganan & pembayaran — billing ikut tertutup). Jalan keluarnya hanya lewat Tiket Pengaduan ke Master. Data perusahaan tidak dihapus.`
        : `Aktifkan kembali ${d.perusahaan.nama}?\n\nPerusahaan dapat memakai InvenTrack lagi sesuai masa langganannya.`
    );
    if (!yakin) return;
    setSibuk(true);
    setPesan(null);
    try {
      if (suspend) {
        await apiMaster.suspendPerusahaan(token, id, "Ditangguhkan dari panel Master");
      } else {
        await apiMaster.aktifkanPerusahaan(token, id);
      }
      setPesan(
        suspend
          ? "Perusahaan telah ditangguhkan."
          : "Perusahaan telah diaktifkan kembali."
      );
      muat();
    } catch (e) {
      setPesan(e instanceof Error ? e.message : "Tindakan gagal");
    } finally {
      setSibuk(false);
    }
  }

  async function perpanjang() {
    if (!token) return;
    setSalahModal(null);
    if (mode === "tanggal" && !tanggal) {
      setSalahModal("Pilih tanggal berakhir terlebih dahulu.");
      return;
    }
    setSibuk(true);
    try {
      const v = await apiMaster.perpanjangPerusahaan(token, id, {
        bulan: mode === "bulan" ? bulan : undefined,
        tanggal: mode === "tanggal" ? tanggal : undefined,
        catatan: catatan || undefined,
      });
      setModal(false);
      setCatatan("");
      setPesan(
        `Langganan diperpanjang manual — berlaku sampai ${(v.langganan.berakhir ?? "").slice(0, 10)} (${LABEL_STATUS_LANGGANAN[v.langganan.status_efektif] ?? v.langganan.status_efektif}).`
      );
      muat();
    } catch (e) {
      setSalahModal(e instanceof Error ? e.message : "Perpanjangan gagal");
    } finally {
      setSibuk(false);
    }
  }

  // Pratinjau masa berakhir baru, dihitung di klien dari berakhir
  // berjalan: tambah menumpuk dari berakhir berjalan bila masih di
  // masa depan (selain itu dari hari ini), kurangi menggeser
  // berakhir berjalan mundur, tetapkan memakai tanggal pilihan.
  function hitungBerakhirBaru(): string | null {
    if (modeAtur === "tetapkan_tanggal") {
      return tanggalAtur || null;
    }
    if (!d?.langganan.berakhir) return null;
    const berakhirJalan = parseTanggal(d.langganan.berakhir.slice(0, 10));
    const hariIni = parseTanggal(formatTanggal(new Date()));
    if (modeAtur === "tambah_hari" || modeAtur === "tambah_bulan") {
      const basis = berakhirJalan > hariIni ? berakhirJalan : hariIni;
      return formatTanggal(
        modeAtur === "tambah_hari"
          ? tambahHariKe(basis, jumlahAtur || 0)
          : tambahBulanKe(basis, jumlahAtur || 0)
      );
    }
    return formatTanggal(
      modeAtur === "kurangi_hari"
        ? tambahHariKe(berakhirJalan, -(jumlahAtur || 0))
        : tambahBulanKe(berakhirJalan, -(jumlahAtur || 0))
    );
  }

  async function aturJangkaWaktu() {
    if (!token || !d) return;
    setSalahAtur(null);
    if (modeAtur === "tetapkan_tanggal" && !tanggalAtur) {
      setSalahAtur("Pilih tanggal berakhir terlebih dahulu.");
      return;
    }
    if (modeAtur !== "tetapkan_tanggal" && (!jumlahAtur || jumlahAtur < 1)) {
      setSalahAtur("Jumlah hari/bulan minimal 1.");
      return;
    }
    const berakhirBaru = hitungBerakhirBaru();
    const hariIniStr = formatTanggal(new Date());
    const perluKonfirmasi =
      modeAtur === "kurangi_hari" ||
      modeAtur === "kurangi_bulan" ||
      (modeAtur === "tetapkan_tanggal" && tanggalAtur < hariIniStr);
    if (perluKonfirmasi) {
      const yakin = window.confirm(
        `Atur jangka waktu ${d.perusahaan.nama}?\n\nMasa berakhir berubah dari ${(d.langganan.berakhir ?? "").slice(0, 10) || "—"} menjadi ${berakhirBaru ?? "—"}. Pengurangan tidak boleh mendahului awal periode berjalan, dan bila tanggal baru sudah lampau perusahaan TERKUNCI seketika (langganan kedaluwarsa) sampai masa berlakunya ditambah lagi.\n\nLanjutkan?`
      );
      if (!yakin) return;
    }
    setSibuk(true);
    try {
      const v = await apiMaster.aturJangkaWaktuPerusahaan(token, id, {
        mode: modeAtur,
        hari:
          modeAtur === "tambah_hari" || modeAtur === "kurangi_hari"
            ? jumlahAtur
            : undefined,
        bulan:
          modeAtur === "tambah_bulan" || modeAtur === "kurangi_bulan"
            ? jumlahAtur
            : undefined,
        tanggal: modeAtur === "tetapkan_tanggal" ? tanggalAtur : undefined,
        konfirmasi: perluKonfirmasi ? true : undefined,
        catatan: catatanAtur || undefined,
      });
      setModalAtur(false);
      setCatatanAtur("");
      const berakhirHasil = (v.berakhir ?? v.langganan.berakhir ?? "").slice(0, 10);
      setPesan(
        `Jangka waktu langganan berhasil diatur — masa berakhir baru ${berakhirHasil} (${LABEL_STATUS_LANGGANAN[v.langganan.status_efektif] ?? v.langganan.status_efektif}).`
      );
      muat();
    } catch (e) {
      setSalahAtur(e instanceof Error ? e.message : "Pengaturan jangka waktu gagal");
    } finally {
      setSibuk(false);
    }
  }

  if (gagal) {
    return (
      <div>
        <h1 style={{ fontSize: 22 }}>Detail Perusahaan</h1>
        <div className="error">{gagal}</div>
      </div>
    );
  }
  if (!d) {
    return <p className="hint">Memuat detail perusahaan…</p>;
  }

  const l = d.langganan;
  const disuspend = d.perusahaan.status === "suspend";
  const berakhirBaruPratinjau = hitungBerakhirBaru();

  return (
    <div>
      <h1 style={{ fontSize: 22, margin: "0 0 4px" }}>{d.perusahaan.nama}</h1>
      <p className="hint" style={{ marginTop: 0 }}>
        Perusahaan #{d.perusahaan.id} • terdaftar {d.perusahaan.dibuat_pada.slice(0, 10)}
      </p>
      {pesan && <div className="ok-note">{pesan}</div>}

      <div
        style={{
          display: "grid",
          gap: 16,
          gridTemplateColumns: "repeat(auto-fit, minmax(320px, 1fr))",
          alignItems: "start",
          marginBottom: 16,
        }}
      >
        <div className="card">
          <h2 style={{ fontSize: 16, marginTop: 0 }}>Informasi & Langganan</h2>
          <table className="table">
            <tbody>
              <tr>
                <td style={{ width: 150 }}><b>Status efektif</b></td>
                <td>
                  <span style={{ ...gayaLencana, ...gayaStatusLangganan(l.status_efektif) }}>
                    {LABEL_STATUS_LANGGANAN[l.status_efektif] ?? l.status_efektif}
                  </span>
                </td>
              </tr>
              <tr>
                <td><b>Jenis berjalan</b></td>
                <td>{l.jenis ? (LABEL_JENIS_LANGGANAN[l.jenis] ?? l.jenis) : "—"}</td>
              </tr>
              <tr>
                <td><b>Berakhir</b></td>
                <td>
                  {l.berakhir ? `${l.berakhir.slice(0, 10)} (sisa ${l.sisa_hari} hari)` : "—"}
                </td>
              </tr>
              <tr>
                <td><b>Owner</b></td>
                <td>
                  {d.owner ? `${d.owner.nama} — ${d.owner.email}` : "—"}
                </td>
              </tr>
              <tr>
                <td><b>Hitungan</b></td>
                <td>
                  {d.hitungan.barang} barang • {d.hitungan.peminjaman} peminjaman •{" "}
                  {d.hitungan.pengajuan} pengajuan
                </td>
              </tr>
            </tbody>
          </table>
          <div style={{ display: "flex", gap: 8, marginTop: 12, flexWrap: "wrap" }}>
            <button className="btn" onClick={() => setModal(true)} disabled={sibuk}>
              Perpanjang Manual
            </button>
            <button className="btn ghost" onClick={() => setModalAtur(true)} disabled={sibuk}>
              Atur Jangka Waktu
            </button>
            {disuspend ? (
              <button className="btn ghost" onClick={ubahStatus} disabled={sibuk}>
                Aktifkan Kembali
              </button>
            ) : (
              <button
                className="btn ghost"
                style={{ color: "#b91c1c", borderColor: "#fca5a5" }}
                onClick={ubahStatus}
                disabled={sibuk}
              >
                Tangguhkan (Suspend)
              </button>
            )}
          </div>
        </div>

        <div className="card">
          <h2 style={{ fontSize: 16, marginTop: 0 }}>
            Akun Perusahaan ({d.akun.length})
          </h2>
          <div className="table-wrap">
            <table className="table">
              <thead>
                <tr>
                  <th>Nama</th>
                  <th>Email</th>
                  <th>Peran</th>
                  <th>Status</th>
                </tr>
              </thead>
              <tbody>
                {d.akun.map((a) => (
                  <tr key={a.id}>
                    <td>{a.nama}</td>
                    <td>{a.email}</td>
                    <td>
                      {a.peran}
                      {a.peran_tambahan ? ` + ${a.peran_tambahan}` : ""}
                    </td>
                    <td>{a.aktif ? "Aktif" : "Nonaktif"}</td>
                  </tr>
                ))}
              </tbody>
            </table>
          </div>
        </div>
      </div>

      <div
        style={{
          display: "grid",
          gap: 16,
          gridTemplateColumns: "repeat(auto-fit, minmax(320px, 1fr))",
          alignItems: "start",
        }}
      >
        <div className="card">
          <h2 style={{ fontSize: 16, marginTop: 0 }}>Riwayat Langganan</h2>
          <div className="table-wrap">
            <table className="table">
              <thead>
                <tr>
                  <th>Jenis</th>
                  <th>Paket</th>
                  <th>Mulai</th>
                  <th>Berakhir</th>
                  <th>Status</th>
                </tr>
              </thead>
              <tbody>
                {d.riwayat_langganan.map((s) => (
                  <tr key={s.id}>
                    <td>{LABEL_JENIS_LANGGANAN[s.jenis] ?? s.jenis}</td>
                    <td>{s.nama_paket ?? "—"}</td>
                    <td>{s.mulai.slice(0, 10)}</td>
                    <td>{s.berakhir.slice(0, 10)}</td>
                    <td>{s.status}</td>
                  </tr>
                ))}
                {d.riwayat_langganan.length === 0 && (
                  <tr>
                    <td colSpan={5} className="hint">Belum ada riwayat langganan.</td>
                  </tr>
                )}
              </tbody>
            </table>
          </div>
        </div>

        <div className="card">
          <h2 style={{ fontSize: 16, marginTop: 0 }}>Riwayat Pembayaran</h2>
          <div className="table-wrap">
            <table className="table">
              <thead>
                <tr>
                  <th>Order ID</th>
                  <th>Paket</th>
                  <th>Jumlah</th>
                  <th>Status</th>
                </tr>
              </thead>
              <tbody>
                {d.riwayat_pembayaran.map((p) => (
                  <tr key={p.id}>
                    <td style={{ fontSize: 12 }}>{p.order_id}</td>
                    <td>{p.nama_paket ?? "—"}</td>
                    <td>{rp(p.jumlah)}</td>
                    <td>
                      <span style={{ ...gayaLencana, ...gayaStatusBayar(p.status) }}>
                        {LABEL_STATUS_BAYAR[p.status] ?? p.status}
                      </span>
                    </td>
                  </tr>
                ))}
                {d.riwayat_pembayaran.length === 0 && (
                  <tr>
                    <td colSpan={4} className="hint">Belum ada pembayaran.</td>
                  </tr>
                )}
              </tbody>
            </table>
          </div>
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
              Perpanjang Manual — {d.perusahaan.nama}
            </h2>
            <p className="hint">
              Perpanjangan manual tercatat sebagai langganan jenis
              &quot;manual&quot; (tanpa pembayaran). Bila langganan masih
              berlaku, masa baru menumpuk dari tanggal berakhir berjalan.
            </p>
            {salahModal && <div className="error">{salahModal}</div>}
            <div className="field">
              <label>Cara perpanjangan</label>
              <div style={{ display: "flex", gap: 16 }}>
                <label className="check">
                  <input
                    type="radio"
                    name="mode-perpanjang"
                    checked={mode === "bulan"}
                    onChange={() => setMode("bulan")}
                  />{" "}
                  Tambah bulan
                </label>
                <label className="check">
                  <input
                    type="radio"
                    name="mode-perpanjang"
                    checked={mode === "tanggal"}
                    onChange={() => setMode("tanggal")}
                  />{" "}
                  Tanggal khusus
                </label>
              </div>
            </div>
            {mode === "bulan" ? (
              <div className="field">
                <label htmlFor="pp-bulan">Pilihan cepat</label>
                <div style={{ display: "flex", gap: 6 }}>
                  {[1, 6, 12].map((b) => (
                    <button
                      key={b}
                      type="button"
                      className={bulan === b ? "btn small" : "btn ghost small"}
                      onClick={() => setBulan(b)}
                    >
                      {b} bulan
                    </button>
                  ))}
                  <input
                    id="pp-bulan"
                    type="number"
                    min={1}
                    max={120}
                    value={bulan}
                    onChange={(e) => setBulan(Number(e.target.value))}
                    style={{ width: 90 }}
                  />
                </div>
              </div>
            ) : (
              <div className="field">
                <label htmlFor="pp-tanggal">Berlaku sampai tanggal</label>
                <input
                  id="pp-tanggal"
                  type="date"
                  value={tanggal}
                  onChange={(e) => setTanggal(e.target.value)}
                />
              </div>
            )}
            <div className="field">
              <label htmlFor="pp-catatan">Catatan (opsional)</label>
              <input
                id="pp-catatan"
                type="text"
                placeholder="Mis. kompensasi gangguan layanan"
                value={catatan}
                onChange={(e) => setCatatan(e.target.value)}
              />
            </div>
            <div className="modal-actions">
              <button className="btn ghost" onClick={() => setModal(false)} disabled={sibuk}>
                Batal
              </button>
              <button className="btn" onClick={perpanjang} disabled={sibuk}>
                {sibuk ? "Memproses…" : "Perpanjang Sekarang"}
              </button>
            </div>
          </div>
        </div>
      )}

      {modalAtur && (
        <div className="modal-back" onClick={() => !sibuk && setModalAtur(false)}>
          <div className="modal" onClick={(e) => e.stopPropagation()}>
            <button
              className="modal-x"
              onClick={() => setModalAtur(false)}
              disabled={sibuk}
              aria-label="Tutup"
            >
              ✕
            </button>
            <h2 style={{ marginTop: 0, fontSize: 18 }}>
              Atur Jangka Waktu — {d.perusahaan.nama}
            </h2>
            <p className="hint">
              Masa berakhir saat ini:{" "}
              {l.berakhir ? l.berakhir.slice(0, 10) : "—"} (status efektif{" "}
              {LABEL_STATUS_LANGGANAN[l.status_efektif] ?? l.status_efektif}).
              Penyesuaian ini tercatat sebagai langganan jenis
              &quot;penyesuaian&quot; (tanpa pembayaran).
            </p>
            {salahAtur && <div className="error">{salahAtur}</div>}
            <div className="field">
              <label>Mode penyesuaian</label>
              <div style={{ display: "flex", flexDirection: "column", gap: 6 }}>
                {(
                  [
                    ["tambah_hari", "Tambah hari"],
                    ["tambah_bulan", "Tambah bulan"],
                    ["kurangi_hari", "Kurangi hari"],
                    ["kurangi_bulan", "Kurangi bulan"],
                    ["tetapkan_tanggal", "Tetapkan tanggal berakhir"],
                  ] as [ModeAtur, string][]
                ).map(([nilai, label]) => (
                  <label key={nilai} className="check">
                    <input
                      type="radio"
                      name="mode-atur"
                      checked={modeAtur === nilai}
                      onChange={() => setModeAtur(nilai)}
                    />{" "}
                    {label}
                  </label>
                ))}
              </div>
            </div>
            {modeAtur === "tetapkan_tanggal" ? (
              <div className="field">
                <label htmlFor="aj-tanggal">Tanggal berakhir baru</label>
                <input
                  id="aj-tanggal"
                  type="date"
                  value={tanggalAtur}
                  onChange={(e) => setTanggalAtur(e.target.value)}
                />
              </div>
            ) : (
              <div className="field">
                <label htmlFor="aj-jumlah">
                  {modeAtur.endsWith("_hari") ? "Jumlah hari" : "Jumlah bulan"}
                </label>
                <input
                  id="aj-jumlah"
                  type="number"
                  min={1}
                  value={jumlahAtur}
                  onChange={(e) => setJumlahAtur(Number(e.target.value))}
                  style={{ width: 120 }}
                />
              </div>
            )}
            <p className="hint" style={{ marginTop: 0 }}>
              Berakhir baru: {berakhirBaruPratinjau ?? "—"}
            </p>
            <div className="field">
              <label htmlFor="aj-catatan">Catatan (opsional)</label>
              <input
                id="aj-catatan"
                type="text"
                placeholder="Mis. koreksi masa berlaku langganan"
                value={catatanAtur}
                onChange={(e) => setCatatanAtur(e.target.value)}
              />
            </div>
            <div className="modal-actions">
              <button className="btn ghost" onClick={() => setModalAtur(false)} disabled={sibuk}>
                Batal
              </button>
              <button className="btn" onClick={aturJangkaWaktu} disabled={sibuk}>
                {sibuk ? "Memproses…" : "Terapkan"}
              </button>
            </div>
          </div>
        </div>
      )}
    </div>
  );
}
