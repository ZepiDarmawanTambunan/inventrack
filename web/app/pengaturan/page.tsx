// Pengaturan (Paket Dinamis) — ambang & jenjang persetujuan, profil
// organisasi untuk kop dokumen, template isi notifikasi, dan ambang
// pengingat garansi. Nilai efektif dibaca semua peran pengelola
// (Owner, Admin Inventaris, Pimpinan); mengubahnya HANYA Super
// Admin — ditegakkan server (PUT /settings), halaman ini hanya
// mencerminkan aturan itu: peran lain melihat nilai dalam keadaan
// terkunci, dan peran di luar daftar baca menerima penjelasan 403.
"use client";

import { useCallback, useEffect, useMemo, useState } from "react";
import AppShell from "@/components/AppShell";
import { useHak } from "@/lib/hak";
import BrandingCard from "@/components/BrandingCard";
import RolesAdmin from "@/components/RolesAdmin";
import { apiSettings, rp, type SettingItem } from "@/lib/api";
import { useAuthStore } from "@/store/auth";

const URUTAN_KELOMPOK = ["Persetujuan", "Organisasi", "Notifikasi", "Garansi"];

const JUDUL_KELOMPOK: Record<string, string> = {
  Persetujuan: "Persetujuan Berjenjang",
  Organisasi: "Organisasi & Kop Dokumen",
  Notifikasi: "Template Notifikasi",
  Garansi: "Pengingat Garansi",
};

// Label manusiawi per kunci pengaturan (evaluasi UI/UX butir 6):
// kunci teknis tetap tampil sebagai teks kecil sekunder di bawah
// label, dan tetap menjadi identitas nilai di API/DB — peta ini
// murni lapisan tampilan, backend tidak berubah.
const LABEL_KUNCI: Record<string, string> = {
  "approval.threshold_nilai_tinggi": "Ambang Nilai Pengajuan Berjenjang (Rp)",
  "approval.jenjang_peminjaman": "Jenjang Persetujuan Peminjaman",
  "approval.jenjang_mutasi": "Jenjang Persetujuan Mutasi",
  "approval.jenjang_penghapusan": "Jenjang Persetujuan Penghapusan",
  "org.nama": "Nama Organisasi",
  "org.kop_teks": "Teks Kop Dokumen",
  "org.alamat": "Alamat Organisasi",
  "org.telepon": "Nomor Telepon",
  "org.email": "Email Organisasi",
  "notif.template_persetujuan_menunggu": "Template Notifikasi: Pengajuan Menunggu Persetujuan",
  "notif.template_peminjaman_terlambat": "Template Notifikasi: Peminjaman Terlambat",
  "notif.template_stok_menipis": "Template Notifikasi: Stok Menipis",
  "notif.template_garansi_mendekati_habis": "Template Notifikasi: Garansi Mendekati Habis",
  "garansi.ambang_hari": "Ambang Hari Pengingat Garansi (hari, koma)",
};

// "25000000" → "25.000.000" (pemisah ribuan id-ID). Hanya untuk
// TAMPILAN: nilai yang disimpan di state & dikirim ke API selalu
// string digit polos — penguraian menelan semua non-digit.
function formatRibuan(v: string): string {
  const digit = v.replace(/[^0-9]/g, "");
  return digit.replace(/\B(?=(\d{3})+(?!\d))/g, ".");
}

const SUB_KELOMPOK: Record<string, string> = {
  Persetujuan:
    "Perubahan hanya berlaku untuk pengajuan BARU — pengajuan yang sedang berjalan tetap memakai rencana jenjang yang tersimpan saat ia dibuat.",
  Organisasi: "Profil ini tampil sebagai kop pada semua dokumen cetak: BAST, BA Mutasi, BA Penghapusan, BA Opname, KIB, DBR, Semesteran, dan Penyusutan.",
  Notifikasi:
    "Template mengatur teks ISI notifikasi outbox. Placeholder {…} diganti nilai peristiwa saat notifikasi dibuat; placeholder yang tidak dikenal ditolak saat menyimpan.",
  Garansi: "Kelompok pengingat garansi dihitung dari daftar ambang ini (hari, menurun).",
};

export default function PengaturanPage() {
  const { token, user } = useAuthStore();
  const [list, setList] = useState<SettingItem[]>([]);
  const [draft, setDraft] = useState<Record<string, string>>({});
  const [error, setError] = useState<string | null>(null);
  const [terlarang, setTerlarang] = useState(false);
  const [notice, setNotice] = useState<string | null>(null);
  const [simpan, setSimpan] = useState<string | null>(null);
  const { boleh, dimuat } = useHak();
  const superAdmin = boleh("settings.update");

  const load = useCallback(() => {
    if (!token) return;
    apiSettings
      .list(token)
      .then((data) => {
        setList(data);
        setDraft(Object.fromEntries(data.map((s) => [s.kunci, s.nilai])));
      })
      .catch((e: Error) => {
        if (/403|ditolak|terlarang/i.test(e.message)) setTerlarang(true);
        else setError(e.message);
      });
  }, [token]);

  // Gerbang pemanggilan mengikuti hak efektif (temuan uji browser):
  // GET /settings dijaga izin settings.view di server — peran tanpa
  // izin itu (mis. Pegawai yang membuka URL ini langsung, sebelum
  // penjaga rute AppShell mengarahkannya pulang) dulu tetap menembak
  // request dan menerima 403 yang mengotori konsol. Kini: tunggu hak
  // termuat, lalu lewati pemanggilan dan langsung tampilkan penjelasan
  // terlarang — tanpa request yang pasti ditolak.
  const bolehBaca = boleh("settings.view");
  useEffect(() => {
    if (!token || !dimuat) return;
    if (!bolehBaca) {
      setTerlarang(true);
      return;
    }
    load();
  }, [token, dimuat, bolehBaca, load]);

  const kelompok = useMemo(() => {
    const map = new Map<string, SettingItem[]>();
    for (const s of list) {
      const arr = map.get(s.kelompok) ?? [];
      arr.push(s);
      map.set(s.kelompok, arr);
    }
    return URUTAN_KELOMPOK.filter((k) => map.has(k)).map((k) => ({ nama: k, items: map.get(k)! }));
  }, [list]);

  async function simpanKelompok(nama: string, items: SettingItem[]) {
    if (!token) return;
    const payload: Record<string, string> = {};
    for (const s of items) {
      if ((draft[s.kunci] ?? "") !== s.nilai) payload[s.kunci] = draft[s.kunci] ?? "";
    }
    if (Object.keys(payload).length === 0) {
      setNotice(`Tidak ada perubahan pada kelompok ${JUDUL_KELOMPOK[nama]}.`);
      return;
    }
    setSimpan(nama);
    setError(null);
    try {
      const hasil = await apiSettings.update(token, payload);
      setList(hasil.pengaturan);
      setDraft(Object.fromEntries(hasil.pengaturan.map((s) => [s.kunci, s.nilai])));
      setNotice(
        hasil.berubah.length > 0
          ? `Tersimpan: ${hasil.berubah.length} pengaturan diubah (${hasil.berubah.join(", ")}). Perubahan tercatat di Log Aktivitas.`
          : "Tidak ada nilai yang berubah."
      );
    } catch (e) {
      setError(e instanceof Error ? e.message : "Gagal menyimpan pengaturan");
    } finally {
      setSimpan(null);
    }
  }

  function nilaiDraft(kunci: string) {
    return draft[kunci] ?? "";
  }

  function pratinjauKop() {
    // Cadangan pratinjau kop = nama perusahaan SENDIRI dari sesi
    // (bukan nama perusahaan pertama yang tertanam — audit statis
    // 2026-11-02); selaras resolusi org.nama di server.
    const nama = nilaiDraft("org.nama") || user?.perusahaan?.nama || "Perusahaan Anda";
    const kop = nilaiDraft("org.kop_teks");
    const kontak = [nilaiDraft("org.alamat"), nilaiDraft("org.telepon"), nilaiDraft("org.email")]
      .filter((x) => x.trim() !== "")
      .join(" · ");
    return (
      <div
        style={{
          textAlign: "center",
          borderBottom: "3px double #222",
          paddingBottom: 10,
          marginBottom: 6,
          fontFamily: "Georgia, serif",
          color: "#222",
        }}
      >
        <div style={{ fontSize: 21, fontWeight: 700, letterSpacing: ".4px" }}>{nama}</div>
        {kop.trim() !== "" && <div style={{ fontSize: 13.5 }}>{kop}</div>}
        {kontak !== "" && <div style={{ fontSize: 12, color: "#444" }}>{kontak}</div>}
      </div>
    );
  }

  return (
    <AppShell>
      <h1>Pengaturan</h1>
      <p className="page-sub">
        Pengaturan dinamis aplikasi — sebelumnya menempel di kode, kini diubah dari halaman ini dan langsung berlaku
        untuk proses baru. Setiap perubahan tercatat di Log Aktivitas.
      </p>

      {terlarang ? (
        <div className="card">
          <h3 style={{ marginTop: 0 }}>Pengaturan tidak tersedia untuk peran Anda</h3>
          <p className="hint" style={{ fontSize: 13.5 }}>
            Halaman ini dapat dibaca oleh Owner, Admin Inventaris, dan Pimpinan / Kepala Unit, dan hanya dapat
            diubah oleh <b>Owner</b>. Peran Anda ({user?.peran}) tidak termasuk — hubungi Owner bila ada
            nilai yang perlu diubah.
          </p>
        </div>
      ) : (
        <>
          {!superAdmin && list.length > 0 && (
            <div className="ok-note" style={{ marginBottom: 14 }}>
              Anda melihat nilai dalam keadaan <b>terkunci (baca saja)</b> — mengubah pengaturan adalah hak Super
              Admin.
            </div>
          )}
          {error && <div className="error">{error}</div>}
          {notice && <div className="ok-note">{notice}</div>}

          <BrandingCard />

          {kelompok.map(({ nama, items }) => (
            <div className="card" key={nama} style={{ marginBottom: 14 }}>
              <h3 style={{ marginTop: 0 }}>{JUDUL_KELOMPOK[nama]}</h3>
              <p className="hint">{SUB_KELOMPOK[nama]}</p>
              <div className="form-2col">
                {items.map((s) => (
                  <div className="field" key={s.kunci} style={s.tipe === "template" ? { gridColumn: "1 / -1" } : undefined}>
                    <label>
                      <b>{LABEL_KUNCI[s.kunci] ?? s.kunci}</b>
                      {s.nilai !== s.nilai_bawaan && <span className="badge" style={{ marginLeft: 6 }}>diubah</span>}
                      <span style={{ display: "block", fontWeight: 400, fontSize: 11.5, color: "var(--muted)", marginTop: 1 }}>
                        {s.kunci}
                      </span>
                    </label>
                    {s.tipe === "template" ? (
                      <textarea
                        rows={3}
                        value={nilaiDraft(s.kunci)}
                        disabled={!superAdmin}
                        onChange={(e) => setDraft((d) => ({ ...d, [s.kunci]: e.target.value }))}
                      />
                    ) : s.tipe === "jenjang" ? (
                      <select
                        value={nilaiDraft(s.kunci)}
                        disabled={!superAdmin}
                        onChange={(e) => setDraft((d) => ({ ...d, [s.kunci]: e.target.value }))}
                      >
                        <option value="1">1 jenjang</option>
                        <option value="2">2 jenjang</option>
                        <option value="3">3 jenjang</option>
                      </select>
                    ) : s.tipe === "angka" ? (
                      // Nilai uang tampil berformat ribuan; yang masuk
                      // state (dan terkirim ke API) hanya digitnya.
                      <input
                        type="text"
                        inputMode="numeric"
                        value={formatRibuan(nilaiDraft(s.kunci))}
                        disabled={!superAdmin}
                        onChange={(e) => setDraft((d) => ({ ...d, [s.kunci]: e.target.value.replace(/[^0-9]/g, "") }))}
                      />
                    ) : (
                      <input
                        type="text"
                        value={nilaiDraft(s.kunci)}
                        disabled={!superAdmin}
                        onChange={(e) => setDraft((d) => ({ ...d, [s.kunci]: e.target.value }))}
                      />
                    )}
                    <span className="hint" style={{ display: "block", marginTop: 4 }}>
                      {s.keterangan}
                      {s.tipe === "angka" && Number(s.nilai) > 0 && <> Nilai saat ini: {rp(Number(s.nilai))}. </>}
                      <> Bawaan: {s.nilai_bawaan === "" ? "(kosong)" : s.tipe === "angka" ? formatRibuan(s.nilai_bawaan) : s.nilai_bawaan}.</>
                      {s.placeholder && s.placeholder.length > 0 && (
                        <>
                          {" "}
                          Placeholder sah: {s.placeholder.map((p) => `{${p}}`).join(", ")}.
                        </>
                      )}
                      {s.diubah_oleh && <> Terakhir diubah oleh {s.diubah_oleh}.</>}
                    </span>
                  </div>
                ))}
              </div>
              {nama === "Organisasi" && (
                <div style={{ marginTop: 6 }}>
                  <span className="hint" style={{ display: "block", marginBottom: 6 }}>
                    Pratinjau kop dokumen:
                  </span>
                  <div style={{ border: "1px solid var(--line)", borderRadius: 8, padding: "14px 16px", background: "#fff" }}>
                    {pratinjauKop()}
                    <div style={{ textAlign: "center", fontFamily: "Georgia, serif", fontSize: 15, color: "#222" }}>
                      — judul dokumen —
                    </div>
                  </div>
                </div>
              )}
              {superAdmin && (
                <div style={{ marginTop: 10 }}>
                  <button className="btn" disabled={simpan === nama} onClick={() => simpanKelompok(nama, items)}>
                    {simpan === nama ? "Menyimpan…" : `Simpan ${JUDUL_KELOMPOK[nama]}`}
                  </button>
                </div>
              )}
            </div>
          ))}
        </>
      )}
      {boleh("roles.manage") && <div style={{ marginTop: 16 }}><RolesAdmin /></div>}
    </AppShell>
  );
}
