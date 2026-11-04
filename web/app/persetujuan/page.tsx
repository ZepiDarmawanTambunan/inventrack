// Persetujuan Berjenjang (M3) — antrean pengajuan generik (peminjaman,
// mutasi, penghapusan). Keputusan berjalan lewat mesin jenjang backend:
// pengajuan milik sendiri tampil TERKUNCI dengan penanda "Pemisahan
// tugas" dan tanpa tombol putus — penegakan aslinya di service,
// tampilan ini hanya mencerminkannya dengan jujur.
"use client";

import { useCallback, useEffect, useState } from "react";
import AppShell from "@/components/AppShell";
import { useHak } from "@/lib/hak";
import { BarisMemuat, Pager } from "@/components/Pager";
import { apiM3, rp, type Approval, type Halaman } from "@/lib/api";
import { useAuthStore } from "@/store/auth";


export default function PersetujuanPage() {
  const { token, user } = useAuthStore();
  const [data, setData] = useState<Halaman<Approval> | null>(null);
  const [halaman, setHalaman] = useState(1);
  const [memuat, setMemuat] = useState(true);
  const [detail, setDetail] = useState<Approval | null>(null);
  const [catatan, setCatatan] = useState<Record<number, string>>({});
  const [error, setError] = useState<string | null>(null);
  const [notice, setNotice] = useState<string | null>(null);
  const [sibuk, setSibuk] = useState<number | null>(null); // id pengajuan yang sedang diputus (cegah klik ganda)
  const { boleh } = useHak();
  const bolehPutus = boleh("approvals.decide") || boleh("approvals.decide_final");

  const load = useCallback(() => {
    if (!token) return;
    setMemuat(true);
    apiM3.approvalsHalaman(token, {}, halaman).then(setData).catch((e: Error) => setError(e.message)).finally(() => setMemuat(false));
  }, [token, halaman]);
  useEffect(load, [load]);

  async function putus(a: Approval, setuju: boolean) {
    if (!token || sibuk !== null) return;
    setSibuk(a.id);
    setError(null);
    try {
      const hasil = await apiM3.decideApproval(token, a.id, setuju, catatan[a.id] || "");
      setNotice(
        `${hasil.no_pengajuan}: keputusan jenjang ${hasil.jenjang} tercatat — ` +
          (hasil.status === "Menunggu"
            ? `naik ke jenjang ${hasil.jenjang} (${hasil.jenjang_peran}).`
            : `status akhir ${hasil.status}.`)
      );
      load();
    } catch (e) {
      setError(e instanceof Error ? e.message : "Keputusan gagal");
    } finally {
      setSibuk(null);
    }
  }

  return (
    <AppShell>
      <h1>Persetujuan Berjenjang</h1>
      <p className="page-sub">
        Satu antrean untuk peminjaman, mutasi, dan penghapusan. Penghapusan selalu dua jenjang
        (Pimpinan → Owner); mutasi bernilai buku ≥ Rp25 jt juga dua jenjang.
        Pengusul tidak pernah dapat memutus usulannya sendiri.
      </p>
      {error && <div className="error">{error}</div>}
      {notice && <div className="ok-note">{notice}</div>}

      <div className="card">
        <div className="table-wrap">
          <table>
            <thead>
              <tr><th className="kol-kode">No</th><th>Jenis</th><th>Judul</th><th>Pemohon</th><th>Nilai</th><th>Jenjang</th><th>Status</th><th>Keputusan</th></tr>
            </thead>
            <tbody>
              {memuat && <BarisMemuat colSpan={8} />}
              {!memuat && (data?.daftar ?? []).map((a) => {
                const milikSendiri = user && a.pemohon === user.nama;
                return (
                  <tr key={a.id}>
                    <td className="kol-kode">{a.no_pengajuan}</td>
                    <td><span className="badge">{a.jenis}</span></td>
                    <td>{a.judul}</td>
                    <td>{a.pemohon}</td>
                    <td>{rp(a.nilai_total)}</td>
                    <td>{a.jenjang}/{a.jenjang_total} · {a.jenjang_peran}</td>
                    <td>
                      <span className="badge">{a.status}</span>
                      {milikSendiri && a.status === "Menunggu" && (
                        <div className="hint" style={{ marginTop: 4 }}>
                          <span className="badge">Pemisahan tugas</span> pengajuan Anda sendiri — tombol keputusan dikunci
                        </div>
                      )}
                      {a.alasan_penolakan && <div className="hint">Ditolak: {a.alasan_penolakan}</div>}
                    </td>
                    <td>
                      {a.status === "Menunggu" && bolehPutus && !milikSendiri && token ? (
                        <div style={{ display: "flex", gap: 6, flexWrap: "wrap", alignItems: "center" }}>
                          <input
                            placeholder="Catatan / alasan penolakan"
                            value={catatan[a.id] || ""}
                            onChange={(e) => setCatatan((c) => ({ ...c, [a.id]: e.target.value }))}
                            style={{ minWidth: 170 }}
                          />
                          <button className="btn small" disabled={sibuk !== null} onClick={() => putus(a, true)}>{sibuk === a.id ? "Memproses…" : "Setujui"}</button>
                          <button className="btn ghost small" disabled={sibuk !== null} onClick={() => putus(a, false)}>Tolak</button>
                        </div>
                      ) : (
                        <button className="btn ghost small" onClick={() => token && apiM3.approval(token, a.id).then(setDetail).catch((e: Error) => setError(e.message))}>
                          Riwayat
                        </button>
                      )}
                    </td>
                  </tr>
                );
              })}
              {!memuat && (data?.total ?? 0) === 0 && (
                <tr><td colSpan={8} className="hint">Belum ada pengajuan.</td></tr>
              )}
            </tbody>
          </table>
        </div>
        {data && (
          <Pager halaman={halaman} perHalaman={data.per_halaman} total={data.total} satuan="pengajuan" onUbah={setHalaman} />
        )}
      </div>

      {detail && (
        <div className="card" style={{ marginTop: 14 }}>
          <h3 style={{ marginTop: 0 }}>Riwayat Keputusan {detail.no_pengajuan}</h3>
          {(detail.riwayat_keputusan || []).length === 0 && <p className="hint">Belum ada keputusan.</p>}
          {(detail.riwayat_keputusan || []).map((r) => (
            <p key={r.id} className="hint" style={{ margin: "4px 0" }}>
              Jenjang {r.jenjang}: <b>{r.keputusan}</b> oleh {r.oleh} ({r.peran}) · {r.dibuat_pada}
              {r.catatan ? ` — ${r.catatan}` : ""}
            </p>
          ))}
          <button className="btn ghost small" onClick={() => setDetail(null)}>Tutup</button>
        </div>
      )}
    </AppShell>
  );
}
