// Pengaturan Platform (SaaS Fase 3 — formulir di atas endpoint
// Fase 2): mode & token Midtrans serta kredensial Google Auth,
// tersimpan TERENKRIPSI di database platform. Nilai rahasia tidak
// pernah ditampilkan utuh: placeholder hanya memperlihatkan ekor
// ter-masking; kolom dikosongkan = tidak berubah; opsi "hapus"
// menghapus nilai tersimpan. URL callback Google ditampilkan
// hanya-baca siap salin untuk didaftarkan di Google Cloud Console
// (dipakai Login dengan Google pada Fase 4). Di bawahnya, kartu
// Keamanan (lanjutan SaaS) mengubah kata sandi Master lewat
// PUT /master/sandi.
"use client";

import { useCallback, useEffect, useState } from "react";
import {
  apiMaster,
  type PengaturanPlatform,
  type PengaturanPlatformInput,
} from "@/lib/api";
import { useAuthStore } from "@/store/auth";

export default function PlatformPengaturanPage() {
  const { token, refreshMe } = useAuthStore();
  const [cfg, setCfg] = useState<PengaturanPlatform | null>(null);
  const [mode, setMode] = useState("sandbox");
  const [serverKey, setServerKey] = useState("");
  const [clientKey, setClientKey] = useState("");
  const [googleId, setGoogleId] = useState("");
  const [googleSecret, setGoogleSecret] = useState("");
  const [googleAktif, setGoogleAktif] = useState(true);
  const [hapus, setHapus] = useState({
    server: false,
    client: false,
    gid: false,
    gsecret: false,
  });
  const [gagal, setGagal] = useState<string | null>(null);
  const [pesan, setPesan] = useState<string | null>(null);
  const [sibuk, setSibuk] = useState(false);
  // Branding Global (2026-10-31): nilai mentah lapisan Master —
  // "" berarti belum diatur (bawaan kode yang berlaku).
  const [bJudul, setBJudul] = useState("");
  const [bPrimer, setBPrimer] = useState("");
  const [bSekunder, setBSekunder] = useState("");
  const [sibukBranding, setSibukBranding] = useState(false);
  const [asal, setAsal] = useState("");
  // Keamanan — ganti kata sandi Master (PUT /master/sandi).
  const [sandiLama, setSandiLama] = useState("");
  const [sandiBaru, setSandiBaru] = useState("");
  const [sandiKonfirmasi, setSandiKonfirmasi] = useState("");
  const [gagalSandi, setGagalSandi] = useState<string | null>(null);
  const [pesanSandi, setPesanSandi] = useState<string | null>(null);
  const [sibukSandi, setSibukSandi] = useState(false);

  useEffect(() => {
    if (typeof window !== "undefined") setAsal(window.location.origin);
  }, []);

  const muat = useCallback(() => {
    if (!token) return;
    apiMaster
      .pengaturan(token)
      .then((v) => {
        setCfg(v);
        setMode(v.midtrans_mode || "sandbox");
        setGoogleId(v.google_client_id || "");
        setGoogleAktif(v.google_aktif !== false);
        setBJudul(v.branding_judul || "");
        setBPrimer(v.branding_warna_primer || "");
        setBSekunder(v.branding_warna_sekunder || "");
        setGagal(null);
      })
      .catch((e) =>
        setGagal(e instanceof Error ? e.message : "Gagal memuat pengaturan")
      );
  }, [token]);

  useEffect(() => {
    muat();
  }, [muat]);

  async function simpan() {
    if (!token) return;
    setSibuk(true);
    setPesan(null);
    setGagal(null);
    const body: PengaturanPlatformInput = {
      midtrans_mode: mode,
      google_aktif: googleAktif,
      // Branding global teks selalu dikirim apa adanya dari
      // formulir: "" = buang (kembali ke bawaan kode).
      branding_judul: bJudul,
      branding_warna_primer: bPrimer,
      branding_warna_sekunder: bSekunder,
    };
    if (serverKey) body.midtrans_server_key = serverKey;
    if (clientKey) body.midtrans_client_key = clientKey;
    if (googleSecret) body.google_client_secret = googleSecret;
    // Client ID teks biasa: kirim hanya bila berubah dari yang tampil.
    if (cfg && googleId !== cfg.google_client_id) body.google_client_id = googleId;
    if (hapus.server) body.hapus_midtrans_server_key = true;
    if (hapus.client) body.hapus_midtrans_client_key = true;
    if (hapus.gid) body.hapus_google_client_id = true;
    if (hapus.gsecret) body.hapus_google_client_secret = true;
    try {
      const v = await apiMaster.simpanPengaturan(token, body);
      setCfg(v);
      setMode(v.midtrans_mode || "sandbox");
      setGoogleId(v.google_client_id || "");
      setGoogleAktif(v.google_aktif !== false);
      setBJudul(v.branding_judul || "");
      setBPrimer(v.branding_warna_primer || "");
      setBSekunder(v.branding_warna_sekunder || "");
      setServerKey("");
      setClientKey("");
      setGoogleSecret("");
      setHapus({ server: false, client: false, gid: false, gsecret: false });
      // Segarkan sesi agar branding global baru (judul dari
      // /auth/me) langsung tampil di shell Master sendiri —
      // sebelumnya shell Master menampilkan judul lama sampai
      // masuk ulang (celah ditemukan uji browser ronde UX
      // 2026-11-04, §32.1; sisi tenant sudah menyegarkan lewat
      // BrandingCard.jalankan → refreshMe).
      await refreshMe();
      setPesan("Pengaturan platform tersimpan.");
    } catch (e) {
      setGagal(e instanceof Error ? e.message : "Gagal menyimpan pengaturan");
    } finally {
      setSibuk(false);
    }
  }

  async function ubahSandi() {
    if (!token) return;
    setGagalSandi(null);
    setPesanSandi(null);
    // Validasi sisi klien (server menegakkan aturan yang sama).
    if (!sandiLama || !sandiBaru || !sandiKonfirmasi) {
      setGagalSandi("Semua kolom kata sandi wajib diisi.");
      return;
    }
    if (sandiBaru.length < 8) {
      setGagalSandi("Kata sandi baru minimal 8 karakter.");
      return;
    }
    if (sandiBaru !== sandiKonfirmasi) {
      setGagalSandi("Konfirmasi kata sandi baru tidak sama.");
      return;
    }
    if (sandiBaru === sandiLama) {
      setGagalSandi("Kata sandi baru tidak boleh sama dengan kata sandi saat ini.");
      return;
    }
    setSibukSandi(true);
    try {
      const v = await apiMaster.gantiSandi(token, {
        sandi_saat_ini: sandiLama,
        sandi_baru: sandiBaru,
      });
      setPesanSandi(v.pesan || "Kata sandi berhasil diubah.");
      setSandiLama("");
      setSandiBaru("");
      setSandiKonfirmasi("");
    } catch (e) {
      setGagalSandi(
        e instanceof Error ? e.message : "Gagal mengubah kata sandi"
      );
    } finally {
      setSibukSandi(false);
    }
  }

  // Unggah/hapus berkas branding global — langsung berlaku saat
  // diunggah (tidak menunggu tombol Simpan Pengaturan).
  async function berkasBranding(
    jenis: "logo" | "favicon",
    aksi: "unggah" | "hapus",
    file?: File
  ) {
    if (!token) return;
    setSibukBranding(true);
    setPesan(null);
    setGagal(null);
    try {
      let v: PengaturanPlatform;
      if (aksi === "unggah") {
        if (!file) return;
        v =
          jenis === "logo"
            ? await apiMaster.unggahLogoGlobal(token, file)
            : await apiMaster.unggahFaviconGlobal(token, file);
      } else {
        v =
          jenis === "logo"
            ? await apiMaster.hapusLogoGlobal(token)
            : await apiMaster.hapusFaviconGlobal(token);
      }
      setCfg(v);
      // Sama seperti simpanPengaturan: logo/favicon global baru
      // harus langsung tampil di shell Master (refreshMe di atas).
      await refreshMe();
      setPesan(
        aksi === "unggah"
          ? `Berkas ${jenis} global terpasang.`
          : `Berkas ${jenis} global dibuang.`
      );
    } catch (e) {
      setGagal(e instanceof Error ? e.message : "Gagal memproses berkas branding");
    } finally {
      setSibukBranding(false);
    }
  }

  const placeholderRahasia = (s?: { diatur: boolean; ekor?: string }) =>
    s?.diatur
      ? `Sudah diatur (berakhiran ${s.ekor ?? "••••"}) — kosongkan bila tidak berubah`
      : "Belum diatur";

  // Fase 4: redirect_uri efektif kini DIHITUNG SERVER dari
  // konfigurasinya (APP_PUBLIC_URL / GOOGLE_REDIRECT_BASE) dan
  // dikirim sebagai google_redirect_uri — pakai itu bila ada,
  // karena itulah yang benar-benar dipakai alur OAuth. Perkiraan
  // dari origin browser hanya cadangan bila server belum
  // mengirimnya.
  const urlCallback =
    cfg?.google_redirect_uri ?? `${asal}/api/v1/auth/google/callback`;

  return (
    <div style={{ maxWidth: 720 }}>
      <h1 style={{ fontSize: 22, margin: "0 0 4px" }}>Pengaturan Platform</h1>
      <p className="hint" style={{ marginTop: 0 }}>
        Token Midtrans & kredensial Google milik platform — tersimpan
        terenkripsi di database dan tidak pernah ditampilkan utuh.
        Mengubah mode atau Server Key langsung memengaruhi checkout
        semua perusahaan.
      </p>
      {gagal && <div className="error">{gagal}</div>}
      {pesan && <div className="ok-note">{pesan}</div>}

      <div className="card" style={{ marginBottom: 16 }}>
        <h2 style={{ fontSize: 16, marginTop: 0 }}>Pembayaran — Midtrans</h2>
        <div className="field">
          <label>Mode Midtrans</label>
          <div style={{ display: "flex", gap: 16 }}>
            <label className="check">
              <input
                type="radio"
                name="midtrans-mode"
                checked={mode === "sandbox"}
                onChange={() => setMode("sandbox")}
              />{" "}
              Sandbox (pengembangan)
            </label>
            <label className="check">
              <input
                type="radio"
                name="midtrans-mode"
                checked={mode === "production"}
                onChange={() => setMode("production")}
              />{" "}
              Production (live)
            </label>
          </div>
          <p className="hint" style={{ margin: "6px 0 0" }}>
            Mode tersimpan menentukan host Snap & verifikasi webhook.
            Gunakan Production hanya bila Server Key & Client Key
            production sudah terpasang.
          </p>
        </div>
        <div className="field">
          <label htmlFor="sk">Server Key</label>
          <input
            id="sk"
            type="password"
            autoComplete="off"
            placeholder={placeholderRahasia(cfg?.midtrans_server_key)}
            value={serverKey}
            onChange={(e) => setServerKey(e.target.value)}
          />
          {cfg?.midtrans_server_key.diatur && (
            <label className="check" style={{ marginTop: 6 }}>
              <input
                type="checkbox"
                checked={hapus.server}
                onChange={(e) => setHapus({ ...hapus, server: e.target.checked })}
              />{" "}
              Hapus Server Key tersimpan
            </label>
          )}
        </div>
        <div className="field">
          <label htmlFor="ck">Client Key</label>
          <input
            id="ck"
            type="password"
            autoComplete="off"
            placeholder={placeholderRahasia(cfg?.midtrans_client_key)}
            value={clientKey}
            onChange={(e) => setClientKey(e.target.value)}
          />
          {cfg?.midtrans_client_key.diatur && (
            <label className="check" style={{ marginTop: 6 }}>
              <input
                type="checkbox"
                checked={hapus.client}
                onChange={(e) => setHapus({ ...hapus, client: e.target.checked })}
              />{" "}
              Hapus Client Key tersimpan
            </label>
          )}
        </div>
        <p className="hint" style={{ margin: 0 }}>
          URL notifikasi (webhook) yang didaftarkan di dashboard Midtrans:{" "}
          <code>{asal}/api/v1/webhooks/midtrans</code>
        </p>
      </div>

      <div className="card" style={{ marginBottom: 16 }}>
        <h2 style={{ fontSize: 16, marginTop: 0 }}>Login Google</h2>
        <div className="field">
          <label className="check">
            <input
              type="checkbox"
              checked={googleAktif}
              onChange={(e) => setGoogleAktif(e.target.checked)}
            />{" "}
            Login Google aktif
          </label>
          <p className="hint" style={{ margin: "6px 0 0" }}>
            Bila nonaktif, tombol &apos;Lanjutkan dengan Google&apos;
            disembunyikan di halaman masuk/daftar dan alur login Google
            ditolak — Client ID & Secret TIDAK ikut terhapus, menyalakan
            lagi langsung memulihkan.
          </p>
        </div>
        <div className="field">
          <label htmlFor="gid">Google Client ID</label>
          <input
            id="gid"
            type="text"
            autoComplete="off"
            placeholder="Belum diatur"
            value={googleId}
            onChange={(e) => setGoogleId(e.target.value)}
          />
          {cfg?.google_client_id && (
            <label className="check" style={{ marginTop: 6 }}>
              <input
                type="checkbox"
                checked={hapus.gid}
                onChange={(e) => setHapus({ ...hapus, gid: e.target.checked })}
              />{" "}
              Hapus Google Client ID tersimpan
            </label>
          )}
        </div>
        <div className="field">
          <label htmlFor="gs">Google Client Secret</label>
          <input
            id="gs"
            type="password"
            autoComplete="off"
            placeholder={placeholderRahasia(cfg?.google_client_secret)}
            value={googleSecret}
            onChange={(e) => setGoogleSecret(e.target.value)}
          />
          {cfg?.google_client_secret.diatur && (
            <label className="check" style={{ marginTop: 6 }}>
              <input
                type="checkbox"
                checked={hapus.gsecret}
                onChange={(e) => setHapus({ ...hapus, gsecret: e.target.checked })}
              />{" "}
              Hapus Google Client Secret tersimpan
            </label>
          )}
        </div>
        <div className="field">
          <label htmlFor="gcb">URL Callback Google (hanya-baca)</label>
          <input id="gcb" type="text" readOnly value={urlCallback} onFocus={(e) => e.target.select()} />
          <p className="hint" style={{ margin: "6px 0 0" }}>
            Daftarkan URL persis ini sebagai <i>Authorized redirect URI</i> di
            Google Cloud Console agar Login dengan Google (Fase 4) dapat
            bekerja.
          </p>
        </div>
      </div>

      <div className="card" style={{ marginBottom: 16 }}>
        <h2 style={{ fontSize: 16, marginTop: 0 }}>Branding Global</h2>
        <p className="hint" style={{ marginTop: 0 }}>
          Judul, warna, logo & favicon bawaan platform. Nilai global{" "}
          <b>hanya berlaku untuk perusahaan yang belum mengatur branding
          sendiri</b> — perusahaan yang sudah punya nilai sendiri TIDAK
          tertimpa. Kolom dikosongkan = kembali ke bawaan InvenTrack.
          Halaman masuk & daftar juga memakai branding global ini.
        </p>
        <div
          style={{
            display: "flex",
            gap: 8,
            alignItems: "center",
            border: "1px solid var(--line)",
            borderRadius: 16,
            padding: "10px 14px",
            marginBottom: 12,
          }}
        >
          <span
            style={{
              background: bPrimer || "#ea580c",
              color: "#fff",
              fontWeight: 600,
              fontSize: 13,
              padding: "7px 14px",
              borderRadius: 999,
            }}
          >
            {bJudul || "InvenTrack"}
          </span>
          <span
            style={{
              background: bSekunder || "#7c3aed",
              color: "#fff",
              fontWeight: 600,
              fontSize: 13,
              padding: "7px 14px",
              borderRadius: 999,
            }}
          >
            Aksen Sekunder
          </span>
          <span className="hint">Pratinjau warna & judul efektif global</span>
        </div>
        <div className="field">
          <label htmlFor="bj">Judul Aplikasi Global</label>
          <input
            id="bj"
            type="text"
            maxLength={60}
            placeholder="InvenTrack"
            value={bJudul}
            onChange={(e) => setBJudul(e.target.value)}
          />
        </div>
        <div className="field">
          <label>Warna Primer Global</label>
          <div style={{ display: "flex", gap: 8, alignItems: "center" }}>
            <input
              type="color"
              value={bPrimer || "#ea580c"}
              style={{ width: 54, height: 38, padding: 2, flex: "none" }}
              onChange={(e) => setBPrimer(e.target.value)}
            />
            <input
              type="text"
              placeholder="#ea580c"
              value={bPrimer}
              onChange={(e) => setBPrimer(e.target.value)}
            />
          </div>
        </div>
        <div className="field">
          <label>Warna Sekunder Global</label>
          <div style={{ display: "flex", gap: 8, alignItems: "center" }}>
            <input
              type="color"
              value={bSekunder || "#7c3aed"}
              style={{ width: 54, height: 38, padding: 2, flex: "none" }}
              onChange={(e) => setBSekunder(e.target.value)}
            />
            <input
              type="text"
              placeholder="#7c3aed"
              value={bSekunder}
              onChange={(e) => setBSekunder(e.target.value)}
            />
          </div>
        </div>
        <div className="field">
          <label>Logo & Favicon Global</label>
          <div style={{ display: "flex", gap: 8, flexWrap: "wrap", alignItems: "center" }}>
            <label className="btn ghost small" style={{ cursor: "pointer" }}>
              Unggah Logo
              <input
                type="file"
                accept=".png,.jpg,.jpeg,.webp,.svg"
                style={{ display: "none" }}
                onChange={(e) => {
                  void berkasBranding("logo", "unggah", e.target.files?.[0]);
                  e.target.value = "";
                }}
              />
            </label>
            {cfg?.branding_logo_ada && (
              <button
                type="button"
                className="btn ghost small"
                disabled={sibukBranding}
                onClick={() => void berkasBranding("logo", "hapus")}
              >
                Hapus Logo Global
              </button>
            )}
            <label className="btn ghost small" style={{ cursor: "pointer" }}>
              Unggah Favicon
              <input
                type="file"
                accept=".png,.ico"
                style={{ display: "none" }}
                onChange={(e) => {
                  void berkasBranding("favicon", "unggah", e.target.files?.[0]);
                  e.target.value = "";
                }}
              />
            </label>
            {cfg?.branding_favicon_ada && (
              <button
                type="button"
                className="btn ghost small"
                disabled={sibukBranding}
                onClick={() => void berkasBranding("favicon", "hapus")}
              >
                Hapus Favicon Global
              </button>
            )}
          </div>
          <p className="hint" style={{ margin: "6px 0 0" }}>
            Logo PNG/JPG/WebP/SVG maks 1 MB; favicon PNG/ICO maks 256 KB.
            Unggahan langsung berlaku (tanpa tombol Simpan).{" "}
            {cfg?.branding_logo_ada
              ? "Logo global sedang terpasang."
              : "Belum ada logo global."}
          </p>
        </div>
      </div>

      <button className="btn" onClick={simpan} disabled={sibuk || !cfg}>
        {sibuk ? "Menyimpan…" : "Simpan Pengaturan"}
      </button>

      <div className="card" style={{ marginTop: 16 }}>
        <h2 style={{ fontSize: 16, marginTop: 0 }}>Keamanan — Ganti Kata Sandi</h2>
        <p className="hint" style={{ marginTop: 0 }}>
          Mengubah kata sandi akun Master yang sedang masuk. Sandi
          saat ini diverifikasi server; setelah berhasil, sesi Anda
          tetap aktif — tidak perlu masuk ulang.
        </p>
        {gagalSandi && <div className="error">{gagalSandi}</div>}
        {pesanSandi && <div className="ok-note">{pesanSandi}</div>}
        <div className="field">
          <label htmlFor="sl">Sandi Saat Ini</label>
          <input
            id="sl"
            type="password"
            autoComplete="current-password"
            value={sandiLama}
            onChange={(e) => setSandiLama(e.target.value)}
          />
        </div>
        <div className="field">
          <label htmlFor="sb">Sandi Baru</label>
          <input
            id="sb"
            type="password"
            autoComplete="new-password"
            value={sandiBaru}
            onChange={(e) => setSandiBaru(e.target.value)}
          />
          <p className="hint" style={{ margin: "6px 0 0" }}>
            Minimal 8 karakter dan tidak boleh sama dengan sandi saat ini.
          </p>
        </div>
        <div className="field">
          <label htmlFor="sk2">Konfirmasi Sandi Baru</label>
          <input
            id="sk2"
            type="password"
            autoComplete="new-password"
            value={sandiKonfirmasi}
            onChange={(e) => setSandiKonfirmasi(e.target.value)}
          />
        </div>
        <button className="btn" onClick={ubahSandi} disabled={sibukSandi}>
          {sibukSandi ? "Mengubah…" : "Ubah Kata Sandi"}
        </button>
      </div>
    </div>
  );
}
