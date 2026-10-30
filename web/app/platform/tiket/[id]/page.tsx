// Pengerjaan Tiket (SaaS Fase 4, panel Master): utas percakapan
// dengan perusahaan, panel KEMAJUAN (status + progres — setiap
// perubahan tercatat sebagai pesan sistem di utas dan notifikasi
// ke perusahaan), dan kotak balas Master.
"use client";

import Link from "next/link";
import { useParams } from "next/navigation";
import { useCallback, useEffect, useState } from "react";
import {
  BilahProgres,
  ChipStatusTiket,
  LencanaPrioritas,
  STATUS_TIKET_SEMUA,
  UtasPesan,
  labelStatusTiket,
  waktuTiket,
} from "@/components/tiket-ui";
import { apiMaster, type DetailTiket } from "@/lib/api";
import { useAuthStore } from "@/store/auth";

export default function PlatformDetailTiketPage() {
  const params = useParams();
  const id = Number(params?.id);
  const { token } = useAuthStore();
  const [data, setData] = useState<DetailTiket | null>(null);
  const [gagal, setGagal] = useState<string | null>(null);
  const [tidakAda, setTidakAda] = useState(false);
  const [balasan, setBalasan] = useState("");
  const [mengirim, setMengirim] = useState(false);
  const [statusBaru, setStatusBaru] = useState("");
  const [progresBaru, setProgresBaru] = useState(0);
  const [menyimpan, setMenyimpan] = useState(false);
  const [pesanAksi, setPesanAksi] = useState<string | null>(null);
  const [okAksi, setOkAksi] = useState<string | null>(null);

  const muat = useCallback(() => {
    if (!token || !id) return;
    apiMaster
      .detailTiket(token, id)
      .then((d) => {
        setData(d);
        setStatusBaru(d.tiket.status);
        setProgresBaru(d.tiket.progres);
      })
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
    setOkAksi(null);
    try {
      await apiMaster.balasTiket(token, id, balasan.trim());
      setBalasan("");
      muat();
    } catch (err) {
      setPesanAksi(err instanceof Error ? err.message : "Gagal mengirim balasan");
    } finally {
      setMengirim(false);
    }
  }

  async function simpanKemajuan(e: React.FormEvent) {
    e.preventDefault();
    if (!token || !data) return;
    const b: { status?: string; progres?: number } = {};
    if (statusBaru !== data.tiket.status) b.status = statusBaru;
    // Status selesai memaksa progres 100 di server; cerminkan di
    // kiriman agar tampilan langsung konsisten.
    const progresKirim = statusBaru === "selesai" ? 100 : progresBaru;
    if (progresKirim !== data.tiket.progres) b.progres = progresKirim;
    if (b.status === undefined && b.progres === undefined) {
      setPesanAksi("Tidak ada perubahan kemajuan — ubah status dan/atau progres dulu.");
      return;
    }
    setMenyimpan(true);
    setPesanAksi(null);
    setOkAksi(null);
    try {
      await apiMaster.kemajuanTiket(token, id, b);
      setOkAksi("Kemajuan tersimpan — perusahaan menerima catatan & notifikasinya.");
      muat();
    } catch (err) {
      setPesanAksi(err instanceof Error ? err.message : "Gagal menyimpan kemajuan");
    } finally {
      setMenyimpan(false);
    }
  }

  const t = data?.tiket;
  const ditutup = t?.status === "ditutup";

  if (tidakAda) {
    return (
      <div className="card" style={{ maxWidth: 560, margin: "32px auto", textAlign: "center" }}>
        <h1 style={{ fontSize: 19, margin: "0 0 8px" }}>Tiket tidak ditemukan</h1>
        <p className="hint">
          <Link href="/platform/tiket">← Kembali ke antrean tiket</Link>
        </p>
      </div>
    );
  }

  return (
    <div>
      <p style={{ marginTop: 0 }}>
        <Link href="/platform/tiket">← Antrean Tiket</Link>
      </p>
      {gagal && <div className="error">{gagal}</div>}
      {!t ? (
        <p className="hint">Memuat tiket…</p>
      ) : (
        <>
          <div style={{ display: "flex", alignItems: "center", gap: 10, flexWrap: "wrap" }}>
            <h1 style={{ fontSize: 21, margin: 0 }}>
              #{t.id} {t.judul}
            </h1>
            <ChipStatusTiket status={t.status} />
            <LencanaPrioritas prioritas={t.prioritas} />
          </div>
          <p className="hint">
            {data?.perusahaan?.nama ?? t.nama_perusahaan ?? "—"} • Kategori{" "}
            {t.kategori} • dibuat {data?.pembuat?.nama ?? t.nama_pembuat ?? "—"}
            {data?.pembuat?.email ? ` (${data.pembuat.email})` : ""} pada{" "}
            {waktuTiket(t.dibuat_pada)} • diperbarui {waktuTiket(t.diperbarui_pada)}
            {t.ditutup_pada ? ` • ditutup ${waktuTiket(t.ditutup_pada)}` : ""}
          </p>

          <div
            style={{
              display: "grid",
              gridTemplateColumns: "minmax(0, 1fr) 300px",
              gap: 14,
              alignItems: "start",
            }}
          >
            <div>
              <div className="card">
                <UtasPesan pesan={data?.pesan ?? []} />
              </div>
              {pesanAksi && (
                <div className="error" style={{ marginTop: 12 }}>
                  {pesanAksi}
                </div>
              )}
              {okAksi && (
                <div className="ok-note" style={{ marginTop: 12 }}>
                  {okAksi}
                </div>
              )}
              {!ditutup ? (
                <form onSubmit={kirimBalasan} style={{ marginTop: 14 }}>
                  <div className="field">
                    <label htmlFor="balasan-master">Balas sebagai Master</label>
                    <textarea
                      id="balasan-master"
                      rows={3}
                      value={balasan}
                      onChange={(e) => setBalasan(e.target.value)}
                      placeholder="Tulis balasan untuk perusahaan…"
                    />
                  </div>
                  <button className="btn" disabled={mengirim}>
                    {mengirim ? "Mengirim…" : "Kirim Balasan"}
                  </button>
                </form>
              ) : (
                <p className="hint" style={{ marginTop: 14 }}>
                  Tiket sudah ditutup — utas bersifat arsip dan tidak dapat
                  dibalas lagi.
                </p>
              )}
            </div>

            <form className="card" onSubmit={simpanKemajuan}>
              <h2 style={{ fontSize: 15.5, marginTop: 0 }}>Kemajuan Pengerjaan</h2>
              <div style={{ marginBottom: 12 }}>
                <BilahProgres progres={t.progres} />
              </div>
              <div className="field">
                <label htmlFor="km-status">Status</label>
                <select
                  id="km-status"
                  value={statusBaru}
                  onChange={(e) => {
                    setStatusBaru(e.target.value);
                    if (e.target.value === "selesai") setProgresBaru(100);
                  }}
                  disabled={ditutup}
                >
                  {STATUS_TIKET_SEMUA.map((s) => (
                    <option key={s} value={s}>
                      {labelStatusTiket(s)}
                    </option>
                  ))}
                </select>
              </div>
              <div className="field">
                <label htmlFor="km-progres">Progres: {progresBaru}%</label>
                <input
                  id="km-progres"
                  type="range"
                  min={0}
                  max={100}
                  step={5}
                  value={progresBaru}
                  onChange={(e) => setProgresBaru(Number(e.target.value))}
                  disabled={ditutup || statusBaru === "selesai"}
                  style={{ width: "100%" }}
                />
                <input
                  type="number"
                  min={0}
                  max={100}
                  value={progresBaru}
                  onChange={(e) =>
                    setProgresBaru(Math.max(0, Math.min(100, Number(e.target.value))))
                  }
                  disabled={ditutup || statusBaru === "selesai"}
                  aria-label="Progres dalam persen"
                />
              </div>
              <p className="hint">
                Status <b>Selesai</b> selalu berarti progres 100%. Setiap
                perubahan tercatat di utas sebagai pesan sistem dan
                dikirim sebagai notifikasi ke perusahaan.
              </p>
              <button className="btn" disabled={menyimpan || ditutup} style={{ width: "100%", justifyContent: "center" }}>
                {menyimpan ? "Menyimpan…" : "Simpan Kemajuan"}
              </button>
            </form>
          </div>
        </>
      )}
    </div>
  );
}
