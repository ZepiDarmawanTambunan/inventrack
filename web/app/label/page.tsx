// Label & Cetak (M2) — antrean aset "Menunggu Pelabelan", data label
// (kode + payload QR teks), verifikasi foto label tertempel → status
// "Siap Digunakan", fallback label sementara tulis tangan, dan galeri
// bukti per barang (Detail Barang versi ringkas).
"use client";

import { useCallback, useEffect, useState } from "react";
import AppShell from "@/components/AppShell";
import { useHak } from "@/lib/hak";
import EvidenceUpload from "@/components/EvidenceUpload";
import { api, type Evidence, type Item } from "@/lib/api";
import { useAuthStore } from "@/store/auth";


export default function LabelPage() {
  const { token, user } = useAuthStore();
  const [pending, setPending] = useState<Item[]>([]);
  const [selected, setSelected] = useState<Item | null>(null);
  const [label, setLabel] = useState<{ kode: string; nama: string; qr_payload: string; label_teks: string } | null>(null);
  const [gallery, setGallery] = useState<Evidence[]>([]);
  const [error, setError] = useState<string | null>(null);
  const [notice, setNotice] = useState<string | null>(null);
  const [sibuk, setSibuk] = useState(false);
  const { boleh } = useHak();
  const bolehTulis = boleh("labels.verify");

  const load = useCallback(() => {
    if (!token) return;
    api.pendingLabels(token).then(setPending).catch((e: Error) => setError(e.message));
  }, [token]);
  useEffect(load, [load]);

  async function select(it: Item) {
    setSelected(it);
    setLabel(null); setGallery([]);
    if (!token) return;
    api.labelData(token, it.id).then(setLabel).catch((e: Error) => setError(e.message));
    api.evidenceByAsset(token, it.kode).then(setGallery).catch((e: Error) => setError(e.message));
  }

  async function verify() {
    if (!token || !selected || sibuk) return;
    setSibuk(true);
    try {
      const it = await api.verifyLabel(token, selected.id);
      setNotice(`${it.kode} terverifikasi — status sekarang: ${it.status}.`);
      setSelected(null); load();
    } catch (e) { setError(e instanceof Error ? e.message : "Gagal verifikasi"); }
    finally { setSibuk(false); }
  }

  async function temp() {
    if (!token || !selected || sibuk) return;
    setSibuk(true);
    try {
      await api.tempLabel(token, selected.id, `Label sementara tulis tangan berkode ${selected.kode}`);
      setNotice(`Label sementara terpasang untuk ${selected.kode} — label cetak tetap wajib ditempel & diverifikasi.`);
      load();
    } catch (e) { setError(e instanceof Error ? e.message : "Gagal"); }
    finally { setSibuk(false); }
  }

  return (
    <AppShell>
      <h1>Label & Cetak</h1>
      <p className="page-sub">Tahap Pelabelan → Verifikasi pada siklus aset: cetak label, tempel, foto sebagai bukti, selesai.</p>
      {error && <div className="error">{error}</div>}
      {notice && <div className="ok-note">{notice}</div>}
      <div className="grid" style={{ gridTemplateColumns: "repeat(auto-fit,minmax(320px,1fr))", alignItems: "start" }}>
        <div className="card">
          <h3 style={{ marginTop: 0 }}>Menunggu Pelabelan ({pending.length})</h3>
          {pending.map((it) => (
            <div key={it.id} style={{ display: "flex", justifyContent: "space-between", gap: 8, padding: "8px 0", borderBottom: "1px solid var(--line)" }}>
              <div><b style={{ fontFamily: "monospace", fontSize: 12.5 }}>{it.kode}</b><br />{it.nama}
                {it.label_sementara && <span className="badge plain" style={{ marginLeft: 6 }}>label sementara</span>}
                {it.gr_ref && <><br /><span className="hint">dari {it.gr_ref}</span></>}
              </div>
              <button className="btn ghost small" onClick={() => select(it)}>Pilih</button>
            </div>
          ))}
          {pending.length === 0 && <p className="hint">Tidak ada antrean pelabelan.</p>}
        </div>

        {selected && (
          <div className="card">
            <h3 style={{ marginTop: 0 }}>Label — {selected.kode}</h3>
            <div style={{ border: "2px dashed var(--line)", borderRadius: 10, padding: 16, textAlign: "center", marginBottom: 12 }}>
              <div style={{ fontFamily: "monospace", fontWeight: 700, fontSize: 18 }}>{label?.kode || selected.kode}</div>
              <div>{label?.nama || selected.nama}</div>
              <div className="hint">Payload QR: {label?.qr_payload || selected.kode}</div>
              <div style={{ fontSize: 28, letterSpacing: 2 }}>▦▦▦</div>
              <div className="hint">Kode QR digambar dari payload teks kode aset saat dicetak.</div>
            </div>
            <button className="btn ghost small" onClick={() => window.print()}>Cetak Label</button>
            {bolehTulis && token && (
              <>
                <div style={{ marginTop: 14 }}>
                  <EvidenceUpload token={token} refTipe="items" refId={selected.kode} jenis="foto_label" kodeAset={selected.kode}
                    label="Foto label tertempel (verifikasi)" wajib="wajib" onUploaded={() => select(selected)} />
                </div>
                <div style={{ display: "flex", gap: 8, flexWrap: "wrap" }}>
                  <button className="btn" disabled={sibuk} onClick={verify}>{sibuk ? "Memproses…" : "Verifikasi → Siap Digunakan"}</button>
                  <button className="btn ghost" disabled={sibuk} onClick={temp}>Pasang Label Sementara</button>
                </div>
              </>
            )}
            <h4>Galeri Bukti — {selected.kode}</h4>
            {gallery.length === 0 && <p className="hint">Belum ada bukti terunggah untuk barang ini.</p>}
            {gallery.map((e) => (
              <div key={e.id} style={{ fontSize: 13, padding: "6px 0", borderBottom: "1px solid var(--line)" }}>
                <b>{e.jenis}</b> — {e.nama_berkas}<br /><span className="hint">Watermark: {e.watermark}</span>
              </div>
            ))}
          </div>
        )}
      </div>
    </AppShell>
  );
}
