// Komponen unggah bukti M2 — memilih berkas lalu mengunggahnya ke
// POST /api/v1/evidence dengan konteks rujukannya (ref_tipe/ref_id/jenis).
// Dipakai berulang oleh halaman Gudang, BAST, Label, dan Peminjaman:
// bukti diunggah DULU, transaksi dibuat sesudahnya (gerbang bukti di backend).
"use client";

import { useState } from "react";
import { api } from "@/lib/api";

export default function EvidenceUpload({
  token,
  refTipe,
  refId,
  jenis,
  kodeAset,
  label,
  wajib,
  onUploaded,
}: {
  token: string;
  refTipe: string;
  refId: string;
  jenis: string;
  kodeAset?: string;
  label: string;
  wajib?: string; // "wajib" | "wajib-bersyarat"
  onUploaded?: () => void;
}) {
  const [state, setState] = useState<"idle" | "uploading" | "done" | "error">("idle");
  const [msg, setMsg] = useState("");

  async function handle(file: File | null) {
    if (!file) return;
    if (!refId) {
      setState("error");
      setMsg("Isi dulu konteksnya (nomor PO / pilih barang) sebelum mengunggah bukti.");
      return;
    }
    setState("uploading");
    try {
      await api.uploadEvidence(token, { ref_tipe: refTipe, ref_id: refId, jenis, kode_aset: kodeAset }, file);
      setState("done");
      setMsg(`Terunggah: ${file.name}`);
      onUploaded?.();
    } catch (e) {
      setState("error");
      setMsg(e instanceof Error ? e.message : "Unggahan gagal");
    }
  }

  return (
    <div className="field">
      <label>
        {label} {wajib && <span className="badge">{wajib}</span>}
        {state === "done" && <span className="badge" style={{ marginLeft: 6 }}>✓ terunggah</span>}
      </label>
      <input
        type="file"
        accept="image/*,.pdf"
        disabled={!refId || state === "uploading"}
        onChange={(e) => handle(e.target.files?.[0] || null)}
      />
      {msg && <span className="hint" style={state === "error" ? { color: "var(--danger)" } : undefined}>{msg}</span>}
    </div>
  );
}
