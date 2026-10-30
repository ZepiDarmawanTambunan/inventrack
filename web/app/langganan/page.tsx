// Halaman Langganan (SaaS Fase 1): status langganan efektif
// perusahaan + daftar paket dari GET /billing/paket. Pembayaran
// online (Midtrans) menyusul di Fase 2 — fase ini halaman bersifat
// informatif agar layar kunci punya tujuan yang jelas.
"use client";

import { useEffect, useState } from "react";
import AppShell from "@/components/AppShell";
import { api, rp, type PaketLangganan } from "@/lib/api";
import { useAuthStore } from "@/store/auth";

const LABEL_STATUS: Record<string, string> = {
  trial: "Uji Coba (Trial)",
  aktif: "Aktif",
  kedaluwarsa: "Berakhir",
  suspend: "Ditangguhkan",
};

export default function LanggananPage() {
  const { token, user } = useAuthStore();
  const [paket, setPaket] = useState<PaketLangganan[]>([]);
  const [gagal, setGagal] = useState<string | null>(null);

  useEffect(() => {
    if (!token) return;
    api
      .plans(token)
      .then(setPaket)
      .catch((e) => setGagal(e instanceof Error ? e.message : "Gagal memuat paket"));
  }, [token]);

  const l = user?.langganan;

  return (
    <AppShell>
      <h1 style={{ fontSize: 22, margin: "0 0 4px" }}>Langganan</h1>
      <p className="hint" style={{ marginTop: 0 }}>
        Status langganan {user?.perusahaan?.nama ?? "perusahaan Anda"} di InvenTrack.
      </p>

      <div className="card" style={{ marginBottom: 16 }}>
        <h2 style={{ fontSize: 16, margin: "0 0 8px" }}>Status Saat Ini</h2>
        {l ? (
          <div style={{ display: "grid", gap: 4 }}>
            <div>
              Status: <b>{LABEL_STATUS[l.status_efektif] ?? l.status_efektif}</b>
              {l.jenis ? <> • Jenis: {l.jenis}</> : null}
            </div>
            {l.berakhir && (
              <div>
                Berlaku sampai: <b>{l.berakhir.slice(0, 10)}</b>
                {l.status_efektif !== "kedaluwarsa" && <> • Sisa {l.sisa_hari} hari</>}
              </div>
            )}
            {l.status_efektif === "kedaluwarsa" && (
              <p className="hint" style={{ margin: 0 }}>
                Langganan berakhir — aplikasi terkunci sampai langganan diperpanjang.
                Data inventaris Anda tetap aman tersimpan.
              </p>
            )}
            {l.status_efektif === "suspend" && (
              <p className="hint" style={{ margin: 0 }}>
                Perusahaan Anda sedang ditangguhkan oleh pengelola platform.
                Hubungi pengelola untuk mengaktifkan kembali.
              </p>
            )}
          </div>
        ) : (
          <p className="hint" style={{ margin: 0 }}>Memuat status langganan…</p>
        )}
      </div>

      <h2 style={{ fontSize: 16, margin: "0 0 8px" }}>Paket Langganan</h2>
      {gagal && <div className="error">{gagal}</div>}
      <div
        style={{
          display: "grid",
          gap: 12,
          gridTemplateColumns: "repeat(auto-fit, minmax(220px, 1fr))",
        }}
      >
        {paket.map((p) => (
          <div key={p.id} className="card">
            <b style={{ fontSize: 15 }}>{p.nama}</b>
            <div style={{ fontSize: 22, fontWeight: 700, margin: "6px 0" }}>
              {rp(p.harga)}
            </div>
            <div className="hint" style={{ margin: 0 }}>
              {p.durasi_bulan} bulan{p.keterangan ? ` • ${p.keterangan}` : ""}
            </div>
          </div>
        ))}
      </div>
      <p className="hint" style={{ marginTop: 16 }}>
        Pembayaran online akan tersedia pada pembaruan berikutnya. Untuk
        perpanjangan saat ini, hubungi pengelola platform InvenTrack —
        perpanjangan akan ditambahkan dari masa berakhir langganan Anda
        saat ini, bukan dari tanggal pembayaran.
      </p>
    </AppShell>
  );
}
