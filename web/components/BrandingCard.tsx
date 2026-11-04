// Kartu Branding pada halaman Pengaturan (2026-10-31): judul
// aplikasi, warna primer & sekunder UI, logo, dan favicon milik
// PERUSAHAAN — berlaku untuk semua akun perusahaan, bukan hanya
// Owner. Membaca boleh oleh pemegang settings.view; mengubah hanya
// settings.update (bawaan: Owner) — ditegakkan server, kartu ini
// mencerminkannya.
//
// Nilai perusahaan yang KOSONG berarti mewarisi: branding global
// Master bila diatur, selain itu bawaan platform. Formulir
// menampilkan warisan itu agar Owner tahu persis apa yang sedang
// tampil sebelum ia menimpanya.
"use client";

import { useCallback, useEffect, useRef, useState } from "react";
import { ambilBlobURL, apiBranding, type BrandingView } from "@/lib/api";
import { inisialMerek } from "@/lib/branding";
import { useHak } from "@/lib/hak";
import { useAuthStore } from "@/store/auth";

export default function BrandingCard() {
  const { token, refreshMe } = useAuthStore();
  const { boleh, dimuat } = useHak();
  const bisaUbah = boleh("settings.update");
  const [view, setView] = useState<BrandingView | null>(null);
  const [judul, setJudul] = useState("");
  const [primer, setPrimer] = useState("");
  const [sekunder, setSekunder] = useState("");
  const [logoURL, setLogoURL] = useState<string | null>(null);
  const [faviconURL, setFaviconURL] = useState<string | null>(null);
  const [error, setError] = useState<string | null>(null);
  const [notice, setNotice] = useState<string | null>(null);
  const [sibuk, setSibuk] = useState(false);
  const logoRef = useRef<HTMLInputElement>(null);
  const faviconRef = useRef<HTMLInputElement>(null);

  // sinkronForm=false untuk aksi berkas (unggah/hapus logo &
  // favicon): respons membawa nilai teks TERSIMPAN, dan menimpa
  // formulir dengannya akan membuang ketikan judul/warna yang
  // belum disimpan TANPA peringatan (celah nyata yang ditemukan
  // uji browser ronde UX 2026-11-04, §32.1 — pengguna mengetik
  // judul baru lalu mengunggah logo, judulnya hilang). Aksi berkas
  // kini hanya menyegarkan `view` (keberadaan berkas & pratinjau);
  // sinkronisasi formulir hanya pada muat awal, simpan &
  // pengosongan eksplisit.
  const terapkanView = useCallback((v: BrandingView, sinkronForm = true) => {
    setView(v);
    if (!sinkronForm) return;
    setJudul(v.perusahaan.judul);
    setPrimer(v.perusahaan.warna_primer);
    setSekunder(v.perusahaan.warna_sekunder);
  }, []);

  useEffect(() => {
    if (!token || !dimuat || !boleh("settings.view")) return;
    apiBranding
      .lihat(token)
      .then(terapkanView)
      .catch((e: Error) => setError(e.message));
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [token, dimuat, terapkanView]);

  // Pratinjau berkas efektif (logo & favicon yang sedang tampil,
  // termasuk yang diwarisi dari global).
  useEffect(() => {
    let hidup = true;
    if (!token || !view?.efektif.logo_url) setLogoURL(null);
    else
      ambilBlobURL(token, view.efektif.logo_url).then((u) => {
        if (hidup) setLogoURL(u);
      });
    if (!token || !view?.efektif.favicon_url) setFaviconURL(null);
    else
      ambilBlobURL(token, view.efektif.favicon_url).then((u) => {
        if (hidup) setFaviconURL(u);
      });
    return () => {
      hidup = false;
    };
  }, [view, token]);

  if (!dimuat || !boleh("settings.view") || !view) return null;

  const ef = view.efektif;
  const judulTampil = judul.trim() || ef.judul;
  const primerTampil = primer || ef.warna_primer;
  const sekunderTampil = sekunder || ef.warna_sekunder;

  function keteranganWarisan(mentah: string, globalVal: string, bawaan: string): string {
    if (mentah) return "Nilai perusahaan sendiri — menimpa warisan.";
    if (globalVal) return `Sedang mewarisi branding global Master (${globalVal}). Isi untuk menimpa.`;
    return `Sedang mewarisi bawaan platform (${bawaan}). Isi untuk menimpa.`;
  }

  async function jalankan(fn: () => Promise<BrandingView>, pesan: string, sinkronForm = true) {
    setSibuk(true);
    setError(null);
    setNotice(null);
    try {
      const v = await fn();
      terapkanView(v, sinkronForm);
      await refreshMe();
      setNotice(pesan);
    } catch (e) {
      setError(e instanceof Error ? e.message : "Gagal memproses branding");
    } finally {
      setSibuk(false);
    }
  }

  function simpan() {
    if (!token) return;
    void jalankan(
      () => apiBranding.simpan(token, { judul, warna_primer: primer, warna_sekunder: sekunder }),
      "Branding perusahaan tersimpan — tampilan seluruh akun perusahaan langsung mengikuti."
    );
  }

  function kosongkan() {
    if (!token) return;
    setJudul("");
    setPrimer("");
    setSekunder("");
    void jalankan(
      () => apiBranding.simpan(token, { judul: "", warna_primer: "", warna_sekunder: "" }),
      "Nilai branding perusahaan dikosongkan — perusahaan kembali mewarisi branding platform."
    );
  }

  function unggah(jenis: "logo" | "favicon", file: File | undefined) {
    if (!token || !file) return;
    void jalankan(
      () =>
        jenis === "logo"
          ? apiBranding.unggahLogo(token, file)
          : apiBranding.unggahFavicon(token, file),
      jenis === "logo" ? "Logo perusahaan terpasang." : "Favicon perusahaan terpasang.",
      false
    );
  }

  function hapus(jenis: "logo" | "favicon") {
    if (!token) return;
    void jalankan(
      () => (jenis === "logo" ? apiBranding.hapusLogo(token) : apiBranding.hapusFavicon(token)),
      jenis === "logo"
        ? "Logo perusahaan dibuang — kembali ke warisan platform."
        : "Favicon perusahaan dibuang — kembali ke warisan platform.",
      false
    );
  }

  return (
    <div className="card" style={{ marginBottom: 14 }}>
      <h3 style={{ marginTop: 0 }}>Branding Aplikasi</h3>
      <p className="hint">
        Judul, warna, logo & favicon yang tampil untuk <b>seluruh akun perusahaan Anda</b> saat
        masuk — bukan hanya Owner. Kolom yang dikosongkan mewarisi branding global dari Master
        platform; bila Master pun belum mengatur, berlaku bawaan InvenTrack.
      </p>
      {error && <div className="error">{error}</div>}
      {notice && <div className="ok-note">{notice}</div>}

      {/* Pratinjau langsung dari draf formulir */}
      <div
        style={{
          border: "1px solid var(--line)",
          borderRadius: 16,
          padding: "14px 16px",
          marginBottom: 14,
          background: "linear-gradient(120deg, #fff, #faf9ff)",
        }}
      >
        <span className="hint" style={{ display: "block", marginBottom: 8 }}>
          Pratinjau:
        </span>
        <div className="brand" style={{ marginBottom: 10 }}>
          {logoURL ? (
            // eslint-disable-next-line @next/next/no-img-element
            <img src={logoURL} alt="" className="brand-logo" />
          ) : (
            <span className="brand-badge">{inisialMerek(judulTampil)}</span>
          )}
          <div>
            <b>{judulTampil}</b>
            <small>Nama perusahaan Anda</small>
          </div>
          {faviconURL && (
            // eslint-disable-next-line @next/next/no-img-element
            <img
              src={faviconURL}
              alt=""
              style={{ width: 16, height: 16, marginLeft: "auto" }}
              title="Favicon efektif"
            />
          )}
        </div>
        <div style={{ display: "flex", gap: 8 }}>
          <span
            style={{
              background: primerTampil,
              color: "#fff",
              fontWeight: 600,
              fontSize: 13,
              padding: "7px 14px",
              borderRadius: 999,
            }}
          >
            Tombol Primer
          </span>
          <span
            style={{
              background: sekunderTampil,
              color: "#fff",
              fontWeight: 600,
              fontSize: 13,
              padding: "7px 14px",
              borderRadius: 999,
            }}
          >
            Aksen Sekunder
          </span>
        </div>
      </div>

      <div className="form-2col">
        <div className="field">
          <label>
            <b>Judul Aplikasi</b>
          </label>
          <input
            type="text"
            value={judul}
            disabled={!bisaUbah}
            maxLength={60}
            placeholder={ef.judul}
            onChange={(e) => setJudul(e.target.value)}
          />
          <span className="hint" style={{ display: "block", marginTop: 4 }}>
            {keteranganWarisan(view.perusahaan.judul, view.global.judul, "InvenTrack")} Maks 60
            karakter; tampil di sidebar & judul tab browser.
          </span>
        </div>
        <div className="field">
          <label>
            <b>Warna Primer</b>
          </label>
          <div style={{ display: "flex", gap: 8, alignItems: "center" }}>
            <input
              type="color"
              value={primerTampil}
              disabled={!bisaUbah}
              style={{ width: 54, height: 38, padding: 2, flex: "none" }}
              onChange={(e) => setPrimer(e.target.value)}
            />
            <input
              type="text"
              value={primer}
              disabled={!bisaUbah}
              placeholder={ef.warna_primer}
              onChange={(e) => setPrimer(e.target.value)}
            />
          </div>
          <span className="hint" style={{ display: "block", marginTop: 4 }}>
            {keteranganWarisan(view.perusahaan.warna_primer, view.global.warna_primer, "#ea580c")}{" "}
            Format hex #RRGGBB — tombol, menu aktif, aksen utama.
          </span>
        </div>
        <div className="field">
          <label>
            <b>Warna Sekunder</b>
          </label>
          <div style={{ display: "flex", gap: 8, alignItems: "center" }}>
            <input
              type="color"
              value={sekunderTampil}
              disabled={!bisaUbah}
              style={{ width: 54, height: 38, padding: 2, flex: "none" }}
              onChange={(e) => setSekunder(e.target.value)}
            />
            <input
              type="text"
              value={sekunder}
              disabled={!bisaUbah}
              placeholder={ef.warna_sekunder}
              onChange={(e) => setSekunder(e.target.value)}
            />
          </div>
          <span className="hint" style={{ display: "block", marginTop: 4 }}>
            {keteranganWarisan(
              view.perusahaan.warna_sekunder,
              view.global.warna_sekunder,
              "#7c3aed"
            )}{" "}
            Pasangan gradasi & aksen gelembung.
          </span>
        </div>
        <div className="field">
          <label>
            <b>Logo & Favicon</b>
          </label>
          <div style={{ display: "flex", gap: 8, flexWrap: "wrap" }}>
            <button
              type="button"
              className="btn ghost small"
              disabled={!bisaUbah || sibuk}
              onClick={() => logoRef.current?.click()}
            >
              Unggah Logo
            </button>
            {view.perusahaan.logo_ada && (
              <button
                type="button"
                className="btn ghost small"
                disabled={!bisaUbah || sibuk}
                onClick={() => hapus("logo")}
              >
                Hapus Logo Perusahaan
              </button>
            )}
            <button
              type="button"
              className="btn ghost small"
              disabled={!bisaUbah || sibuk}
              onClick={() => faviconRef.current?.click()}
            >
              Unggah Favicon
            </button>
            {view.perusahaan.favicon_ada && (
              <button
                type="button"
                className="btn ghost small"
                disabled={!bisaUbah || sibuk}
                onClick={() => hapus("favicon")}
              >
                Hapus Favicon Perusahaan
              </button>
            )}
          </div>
          <input
            ref={logoRef}
            type="file"
            accept=".png,.jpg,.jpeg,.webp,.svg"
            style={{ display: "none" }}
            onChange={(e) => {
              unggah("logo", e.target.files?.[0]);
              e.target.value = "";
            }}
          />
          <input
            ref={faviconRef}
            type="file"
            accept=".png,.ico"
            style={{ display: "none" }}
            onChange={(e) => {
              unggah("favicon", e.target.files?.[0]);
              e.target.value = "";
            }}
          />
          <span className="hint" style={{ display: "block", marginTop: 4 }}>
            Logo: PNG/JPG/WebP/SVG maks 1 MB. Favicon: PNG/ICO maks 256 KB.{" "}
            {view.perusahaan.logo_ada
              ? "Logo saat ini milik perusahaan sendiri."
              : view.global.logo_ada
                ? "Logo yang tampil saat ini diwarisi dari global Master."
                : "Belum ada logo — sidebar memakai lencana inisial."}{" "}
            {view.perusahaan.favicon_ada
              ? "Favicon milik perusahaan sendiri."
              : view.global.favicon_ada
                ? "Favicon diwarisi dari global Master."
                : ""}
          </span>
        </div>
      </div>

      {bisaUbah ? (
        <div style={{ display: "flex", gap: 8, flexWrap: "wrap" }}>
          <button className="btn" disabled={sibuk} onClick={simpan}>
            {sibuk ? "Menyimpan…" : "Simpan Branding"}
          </button>
          <button className="btn ghost" disabled={sibuk} onClick={kosongkan}>
            Kembalikan ke Bawaan Platform
          </button>
        </div>
      ) : (
        <p className="hint" style={{ marginBottom: 0 }}>
          Peran Anda hanya dapat melihat branding — mengubahnya adalah hak pemegang izin ubah
          pengaturan (Owner).
        </p>
      )}
    </div>
  );
}
