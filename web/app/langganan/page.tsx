// Halaman Langganan (SaaS Fase 2): status langganan perusahaan,
// kisi paket dengan pembayaran Midtrans Snap, dan riwayat
// langganan & pembayaran perusahaan sendiri.
//
// Alur bayar: klik "Pilih & Bayar" → POST /billing/checkout →
// snap.pay(token). Callback Snap di browser HANYA memberi kabar
// awal — pelunasan resmi ditentukan webhook server; sesudah popup
// selesai halaman menyegarkan status dari /billing/status.
"use client";

import { useCallback, useEffect, useRef, useState } from "react";
import AppShell from "@/components/AppShell";
import {
  api,
  rp,
  type KonfigurasiPublik,
  type PaketLangganan,
  type StatusBilling,
} from "@/lib/api";
import { useHak } from "@/lib/hak";
import { useAuthStore } from "@/store/auth";

// Shim tipe Snap JS (dimuat dinamis dari CDN Midtrans).
interface SnapHasil {
  order_id?: string;
  status_code?: string;
  transaction_status?: string;
}
declare global {
  interface Window {
    snap?: {
      pay: (
        token: string,
        opsi: {
          onSuccess?: (h: SnapHasil) => void;
          onPending?: (h: SnapHasil) => void;
          onError?: (h: SnapHasil) => void;
          onClose?: () => void;
        }
      ) => void;
    };
  }
}

const LABEL_STATUS: Record<string, string> = {
  trial: "Uji Coba (Trial)",
  aktif: "Aktif",
  kedaluwarsa: "Berakhir",
  suspend: "Ditangguhkan",
};

const LABEL_JENIS: Record<string, string> = {
  trial: "Uji Coba (Trial)",
  berbayar: "Paket Berbayar",
  manual: "Perpanjangan Manual oleh Master",
};

const LABEL_BAYAR: Record<string, string> = {
  menunggu: "Menunggu Pembayaran",
  lunas: "Lunas",
  gagal: "Gagal",
  kedaluwarsa: "Kedaluwarsa",
};

/** Muat snap.js sekali (src & client key menurut konfigurasi platform). */
function muatSnap(cfg: KonfigurasiPublik): Promise<void> {
  if (typeof window === "undefined") return Promise.resolve();
  if (window.snap) return Promise.resolve();
  const host =
    cfg.midtrans_mode === "production"
      ? "https://app.midtrans.com"
      : "https://app.sandbox.midtrans.com";
  return new Promise((resolve, reject) => {
    const skrip = document.createElement("script");
    skrip.src = `${host}/snap/snap.js`;
    skrip.setAttribute("data-client-key", cfg.midtrans_client_key);
    skrip.onload = () => resolve();
    skrip.onerror = () => reject(new Error("Skrip pembayaran gagal dimuat"));
    document.head.appendChild(skrip);
  });
}

/** Persentase masa berjalan langganan (0–100) dari mulai→berakhir. */
function persenBerjalan(mulai?: string, berakhir?: string): number | null {
  if (!mulai || !berakhir) return null;
  const a = new Date(mulai.replace(" ", "T")).getTime();
  const b = new Date(berakhir.replace(" ", "T")).getTime();
  if (isNaN(a) || isNaN(b) || b <= a) return null;
  const p = ((Date.now() - a) / (b - a)) * 100;
  return Math.max(0, Math.min(100, p));
}

export default function LanggananPage() {
  const { token, user, refreshMe } = useAuthStore();
  const { boleh } = useHak();
  const bolehBayar = boleh("billing.kelola");
  const [paket, setPaket] = useState<PaketLangganan[]>([]);
  const [status, setStatus] = useState<StatusBilling | null>(null);
  const [cfg, setCfg] = useState<KonfigurasiPublik | null>(null);
  const [gagal, setGagal] = useState<string | null>(null);
  const [pesan, setPesan] = useState<string | null>(null);
  const [sibuk, setSibuk] = useState<number | null>(null);
  const popupTerbuka = useRef(false);

  const muatStatus = useCallback(() => {
    if (!token || !bolehBayar) return;
    api
      .billingStatus(token)
      .then(setStatus)
      .catch(() => {
        /* status rinci gagal dimuat — kartu ringkas dari /auth/me tetap tampil */
      });
  }, [token, bolehBayar]);

  useEffect(() => {
    if (!token) return;
    api
      .plans(token)
      .then(setPaket)
      .catch((e) => setGagal(e instanceof Error ? e.message : "Gagal memuat paket"));
    api.publicConfig(token).then(setCfg).catch(() => setCfg(null));
    muatStatus();
  }, [token, muatStatus]);

  async function bayar(p: PaketLangganan) {
    if (!token || !cfg) return;
    setGagal(null);
    setPesan(null);
    setSibuk(p.id);
    try {
      const hasil = await api.billingCheckout(token, p.id);
      await muatSnap(cfg);
      if (!window.snap) throw new Error("Skrip pembayaran belum siap");
      popupTerbuka.current = true;
      window.snap.pay(hasil.snap_token, {
        onSuccess: () => {
          popupTerbuka.current = false;
          setSibuk(null);
          setPesan(
            "Pembayaran diterima. Konfirmasi resmi dicatat server kami (webhook Midtrans) — status langganan diperbarui otomatis; bila belum berubah dalam beberapa menit, muat ulang halaman ini."
          );
          muatStatus();
          void refreshMe();
        },
        onPending: () => {
          popupTerbuka.current = false;
          setSibuk(null);
          setPesan(
            "Pembayaran Anda menunggu penyelesaian (mis. transfer bank belum diterima). Status akan diperbarui otomatis begitu pembayaran terkonfirmasi."
          );
          muatStatus();
        },
        onError: () => {
          popupTerbuka.current = false;
          setSibuk(null);
          setGagal("Pembayaran gagal diproses oleh Midtrans. Silakan coba lagi.");
          muatStatus();
        },
        onClose: () => {
          if (popupTerbuka.current) {
            popupTerbuka.current = false;
            setSibuk(null);
            setPesan("Jendela pembayaran ditutup sebelum selesai — tidak ada tagihan yang dilunasi.");
            muatStatus();
          }
        },
      });
    } catch (e) {
      setSibuk(null);
      setGagal(e instanceof Error ? e.message : "Checkout gagal dimulai");
    }
  }

  const l = status?.langganan;
  const ringkas = user?.langganan;
  const statusEfektif = l?.status_efektif ?? ringkas?.status_efektif;
  const jenis = l?.jenis ?? ringkas?.jenis;
  const berakhir = l?.berakhir ?? ringkas?.berakhir;
  const sisaHari = l?.sisa_hari ?? ringkas?.sisa_hari ?? 0;
  const persen = persenBerjalan(l?.mulai, berakhir);
  const terkonfigurasi = cfg?.midtrans_terkonfigurasi ?? false;

  return (
    <AppShell>
      <h1 style={{ fontSize: 22, margin: "0 0 4px" }}>Langganan</h1>
      <p className="hint" style={{ marginTop: 0 }}>
        Status langganan {user?.perusahaan?.nama ?? "perusahaan Anda"} di InvenTrack.
      </p>

      {pesan && (
        <div
          className="card"
          style={{ borderColor: "#15803d", background: "#f0fdf4", marginBottom: 12 }}
        >
          <p style={{ margin: 0 }}>{pesan}</p>
        </div>
      )}
      {gagal && (
        <div className="error" style={{ marginBottom: 12 }}>
          {gagal}
        </div>
      )}

      <div className="card" style={{ marginBottom: 16 }}>
        <h2 style={{ fontSize: 16, margin: "0 0 8px" }}>Status Saat Ini</h2>
        {statusEfektif ? (
          <div style={{ display: "grid", gap: 4 }}>
            <div>
              Status: <b>{LABEL_STATUS[statusEfektif] ?? statusEfektif}</b>
              {jenis ? <> • Jenis: {LABEL_JENIS[jenis] ?? jenis}</> : null}
              {l?.nama_paket ? <> • Paket: {l.nama_paket}</> : null}
            </div>
            {l?.mulai && (
              <div>
                Mulai: <b>{l.mulai.slice(0, 10)}</b>
              </div>
            )}
            {berakhir && (
              <div>
                Berlaku sampai: <b>{berakhir.slice(0, 10)}</b>
                {statusEfektif !== "kedaluwarsa" && <> • Sisa {sisaHari} hari</>}
              </div>
            )}
            {persen !== null && statusEfektif !== "kedaluwarsa" && (
              <div style={{ marginTop: 6 }}>
                <div
                  style={{
                    height: 8,
                    borderRadius: 4,
                    background: "#e5e7eb",
                    overflow: "hidden",
                    maxWidth: 420,
                  }}
                >
                  <div
                    style={{
                      height: "100%",
                      width: `${persen.toFixed(1)}%`,
                      background: persen > 80 ? "#d97706" : "#2563eb",
                    }}
                  />
                </div>
                <div className="hint" style={{ marginTop: 4 }}>
                  {persen.toFixed(0)}% masa langganan berjalan
                </div>
              </div>
            )}
            {statusEfektif === "kedaluwarsa" && (
              <p className="hint" style={{ margin: 0 }}>
                Langganan berakhir — aplikasi terkunci sampai langganan diperpanjang.
                Data inventaris Anda tetap aman tersimpan.
              </p>
            )}
            {statusEfektif === "suspend" && (
              <p className="hint" style={{ margin: 0 }}>
                Perusahaan Anda sedang ditangguhkan oleh pengelola platform.
                Hubungi pengelola untuk mengaktifkan kembali.
              </p>
            )}
          </div>
        ) : (
          <p className="hint" style={{ margin: 0 }}>
            Memuat status langganan…
          </p>
        )}
      </div>

      <h2 style={{ fontSize: 16, margin: "0 0 8px" }}>Paket Langganan</h2>
      {cfg && !terkonfigurasi && (
        <p className="hint" style={{ marginTop: 0 }}>
          Pembayaran online belum diaktifkan oleh pengelola platform — tombol bayar
          nonaktif untuk sementara. Perpanjangan manual dapat diminta ke pengelola
          platform.
        </p>
      )}
      <div
        style={{
          display: "grid",
          gap: 12,
          gridTemplateColumns: "repeat(auto-fit, minmax(220px, 1fr))",
          marginBottom: 16,
        }}
      >
        {paket.map((p) => (
          <div key={p.id} className="card">
            <b style={{ fontSize: 15 }}>{p.nama}</b>
            <div style={{ fontSize: 22, fontWeight: 700, margin: "6px 0" }}>
              {rp(p.harga)}
            </div>
            <div className="hint" style={{ margin: "0 0 10px" }}>
              {p.durasi_bulan} bulan{p.keterangan ? ` • ${p.keterangan}` : ""}
            </div>
            {bolehBayar ? (
              <button
                className="btn"
                disabled={!terkonfigurasi || sibuk !== null}
                onClick={() => void bayar(p)}
              >
                {sibuk === p.id ? "Memproses…" : "Pilih & Bayar"}
              </button>
            ) : (
              <p className="hint" style={{ margin: 0 }}>
                Pembayaran hanya dapat dilakukan oleh Owner perusahaan.
              </p>
            )}
          </div>
        ))}
      </div>
      <p className="hint" style={{ marginTop: 0 }}>
        Perpanjangan selalu ditambahkan dari masa berakhir langganan Anda saat ini —
        membayar lebih awal tidak menghanguskan sisa waktu. Pelunasan tercatat resmi
        begitu Midtrans mengonfirmasi pembayaran ke server kami.
      </p>

      {status && (
        <>
          <h2 style={{ fontSize: 16, margin: "16px 0 8px" }}>Riwayat Pembayaran</h2>
          {status.riwayat_pembayaran.length === 0 ? (
            <p className="hint">Belum ada pembayaran tercatat.</p>
          ) : (
            <div className="table-wrap" style={{ marginBottom: 16 }}>
              <table>
                <thead>
                  <tr>
                    <th>Tanggal</th>
                    <th>Order ID</th>
                    <th>Paket</th>
                    <th>Jumlah</th>
                    <th>Status</th>
                  </tr>
                </thead>
                <tbody>
                  {status.riwayat_pembayaran.map((p) => (
                    <tr key={p.id}>
                      <td>{(p.dibuat_pada ?? "").slice(0, 10)}</td>
                      <td>{p.order_id}</td>
                      <td>{p.nama_paket ?? "—"}</td>
                      <td>{rp(p.jumlah)}</td>
                      <td>{LABEL_BAYAR[p.status] ?? p.status}</td>
                    </tr>
                  ))}
                </tbody>
              </table>
            </div>
          )}

          <h2 style={{ fontSize: 16, margin: "0 0 8px" }}>Riwayat Langganan</h2>
          {status.riwayat_langganan.length === 0 ? (
            <p className="hint">Belum ada riwayat langganan.</p>
          ) : (
            <div className="table-wrap">
              <table>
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
                  {status.riwayat_langganan.map((s) => (
                    <tr key={s.id}>
                      <td>{LABEL_JENIS[s.jenis] ?? s.jenis}</td>
                      <td>{s.nama_paket ?? "—"}</td>
                      <td>{s.mulai.slice(0, 10)}</td>
                      <td>{s.berakhir.slice(0, 10)}</td>
                      <td>{s.status === "aktif" ? "Berjalan" : "Selesai"}</td>
                    </tr>
                  ))}
                </tbody>
              </table>
            </div>
          )}
        </>
      )}
    </AppShell>
  );
}
