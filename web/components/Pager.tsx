// Komponen bersama ronde UX (2026-11-04, S36): SATU pola
// pagination & indikator memuat untuk semua daftar.
//
// Pager meniru persis markup yang lahir lebih dulu di halaman
// Tiket & panel Master (Fase 3/4): tombol "← Sebelumnya" /
// "Berikutnya →" + keterangan "Halaman X dari Y • N <satuan>".
// Halaman-halaman itu tetap memakai markup bawaannya; halaman
// yang baru terpaginasi di ronde ini (inventaris, peminjaman,
// mutasi, dst.) memakai komponen ini agar tampilannya identik.
//
// BarisMemuat adalah baris indikator muat di dalam tabel — pola
// yang sama dengan sel "Memuat…" di daftar Master/tiket — supaya
// tidak ada lagi halaman yang menampilkan teks kosong
// ("Belum ada…") selama data sebenarnya masih dimuat.
"use client";

/** Kontrol pindah halaman. Tidak dirender bila semua data muat
 *  dalam satu halaman (total <= perHalaman). */
export function Pager({
  halaman,
  perHalaman,
  total,
  satuan,
  onUbah,
}: {
  halaman: number;
  perHalaman: number;
  total: number;
  /** Kata benda jumlah data, mis. "barang", "peminjaman". */
  satuan: string;
  onUbah: (halaman: number) => void;
}) {
  if (total <= perHalaman) return null;
  const totalHalaman = Math.max(1, Math.ceil(total / perHalaman));
  return (
    <div style={{ display: "flex", gap: 8, alignItems: "center", marginTop: 12, flexWrap: "wrap" }}>
      <button
        className="btn ghost small"
        disabled={halaman <= 1}
        onClick={() => onUbah(halaman - 1)}
      >
        ← Sebelumnya
      </button>
      <small>
        Halaman {halaman} dari {totalHalaman} • {total} {satuan}
      </small>
      <button
        className="btn ghost small"
        disabled={halaman >= totalHalaman}
        onClick={() => onUbah(halaman + 1)}
      >
        Berikutnya →
      </button>
    </div>
  );
}

/** Baris indikator memuat untuk badan tabel. */
export function BarisMemuat({ colSpan }: { colSpan: number }) {
  return (
    <tr>
      <td colSpan={colSpan} className="hint">
        Memuat…
      </td>
    </tr>
  );
}
