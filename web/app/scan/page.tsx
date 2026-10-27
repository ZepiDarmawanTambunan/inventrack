// Scan QR (M4) — pintu masuk aksi lapangan dari HP: pindai label QR
// barang (payload = kode aset dari modul Label) lewat kamera bila
// tersedia, atau KETIK/TEMPEL kode aset (jalur fallback yang pasti
// jalan). Aksi cepat yang tampil dihitung backend sesuai peran:
// detail, ajukan pinjam, lapor rusak, tandai opname, verifikasi label.
"use client";

import Link from "next/link";
import { useEffect, useRef, useState } from "react";
import AppShell from "@/components/AppShell";
import { apiM4, rp, type ScanResult } from "@/lib/api";
import { useAuthStore } from "@/store/auth";

type DetectorWindow = Window & {
  BarcodeDetector?: new (opts?: { formats?: string[] }) => {
    detect: (src: HTMLVideoElement) => Promise<{ rawValue: string }[]>;
  };
};

const LABEL_AKSI: Record<string, string> = {
  detail: "Lihat Detail",
  ajukan_pinjam: "Ajukan Peminjaman",
  lapor_rusak: "Lapor Rusak",
  tandai_opname: "Tandai di Sesi Opname",
  verifikasi_label: "Verifikasi Label",
};

const TUJUAN_AKSI: Record<string, string> = {
  detail: "/inventaris",
  ajukan_pinjam: "/peminjaman",
  tandai_opname: "/opname",
  verifikasi_label: "/label",
};

export default function ScanPage() {
  const { token } = useAuthStore();
  const [kode, setKode] = useState("");
  const [hasil, setHasil] = useState<ScanResult | null>(null);
  const [error, setError] = useState<string | null>(null);
  const [notice, setNotice] = useState<string | null>(null);
  const [kamera, setKamera] = useState(false);
  const [catatanRusak, setCatatanRusak] = useState("");
  const [sibuk, setSibuk] = useState(false);
  const videoRef = useRef<HTMLVideoElement | null>(null);
  const timerRef = useRef<ReturnType<typeof setInterval> | null>(null);

  async function cari(k: string) {
    if (!token || !k.trim()) return;
    setError(null);
    setNotice(null);
    setHasil(null);
    try {
      setHasil(await apiM4.scan(token, k.trim()));
    } catch (e) {
      setError(e instanceof Error ? e.message : "Kode tidak ditemukan");
    }
  }

  async function mulaiKamera() {
    setError(null);
    const w = window as DetectorWindow;
    if (!navigator.mediaDevices?.getUserMedia) {
      setError("Kamera tidak tersedia di perangkat/browser ini — gunakan jalur ketik/tempel kode aset di bawah.");
      return;
    }
    if (!w.BarcodeDetector) {
      setError("Decoder QR (BarcodeDetector) tidak didukung browser ini — kamera tidak dipakai; gunakan jalur ketik/tempel kode aset.");
      return;
    }
    try {
      const stream = await navigator.mediaDevices.getUserMedia({ video: { facingMode: "environment" } });
      setKamera(true);
      requestAnimationFrame(async () => {
        const video = videoRef.current;
        if (!video) return;
        video.srcObject = stream;
        await video.play().catch(() => {});
        const detector = new w.BarcodeDetector!({ formats: ["qr_code"] });
        timerRef.current = setInterval(async () => {
          try {
            const codes = await detector.detect(video);
            if (codes.length > 0 && codes[0].rawValue) {
              berhentiKamera();
              setKode(codes[0].rawValue);
              cari(codes[0].rawValue);
            }
          } catch {
            /* frame belum siap — abaikan */
          }
        }, 600);
      });
    } catch {
      setError("Izin kamera ditolak atau kamera sibuk — gunakan jalur ketik/tempel kode aset.");
    }
  }

  function berhentiKamera() {
    if (timerRef.current) clearInterval(timerRef.current);
    const video = videoRef.current;
    const stream = video?.srcObject as MediaStream | null;
    stream?.getTracks().forEach((t) => t.stop());
    setKamera(false);
  }

  useEffect(() => () => berhentiKamera(), []);

  async function laporRusak() {
    if (!token || !hasil || sibuk) return;
    setSibuk(true);
    try {
      await apiM4.laporRusak(token, hasil.barang.kode, catatanRusak || "Dilaporkan rusak dari lapangan");
      setNotice(`Laporan rusak untuk ${hasil.barang.kode} tercatat — Admin Inventaris menerima notifikasi internal.`);
      setCatatanRusak("");
    } catch (e) {
      setError(e instanceof Error ? e.message : "Laporan gagal");
    } finally {
      setSibuk(false);
    }
  }

  return (
    <AppShell>
      <h1>Scan QR Barang</h1>
      <p className="page-sub">Pindai label QR pada barang, atau ketik/tempel kode asetnya (cth. INV-ELK-0007). Aksi yang muncul mengikuti peran Anda.</p>
      {error && <div className="error">{error}</div>}
      {notice && <div className="ok-note">{notice}</div>}

      <div className="card" style={{ marginBottom: 14, maxWidth: 560 }}>
        <div style={{ display: "flex", gap: 8, flexWrap: "wrap", marginBottom: 10 }}>
          {!kamera
            ? <button className="btn" onClick={mulaiKamera}>Buka Kamera & Pindai QR</button>
            : <button className="btn ghost" onClick={berhentiKamera}>Tutup Kamera</button>}
        </div>
        {kamera && (
          <video ref={videoRef} playsInline muted style={{ width: "100%", borderRadius: 10, background: "#111" }} />
        )}
        <form
          onSubmit={(e) => { e.preventDefault(); cari(kode); }}
          style={{ display: "flex", gap: 8, marginTop: 10 }}
        >
          <input
            aria-label="Kode aset"
            placeholder="Ketik / tempel kode aset…"
            value={kode}
            onChange={(e) => setKode(e.target.value)}
            style={{ flex: 1, fontFamily: "monospace" }}
          />
          <button className="btn" type="submit">Cari Barang</button>
        </form>
      </div>

      {hasil && (
        <div className="card" style={{ maxWidth: 560 }}>
          <h3 style={{ marginTop: 0 }}>{hasil.barang.kode} — {hasil.barang.nama}</h3>
          <p className="hint" style={{ marginTop: 0 }}>
            {hasil.barang.kategori} · {hasil.barang.lokasi} ({hasil.barang.unit_kerja})<br />
            Penanggung jawab: {hasil.barang.penanggung_jawab} · Kondisi: {hasil.barang.kondisi} · Status: {hasil.barang.status}<br />
            Nilai buku: {rp(hasil.barang.nilai_buku)}
            {hasil.sesi_opname_aktif_no && <><br />Barang ini ada di sesi opname DRAF {hasil.sesi_opname_aktif_no}.</>}
          </p>
          <div style={{ display: "flex", gap: 8, flexWrap: "wrap" }}>
            {hasil.aksi.map((a) =>
              a === "lapor_rusak" ? null : (
                <Link key={a} className="btn small" href={TUJUAN_AKSI[a] || "/inventaris"}>
                  {LABEL_AKSI[a] || a}
                </Link>
              )
            )}
          </div>
          {hasil.aksi.includes("lapor_rusak") && (
            <div style={{ display: "flex", gap: 8, marginTop: 12, flexWrap: "wrap" }}>
              <input
                aria-label="Catatan kerusakan"
                placeholder="Catatan kerusakan…"
                value={catatanRusak}
                onChange={(e) => setCatatanRusak(e.target.value)}
                style={{ flex: 1, minWidth: 200 }}
              />
              <button className="btn small" disabled={sibuk} onClick={laporRusak}>{sibuk ? "Mengirim…" : "Kirim Lapor Rusak"}</button>
            </div>
          )}
        </div>
      )}
    </AppShell>
  );
}
