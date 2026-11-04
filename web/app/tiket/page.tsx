// Halaman Tiket Pengaduan (SaaS Fase 4, sisi tenant): daftar
// tiket perusahaan sendiri ke Master platform — chip status,
// bilah progres pengerjaan, prioritas — plus modal Buat Tiket.
// Halaman ini TETAP dapat dibuka saat perusahaan terkunci
// (kedaluwarsa/disuspend): prefix /tiket ada di allowlist
// SubscriptionGuard dan AppShell mengecualikannya dari layar
// kunci — tiket adalah jalan keluar perusahaan yang terkunci.
"use client";

import Link from "next/link";
import { useCallback, useEffect, useState } from "react";
import AppShell from "@/components/AppShell";
import {
  BilahProgres,
  ChipStatusTiket,
  KATEGORI_TIKET,
  LencanaPrioritas,
  PRIORITAS_TIKET,
  STATUS_TIKET_SEMUA,
  labelStatusTiket,
  waktuTiket,
} from "@/components/tiket-ui";
import { apiTiket, type DaftarTiket } from "@/lib/api";
import { useHak } from "@/lib/hak";
import { useAuthStore } from "@/store/auth";

function ModalBuatTiket({
  token,
  onClose,
  onSaved,
}: {
  token: string;
  onClose: () => void;
  onSaved: () => void;
}) {
  const [kategori, setKategori] = useState("Teknis");
  const [prioritas, setPrioritas] = useState("Sedang");
  const [judul, setJudul] = useState("");
  const [isi, setIsi] = useState("");
  const [error, setError] = useState<string | null>(null);
  const [saving, setSaving] = useState(false);

  async function submit(e: React.FormEvent) {
    e.preventDefault();
    // Validasi aplikasi berbahasa Indonesia; server penegak akhir.
    if (judul.trim() === "") {
      setError("Judul tiket wajib diisi — ringkaslah kendala Anda dalam satu kalimat.");
      return;
    }
    if (isi.trim() === "") {
      setError("Isi pengaduan wajib diisi — ceritakan kendalanya agar Master dapat membantu.");
      return;
    }
    setSaving(true);
    setError(null);
    try {
      await apiTiket.buat(token, { kategori, prioritas, judul: judul.trim(), isi: isi.trim() });
      onSaved();
    } catch (err) {
      setError(err instanceof Error ? err.message : "Gagal membuat tiket");
    } finally {
      setSaving(false);
    }
  }

  return (
    <div className="modal-back">
      <form className="modal" onSubmit={submit} noValidate>
        <button type="button" className="modal-x" aria-label="Tutup" onClick={onClose}>
          ×
        </button>
        <h3 style={{ marginTop: 0 }}>Buat Tiket Pengaduan</h3>
        <p className="hint">
          Tiket diteruskan ke <b>Master platform</b> (pengelola InvenTrack).
          Kemajuan pengerjaannya dapat dipantau dari halaman ini.
        </p>
        {error && <div className="error">{error}</div>}
        <div className="form-2col">
          <div className="field">
            <label htmlFor="tk-kategori">Kategori</label>
            <select
              id="tk-kategori"
              value={kategori}
              onChange={(e) => setKategori(e.target.value)}
            >
              {KATEGORI_TIKET.map((k) => (
                <option key={k} value={k}>
                  {k}
                </option>
              ))}
            </select>
          </div>
          <div className="field">
            <label htmlFor="tk-prioritas">Prioritas</label>
            <select
              id="tk-prioritas"
              value={prioritas}
              onChange={(e) => setPrioritas(e.target.value)}
            >
              {PRIORITAS_TIKET.map((p) => (
                <option key={p} value={p}>
                  {p}
                </option>
              ))}
            </select>
          </div>
        </div>
        <div className="field">
          <label htmlFor="tk-judul">Judul *</label>
          <input
            id="tk-judul"
            value={judul}
            onChange={(e) => setJudul(e.target.value)}
            placeholder="cth. Tidak bisa checkout paket langganan"
          />
        </div>
        <div className="field">
          <label htmlFor="tk-isi">Isi pengaduan *</label>
          <textarea
            id="tk-isi"
            rows={5}
            value={isi}
            onChange={(e) => setIsi(e.target.value)}
            placeholder="Ceritakan kendalanya: apa yang terjadi, sejak kapan, dan apa yang sudah dicoba."
          />
        </div>
        <div className="modal-actions">
          <button type="button" className="btn ghost" onClick={onClose}>
            Batal
          </button>
          <button className="btn" disabled={saving}>
            {saving ? "Mengirim…" : "Kirim Tiket"}
          </button>
        </div>
      </form>
    </div>
  );
}

export default function TiketPage() {
  const { token } = useAuthStore();
  const hak = useHak();
  const [data, setData] = useState<DaftarTiket | null>(null);
  const [status, setStatus] = useState("");
  const [halaman, setHalaman] = useState(1);
  const [gagal, setGagal] = useState<string | null>(null);
  const [buat, setBuat] = useState(false);

  const muat = useCallback(() => {
    if (!token) return;
    apiTiket
      .daftar(token, { status: status || undefined, halaman })
      .then(setData)
      .catch((e) =>
        setGagal(e instanceof Error ? e.message : "Gagal memuat tiket")
      );
  }, [token, status, halaman]);

  useEffect(() => {
    muat();
  }, [muat]);

  const totalHalaman = data ? Math.max(1, Math.ceil(data.total / data.per_halaman)) : 1;

  return (
    <AppShell>
      <div style={{ display: "flex", alignItems: "center", gap: 12, flexWrap: "wrap" }}>
        <h1 style={{ fontSize: 22, margin: 0 }}>Tiket Pengaduan</h1>
        {hak.boleh("tiket.buat") && (
          <button className="btn" style={{ marginLeft: "auto" }} onClick={() => setBuat(true)}>
            + Buat Tiket
          </button>
        )}
      </div>
      <p className="hint">
        Saluran resmi perusahaan Anda ke pengelola platform. Balasan &
        kemajuan pengerjaan dari Master muncul di detail tiket.
      </p>
      {gagal && <div className="error">{gagal}</div>}

      <div style={{ display: "flex", gap: 8, flexWrap: "wrap", margin: "12px 0" }}>
        <button
          className={status === "" ? "btn small" : "btn ghost small"}
          onClick={() => {
            setStatus("");
            setHalaman(1);
          }}
        >
          Semua ({Object.values(data?.hitungan ?? {}).reduce((a, b) => a + b, 0)})
        </button>
        {STATUS_TIKET_SEMUA.map((s) => (
          <button
            key={s}
            className={status === s ? "btn small" : "btn ghost small"}
            onClick={() => {
              setStatus(s);
              setHalaman(1);
            }}
          >
            {labelStatusTiket(s)} ({data?.hitungan?.[s] ?? 0})
          </button>
        ))}
      </div>

      <div className="card" style={{ padding: 0, overflow: "hidden" }}>
        {/* Bungkus geser horizontal (ronde UX 2026-11-04): tanpa
            .table-wrap, tabel 6 kolom ini TERPOTONG oleh
            overflow:hidden kartu di layar HP — kini bisa digeser. */}
        <div className="table-wrap">
        <table className="table">
          <thead>
            <tr>
              <th>Tiket</th>
              <th>Kategori</th>
              <th>Prioritas</th>
              <th>Status</th>
              <th>Progres</th>
              <th>Diperbarui</th>
            </tr>
          </thead>
          <tbody>
            {(data?.daftar ?? []).map((t) => (
              <tr key={t.id}>
                <td>
                  <Link href={`/tiket/${t.id}`}>
                    <b>#{t.id}</b> {t.judul}
                  </Link>
                  <br />
                  <small className="hint">
                    oleh {t.nama_pembuat ?? "—"} • {waktuTiket(t.dibuat_pada)}
                  </small>
                </td>
                <td>{t.kategori}</td>
                <td>
                  <LencanaPrioritas prioritas={t.prioritas} />
                </td>
                <td>
                  <ChipStatusTiket status={t.status} />
                </td>
                <td>
                  <BilahProgres progres={t.progres} />
                </td>
                <td style={{ whiteSpace: "nowrap" }}>{waktuTiket(t.diperbarui_pada)}</td>
              </tr>
            ))}
            {data && data.daftar.length === 0 && (
              <tr>
                <td colSpan={6} style={{ textAlign: "center", padding: 24 }}>
                  {status
                    ? `Belum ada tiket berstatus ${labelStatusTiket(status)}.`
                    : "Belum ada tiket pengaduan. Klik \u201C+ Buat Tiket\u201D bila ada kendala."}
                </td>
              </tr>
            )}
            {!data && (
              <tr>
                <td colSpan={6} style={{ textAlign: "center", padding: 24 }}>
                  Memuat…
                </td>
              </tr>
            )}
          </tbody>
        </table>
        </div>
      </div>

      {data && data.total > data.per_halaman && (
        <div style={{ display: "flex", gap: 8, alignItems: "center", marginTop: 12 }}>
          <button
            className="btn ghost small"
            disabled={halaman <= 1}
            onClick={() => setHalaman((h) => h - 1)}
          >
            ← Sebelumnya
          </button>
          <small>
            Halaman {halaman} dari {totalHalaman} • {data.total} tiket
          </small>
          <button
            className="btn ghost small"
            disabled={halaman >= totalHalaman}
            onClick={() => setHalaman((h) => h + 1)}
          >
            Berikutnya →
          </button>
        </div>
      )}

      {buat && token && (
        <ModalBuatTiket
          token={token}
          onClose={() => setBuat(false)}
          onSaved={() => {
            setBuat(false);
            setStatus("");
            setHalaman(1);
            muat();
          }}
        />
      )}
    </AppShell>
  );
}
