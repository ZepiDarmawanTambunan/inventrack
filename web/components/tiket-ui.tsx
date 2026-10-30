// Potongan tampilan tiket pengaduan (SaaS Fase 4) yang dipakai
// BERSAMA halaman tenant (/tiket) dan panel Master (/platform/
// tiket): chip status berwarna, lencana prioritas, bilah progres,
// dan utas percakapan (owner kanan / master kiri / sistem tengah).
"use client";

import type { TiketPesan } from "@/lib/api";

export const KATEGORI_TIKET = ["Teknis", "Pembayaran", "Akun", "Lainnya"];
export const PRIORITAS_TIKET = ["Rendah", "Sedang", "Tinggi"];
export const STATUS_TIKET_SEMUA = [
  "baru",
  "diproses",
  "menunggu",
  "selesai",
  "ditutup",
];

export const STATUS_TIKET: Record<
  string,
  { label: string; warna: string; latar: string }
> = {
  baru: { label: "Baru", warna: "#1d4ed8", latar: "#dbeafe" },
  diproses: { label: "Diproses", warna: "#92400e", latar: "#fef3c7" },
  menunggu: { label: "Menunggu Info", warna: "#6d28d9", latar: "#ede9fe" },
  selesai: { label: "Selesai", warna: "#065f46", latar: "#d1fae5" },
  ditutup: { label: "Ditutup", warna: "#4b5563", latar: "#e5e7eb" },
};

export function labelStatusTiket(status: string): string {
  return STATUS_TIKET[status]?.label ?? status;
}

export function ChipStatusTiket({ status }: { status: string }) {
  const s = STATUS_TIKET[status] ?? {
    label: status,
    warna: "#374151",
    latar: "#f3f4f6",
  };
  return (
    <span
      style={{
        fontSize: 11.5,
        fontWeight: 600,
        padding: "2px 8px",
        borderRadius: 999,
        color: s.warna,
        background: s.latar,
        whiteSpace: "nowrap",
      }}
    >
      {s.label}
    </span>
  );
}

const WARNA_PRIORITAS: Record<string, string> = {
  Tinggi: "#dc2626",
  Sedang: "#d97706",
  Rendah: "#6b7280",
};

export function LencanaPrioritas({ prioritas }: { prioritas: string }) {
  return (
    <span
      style={{
        fontSize: 12,
        fontWeight: 600,
        color: WARNA_PRIORITAS[prioritas] ?? "#374151",
      }}
    >
      ● {prioritas}
    </span>
  );
}

export function BilahProgres({ progres }: { progres: number }) {
  return (
    <span style={{ display: "inline-flex", alignItems: "center", gap: 8 }}>
      <span
        style={{
          display: "inline-block",
          width: 90,
          height: 8,
          borderRadius: 999,
          background: "#e5e7eb",
          overflow: "hidden",
          verticalAlign: "middle",
        }}
      >
        <span
          style={{
            display: "block",
            height: "100%",
            width: `${Math.max(0, Math.min(100, progres))}%`,
            background: progres >= 100 ? "#059669" : "#2563eb",
            borderRadius: 999,
          }}
        />
      </span>
      <small>{progres}%</small>
    </span>
  );
}

/** Waktu ringkas dari cap waktu server ("YYYY-MM-DD HH:MM:SS"). */
export function waktuTiket(s?: string): string {
  return s ? s.slice(0, 16) : "—";
}

/** Utas percakapan tiket: pesan perusahaan rata kanan, Master
 * rata kiri (dengan label pengirim), pesan sistem di tengah. */
export function UtasPesan({ pesan }: { pesan: TiketPesan[] }) {
  if (pesan.length === 0) {
    return <p className="hint">Belum ada pesan pada tiket ini.</p>;
  }
  return (
    <div style={{ display: "flex", flexDirection: "column", gap: 10 }}>
      {pesan.map((p) => {
        if (p.sisi === "sistem") {
          return (
            <div key={p.id} style={{ textAlign: "center" }}>
              <span
                style={{
                  display: "inline-block",
                  fontSize: 12,
                  color: "#6b7280",
                  background: "#f3f4f6",
                  borderRadius: 999,
                  padding: "3px 12px",
                }}
              >
                ⚙️ {p.isi} • {waktuTiket(p.dibuat_pada)}
              </span>
            </div>
          );
        }
        const pemilik = p.sisi === "owner";
        return (
          <div
            key={p.id}
            style={{
              alignSelf: pemilik ? "flex-end" : "flex-start",
              maxWidth: "78%",
              background: pemilik ? "#dbeafe" : "#f3f4f6",
              borderRadius: 12,
              padding: "8px 12px",
            }}
          >
            <div
              style={{
                fontSize: 11.5,
                fontWeight: 600,
                color: "#4b5563",
                marginBottom: 2,
              }}
            >
              {pemilik
                ? p.nama_pengirim ?? "Perusahaan"
                : `Master Platform${p.nama_pengirim ? ` — ${p.nama_pengirim}` : ""}`}
              {" • "}
              {waktuTiket(p.dibuat_pada)}
            </div>
            <div style={{ whiteSpace: "pre-wrap", fontSize: 14 }}>{p.isi}</div>
          </div>
        );
      })}
    </div>
  );
}
