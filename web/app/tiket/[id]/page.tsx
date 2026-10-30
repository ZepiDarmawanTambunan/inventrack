// Detail Tiket Pengaduan (SaaS Fase 4, sisi tenant): utas
// percakapan dengan Master platform (perusahaan kanan, Master
// kiri, catatan kemajuan sistem di tengah), kotak balas, dan
// tombol Tutup Tiket saat Master sudah menyatakan selesai.
// Perusahaan lain tidak dapat membuka halaman ini (API menjawab
// 404 — ditampilkan sebagai "tidak ditemukan").
"use client";

import Link from "next/link";
import { useParams } from "next/navigation";
import { useCallback, useEffect, useState } from "react";
import AppShell from "@/components/AppShell";
import {
  BilahProgres,
  ChipStatusTiket,
  LencanaPrioritas,
  UtasPesan,
  waktuTiket,
} from "@/components/tiket-ui";
import { apiTiket, type DetailTiket } from "@/lib/api";
import { useHak } from "@/lib/hak";
import { useAuthStore } from "@/store/auth";

export default function DetailTiketPage() {
  const params = useParams();
  const id = Number(params?.id);
  const { token } = useAuthStore();
  const hak = useHak();
  const [data, setData] = useState<DetailTiket | null>(null);
  const [gagal, setGagal] = useState<string | null>(null);
  const [tidakAda, setTidakAda] = useState(false);
  const [balasan, setBalasan] = useState("");
  const [mengirim, setMengirim] = useState(false);
  const [menutup, setMenutup] = useState(false);
  const [pesanAksi, setPesanAksi] = useState<string | null>(null);

  const muat = useCallback(() => {
    if (!token || !id) return;
    apiTiket
      .detail(token, id)
      .then(setData)
      .catch((e) => {
        const m = e instanceof Error ? e.message : "Gagal memuat tiket";
        if (m.includes("tidak ditemukan")) setTidakAda(true);
        else setGagal(m);
      });
  }, [token, id]);

  useEffect(() => {
    muat();
  }, [muat]);

  async function kirimBalasan(e: React.FormEvent) {
    e.preventDefault();
    if (!token || balasan.trim() === "") {
      setPesanAksi("Isi balasan dulu sebelum mengirim.");
      return;
    }
    setMengirim(true);
    setPesanAksi(null);
    try {
      await apiTiket.balas(token, id, balasan.trim());
      setBalasan("");
      muat();
    } catch (err) {
      setPesanAksi(err instanceof Error ? err.message : "Gagal mengirim balasan");
    } finally {
      setMengirim(false);
    }
  }

  async function tutupTiket() {
    if (!token) return;
    if (!window.confirm("Tutup tiket ini? Tiket yang ditutup tidak dapat dibalas lagi.")) return;
    setMenutup(true);
    setPesanAksi(null);
    try {
      await apiTiket.tutup(token, id);
      muat();
    } catch (err) {
      setPesanAksi(err instanceof Error ? err.message : "Gagal menutup tiket");
    } finally {
      setMenutup(false);
    }
  }

  const t = data?.tiket;
  const ditutup = t?.status === "ditutup";

  return (
    <AppShell>
      <p style={{ marginTop: 0 }}>
        <Link href="/tiket">← Semua Tiket</Link>
      </p>
      {tidakAda ? (
        <div className="card" style={{ maxWidth: 560, margin: "32px auto", textAlign: "center" }}>
          <h1 style={{ fontSize: 19, margin: "0 0 8px" }}>Tiket tidak ditemukan</h1>
          <p className="hint">
            Tiket ini tidak ada atau bukan milik perusahaan Anda.
          </p>
        </div>
      ) : (
        <>
          {gagal && <div className="error">{gagal}</div>}
          {!t ? (
            <p className="hint">Memuat tiket…</p>
          ) : (
            <>
              <div
                style={{
                  display: "flex",
                  alignItems: "center",
                  gap: 10,
                  flexWrap: "wrap",
                }}
              >
                <h1 style={{ fontSize: 21, margin: 0 }}>
                  #{t.id} {t.judul}
                </h1>
                <ChipStatusTiket status={t.status} />
                <LencanaPrioritas prioritas={t.prioritas} />
              </div>
              <p className="hint">
                Kategori {t.kategori} • dibuat {t.nama_pembuat ?? "—"} pada{" "}
                {waktuTiket(t.dibuat_pada)} • terakhir diperbarui{" "}
                {waktuTiket(t.diperbarui_pada)}
                {t.ditutup_pada ? ` • ditutup ${waktuTiket(t.ditutup_pada)}` : ""}
              </p>
              <div className="card" style={{ marginBottom: 14 }}>
                <b style={{ fontSize: 13.5 }}>Kemajuan pengerjaan oleh Master</b>
                <div style={{ marginTop: 6 }}>
                  <BilahProgres progres={t.progres} />
                </div>
              </div>

              <div className="card">
                <UtasPesan pesan={data?.pesan ?? []} />
              </div>

              {pesanAksi && <div className="error" style={{ marginTop: 12 }}>{pesanAksi}</div>}

              {!ditutup ? (
                <form onSubmit={kirimBalasan} style={{ marginTop: 14 }}>
                  <div className="field">
                    <label htmlFor="balasan">Balas ke Master</label>
                    <textarea
                      id="balasan"
                      rows={3}
                      value={balasan}
                      onChange={(e) => setBalasan(e.target.value)}
                      placeholder="Tulis balasan atau info tambahan…"
                      disabled={!hak.boleh("tiket.balas")}
                    />
                  </div>
                  <div style={{ display: "flex", gap: 8, flexWrap: "wrap" }}>
                    <button className="btn" disabled={mengirim || !hak.boleh("tiket.balas")}>
                      {mengirim ? "Mengirim…" : "Kirim Balasan"}
                    </button>
                    {t.status === "selesai" && hak.boleh("tiket.balas") && (
                      <button
                        type="button"
                        className="btn ghost"
                        onClick={tutupTiket}
                        disabled={menutup}
                      >
                        {menutup ? "Menutup…" : "Tutup Tiket"}
                      </button>
                    )}
                  </div>
                  {!hak.boleh("tiket.balas") && (
                    <p className="hint">
                      Peran Anda tidak memiliki izin membalas tiket
                      (tiket.balas) — minta Owner perusahaan mengaturnya.
                    </p>
                  )}
                  {t.status === "selesai" && (
                    <p className="hint">
                      Master menyatakan tiket ini selesai. Bila kendala
                      sudah tuntas, tutup tiketnya; bila belum, balas
                      dengan info tambahan.
                    </p>
                  )}
                </form>
              ) : (
                <p className="hint" style={{ marginTop: 14 }}>
                  Tiket ini sudah ditutup dan tidak dapat dibalas lagi.
                  Buat tiket baru bila kendala muncul kembali.
                </p>
              )}
            </>
          )}
        </>
      )}
    </AppShell>
  );
}
