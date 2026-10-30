// Label & gaya bersama halaman panel Master (/platform/*) —
// status langganan, jenis langganan, dan status pembayaran dalam
// Bahasa Indonesia, konsisten dengan halaman Langganan tenant.

export const LABEL_STATUS_LANGGANAN: Record<string, string> = {
  trial: "Uji Coba (Trial)",
  aktif: "Aktif",
  kedaluwarsa: "Kedaluwarsa",
  suspend: "Ditangguhkan",
};

export const LABEL_JENIS_LANGGANAN: Record<string, string> = {
  trial: "Uji Coba (Trial)",
  berbayar: "Paket Berbayar",
  manual: "Perpanjangan Manual Master",
  penyesuaian: "Penyesuaian Master",
};

export const LABEL_STATUS_BAYAR: Record<string, string> = {
  menunggu: "Menunggu Pembayaran",
  lunas: "Lunas",
  gagal: "Gagal",
  kedaluwarsa: "Kedaluwarsa",
};

/** Gaya lencana (badge) untuk status langganan efektif. */
export function gayaStatusLangganan(status: string): {
  color: string;
  background: string;
} {
  switch (status) {
    case "aktif":
      return { color: "#14532d", background: "#dcfce7" };
    case "trial":
      return { color: "#1e3a8a", background: "#dbeafe" };
    case "suspend":
      return { color: "#7c2d12", background: "#ffedd5" };
    default:
      return { color: "#7f1d1d", background: "#fee2e2" };
  }
}

/** Gaya lencana untuk status pembayaran. */
export function gayaStatusBayar(status: string): {
  color: string;
  background: string;
} {
  switch (status) {
    case "lunas":
      return { color: "#14532d", background: "#dcfce7" };
    case "menunggu":
      return { color: "#713f12", background: "#fef9c3" };
    default:
      return { color: "#7f1d1d", background: "#fee2e2" };
  }
}

export const gayaLencana: React.CSSProperties = {
  display: "inline-block",
  fontSize: 11.5,
  fontWeight: 600,
  padding: "2px 8px",
  borderRadius: 999,
  whiteSpace: "nowrap",
};
