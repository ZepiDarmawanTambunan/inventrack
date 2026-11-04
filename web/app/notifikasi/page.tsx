// Notifikasi (M4) — outbox notifikasi internal. Setiap peristiwa
// (persetujuan menunggu, stok menipis, peminjaman terlambat, garansi,
// jadwal) tercatat sebagai baris outbox di sini. Pengiriman WhatsApp /
// Email NYATA belum dilakukan (belum ada kredensial Fonnte/SMTP) —
// status "Menunggu Pengiriman" berarti baris menunggu di outbox,
// BUKAN terkirim. Pengaturan pemicu: toggle + kanal per peristiwa.
"use client";

import { useCallback, useEffect, useState } from "react";
import AppShell from "@/components/AppShell";
import { useHak } from "@/lib/hak";
import { BarisMemuat } from "@/components/Pager";
import { apiM4, type Notif, type NotifSetting } from "@/lib/api";
import { useAuthStore } from "@/store/auth";

const KANAL = ["internal", "whatsapp", "email"];

export default function NotifikasiPage() {
  const { token, user } = useAuthStore();
  const [list, setList] = useState<Notif[]>([]);
  const [memuat, setMemuat] = useState(true);
  const [settings, setSettings] = useState<NotifSetting[]>([]);
  const [error, setError] = useState<string | null>(null);
  const [notice, setNotice] = useState<string | null>(null);
  const { boleh } = useHak();
  const bolehAtur = boleh("notifications.manage");

  const load = useCallback(() => {
    if (!token) return;
    setMemuat(true);
    apiM4.notifications(token).then(setList).catch((e: Error) => setError(e.message)).finally(() => setMemuat(false));
    apiM4.notifSettings(token).then(setSettings).catch((e: Error) => setError(e.message));
  }, [token]);
  useEffect(load, [load]);

  async function tandaiDibaca(n: Notif) {
    if (!token) return;
    try {
      await apiM4.readNotification(token, n.id);
      load();
    } catch (e) {
      setError(e instanceof Error ? e.message : "Gagal menandai");
    }
  }

  async function ubahSetting(s: NotifSetting, patch: Partial<NotifSetting>) {
    if (!token) return;
    try {
      const hasil = await apiM4.updateNotifSetting(token, {
        jenis_peristiwa: s.jenis_peristiwa,
        kanal: patch.kanal ?? s.kanal,
        aktif: patch.aktif ?? s.aktif,
      });
      setSettings((prev) => prev.map((x) => (x.jenis_peristiwa === hasil.jenis_peristiwa ? hasil : x)));
      setNotice(`Pengaturan "${hasil.label}" disimpan — kanal ${hasil.kanal}, ${hasil.aktif ? "aktif" : "nonaktif"}.`);
    } catch (e) {
      setError(e instanceof Error ? e.message : "Gagal menyimpan pengaturan");
    }
  }

  return (
    <AppShell>
      <div style={{ display: "flex", justifyContent: "space-between", alignItems: "start", flexWrap: "wrap", gap: 10 }}>
        <div>
          <h1>Notifikasi</h1>
          <p className="page-sub">Outbox peristiwa sistem. Status jujur: kanal WhatsApp/Email berstatus <b>Menunggu Pengiriman</b> — tercatat di outbox, belum terkirim keluar karena belum ada kredensial pengirim (Fonnte/SMTP).</p>
        </div>
        <button className="btn ghost" onClick={async () => { if (token) { await apiM4.checkNotifications(token).catch(() => {}); load(); } }}>
          Periksa Pemicu Sekarang
        </button>
      </div>
      {error && <div className="error">{error}</div>}
      {notice && <div className="ok-note">{notice}</div>}

      <div className="card" style={{ marginBottom: 14 }}>
        <div className="table-wrap"><table>
          <thead><tr><th>Peristiwa</th><th>Judul & Isi</th><th>Penerima</th><th>Kanal</th><th>Status</th><th>Waktu</th><th>Aksi</th></tr></thead>
          <tbody>
            {memuat && <BarisMemuat colSpan={7} />}
            {!memuat && list.map((n) => (
              <tr key={n.id}>
                <td><span className="badge">{n.jenis_peristiwa}</span></td>
                <td><b>{n.judul}</b><br /><span className="hint">{n.isi}</span></td>
                <td>{n.penerima_peran || "—"}</td>
                <td>{n.kanal}</td>
                <td><span className="badge">{n.status}</span></td>
                <td style={{ whiteSpace: "nowrap" }}>{n.dibuat_pada}</td>
                <td>{n.status !== "Dibaca" && <button className="btn ghost small" onClick={() => tandaiDibaca(n)}>Tandai Dibaca</button>}</td>
              </tr>
            ))}
            {!memuat && list.length === 0 && <tr><td colSpan={7} className="hint">Belum ada notifikasi untuk peran Anda.</td></tr>}
          </tbody>
        </table></div>
      </div>

      <div className="card">
        <h3 style={{ marginTop: 0 }}>Pengaturan Pemicu</h3>
        <p className="hint">Toggle mati menghentikan pemicu membuat baris outbox baru. Perubahan kanal menentukan kanal baris berikutnya.</p>
        <div className="table-wrap"><table>
          <thead><tr><th>Pemicu</th><th>Kanal</th><th>Aktif</th></tr></thead>
          <tbody>
            {settings.map((s) => (
              <tr key={s.jenis_peristiwa}>
                <td>{s.label}<br /><span className="hint">{s.jenis_peristiwa}</span></td>
                <td>
                  <select aria-label={`Kanal ${s.jenis_peristiwa}`} value={s.kanal} disabled={!bolehAtur}
                    onChange={(e) => ubahSetting(s, { kanal: e.target.value })}>
                    {KANAL.map((k) => <option key={k} value={k}>{k}</option>)}
                  </select>
                </td>
                <td>
                  <input type="checkbox" aria-label={`Aktif ${s.jenis_peristiwa}`} checked={s.aktif} disabled={!bolehAtur}
                    onChange={(e) => ubahSetting(s, { aktif: e.target.checked })} />
                </td>
              </tr>
            ))}
          </tbody>
        </table></div>
        {!bolehAtur && <p className="hint">Hanya Owner & Admin Inventaris yang dapat mengubah pengaturan pemicu.</p>}
      </div>
    </AppShell>
  );
}
