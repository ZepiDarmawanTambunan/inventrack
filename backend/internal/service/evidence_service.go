package service

// EvidenceService: unggahan berkas bukti nyata (M2).
//
// Keputusan desain: berkas disimpan di folder uploads/ di LUAR database —
// database hanya menyimpan metadata (jenis bukti, path, petugas, waktu,
// kode aset) di evidence_files. Alasannya: berkas foto/dokumen besar,
// membengkak & sulit dicadangkan bila disimpan sebagai BLOB; metadata
// cukup untuk gerbang bukti, galeri, dan audit trail.

import (
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"

	"inventrack/backend/internal/models"
	"inventrack/backend/internal/repository"
	"inventrack/backend/internal/util"
)

// Batas ukuran unggahan sesuai spesifikasi prototipe.
const (
	MaxPhotoBytes = 10 << 20 // 10 MB untuk foto
	MaxDocBytes   = 20 << 20 // 20 MB untuk dokumen
)

var photoExts = map[string]bool{".jpg": true, ".jpeg": true, ".png": true, ".webp": true}
var docExts = map[string]bool{".pdf": true, ".jpg": true, ".jpeg": true, ".png": true}

// Daftar putih rujukan & jenis bukti (temuan probe API menyeluruh):
// dulu ref_tipe/jenis string bebas apa pun diterima dan tersimpan —
// baris bukti sampah ("jenis_ngawur", ref "ngawur") mengotori galeri
// & audit trail. Katalog jenis di bawah adalah gabungan seluruh
// jenis yang dipakai kode backend, frontend, dan gerbang bukti.
var refTipeSah = map[string]bool{
	"items": true, "goods_receipts": true, "mutations": true,
	"disposals": true, "maintenance": true, "opname": true,
}
var jenisBuktiSah = map[string]bool{
	"dokumen": true, "surat_jalan": true, "invoice_vendor": true,
	"sertifikat_kalibrasi": true,
	"foto_penerimaan":      true, "foto_kerusakan": true,
	"foto_keseluruhan": true, "foto_nameplate": true, "foto_label": true,
	"foto_master":       true,
	"foto_kondisi_bast": true, "foto_seri_bast": true,
	"foto_keluar": true, "foto_masuk": true,
	"foto_sebelum": true, "foto_sesudah": true,
	"foto_kondisi_terakhir": true, "foto_pemusnahan": true,
	"foto_verifikasi_mutasi": true, "foto_lokasi_kosong": true,
	"foto_temuan_opname": true,
}

// EvidenceService menyimpan berkas bukti + metadatanya.
type EvidenceService struct {
	Evidence  *repository.EvidenceRepo
	Logs      *repository.LogRepo
	UploadDir string
}

// Upload menyimpan satu berkas bukti dari stream multipart.
// Validasi tipe & ukuran dilakukan di sini (service), bukan di handler:
// foto (image/*) maks 10 MB, dokumen (PDF) maks 20 MB; tipe lain ditolak.
func (s *EvidenceService) Upload(actor *util.Claims, refType, refID, kind, assetCode, note string,
	src io.Reader, origName, contentType string, size int64) (*models.Evidence, error) {

	if strings.TrimSpace(kind) == "" || strings.TrimSpace(refID) == "" {
		return nil, ErrValidasi{"jenis bukti dan ref_id wajib diisi"}
	}
	if !refTipeSah[refType] {
		return nil, ErrValidasi{"ref_tipe bukti tidak dikenal: " + refType}
	}
	if !jenisBuktiSah[kind] {
		return nil, ErrValidasi{"jenis bukti tidak dikenal: " + kind}
	}
	// RBAC dinamis: pemegang evidence.upload_opname SAJA (bawaan:
	// Auditor) hanya boleh mengunggah bukti untuk opname — route
	// menerima kedua izin, pembedaan jenisnya ditegakkan di sini.
	if !actorHas(actor, "evidence.upload") && actorHas(actor, "evidence.upload_opname") && refType != "opname" {
		return nil, ErrTerlarang{"izin bukti Anda khusus opname — bukti modul lain tidak dapat diunggah"}
	}
	ext := strings.ToLower(filepath.Ext(origName))
	isPhoto := strings.HasPrefix(contentType, "image/")
	isDoc := contentType == "application/pdf" || ext == ".pdf"
	switch {
	case isPhoto:
		if !photoExts[ext] {
			return nil, ErrValidasi{"format foto tidak didukung (pakai JPG/PNG/WebP)"}
		}
		if size > MaxPhotoBytes {
			return nil, ErrValidasi{"ukuran foto melebihi batas 10 MB"}
		}
	case isDoc:
		if !docExts[ext] {
			return nil, ErrValidasi{"format dokumen tidak didukung (pakai PDF/JPG/PNG)"}
		}
		if size > MaxDocBytes {
			return nil, ErrValidasi{"ukuran dokumen melebihi batas 20 MB"}
		}
	default:
		return nil, ErrValidasi{"tipe berkas tidak didukung — hanya foto (JPG/PNG/WebP) atau dokumen PDF"}
	}

	// Baca isi berkas (terbatas) untuk DUA pemeriksaan integritas yang
	// tidak bisa dilakukan dari nama/tipe yang diklaim klien (temuan uji
	// manual Fase B): berkas 0 byte dan berkas yang isinya tidak sesuai
	// formatnya (mis. teks biasa diganti nama menjadi .jpg) harus ditolak
	// — bukti semacam itu tidak membuktikan apa pun.
	data, err := io.ReadAll(io.LimitReader(src, MaxDocBytes+1))
	if err != nil {
		return nil, fmt.Errorf("gagal membaca berkas bukti")
	}
	if len(data) == 0 {
		return nil, ErrValidasi{"berkas kosong tidak dapat menjadi bukti"}
	}
	if int64(len(data)) > MaxDocBytes || (isPhoto && int64(len(data)) > MaxPhotoBytes) {
		return nil, ErrValidasi{"ukuran berkas melebihi batas yang diizinkan"}
	}
	detected := http.DetectContentType(data)
	switch {
	case isPhoto:
		if detected != "image/jpeg" && detected != "image/png" && detected != "image/webp" {
			return nil, ErrValidasi{"isi berkas bukan foto yang sah (terdeteksi: " + detected + ")"}
		}
	case isDoc:
		if detected != "application/pdf" && detected != "image/jpeg" && detected != "image/png" {
			return nil, ErrValidasi{"isi berkas bukan dokumen yang sah (terdeteksi: " + detected + ")"}
		}
	}
	written := int64(len(data))

	if err := os.MkdirAll(s.UploadDir, 0o755); err != nil {
		return nil, err
	}
	// Nama berkas di server dibuat aman & unik; nama asli disimpan di metadata.
	safeKind := strings.ReplaceAll(kind, "/", "-")
	stamp := time.Now().Format("20060102-150405")
	uniq := fmt.Sprintf("%d", time.Now().UnixNano()%1000000)
	fileName := fmt.Sprintf("%s-%s-%s%s", stamp, safeKind, uniq, ext)
	full := filepath.Join(s.UploadDir, fileName)
	if err := os.WriteFile(full, data, 0o644); err != nil {
		return nil, fmt.Errorf("gagal menyimpan berkas bukti")
	}

	e := &models.Evidence{
		CompanyID: actor.CompanyID,
		RefType:   refType, RefID: refID, Kind: kind, FileName: origName,
		// Tipe konten yang disimpan adalah HASIL DETEKSI isi berkas,
		// bukan klaim pengunggah (temuan ronde review): unduhan
		// menyajikan tipe ini apa adanya, jadi klaim palsu tidak boleh
		// menjadi tipe sajian.
		FilePath: fileName, ContentType: detected, SizeBytes: written,
		AssetCode: assetCode, Note: note, UploadedBy: actor.Name,
	}
	id, err := s.Evidence.Insert(e, actor.UserID)
	if err != nil {
		_ = os.Remove(full)
		return nil, err
	}
	e.ID = id
	_ = s.Logs.Insert(models.ActivityLog{
		CompanyID: actor.CompanyID,
		UserID:    &actor.UserID, UserName: actor.Name, Action: "UPLOAD", Entity: "evidence",
		EntityID: fmt.Sprint(id), Description: "Mengunggah bukti " + kind + " untuk " + refType + " " + refID,
	})
	saved, err := s.Evidence.FindByID(actor.CompanyID, id)
	if err == nil && saved != nil {
		return saved, nil
	}
	return e, nil
}

// RequireKind memeriksa gerbang bukti: bukti dengan jenis tertentu harus
// sudah ada untuk rujukan itu. Mengembalikan bukti yang ditemukan.
// Dipakai bersama oleh GR, BAST, label, dan peminjaman — satu aturan,
// ditulis satu kali di service.
func RequireKind(repo *repository.EvidenceRepo, companyID int64, refType, refID, kind, pesan string) (*models.Evidence, error) {
	e, err := repo.FindKind(companyID, refType, refID, kind)
	if err != nil {
		return nil, err
	}
	if e == nil {
		return nil, ErrValidasi{pesan}
	}
	return e, nil
}

// RequireKindSince adalah RequireKind dengan syarat KESEGARAN: bukti
// harus diunggah pada/ sesudah waktu acuan. Dipakai peminjaman — foto
// keluar siklus sebelumnya tidak boleh menggerbangi checkout siklus
// baru, dan foto masuk lama tidak boleh menutup pengembalian baru
// (bukti basi; temuan uji manual Fase B).
func RequireKindSince(repo *repository.EvidenceRepo, companyID int64, refType, refID, kind, since, pesan string) (*models.Evidence, error) {
	e, err := repo.FindKindSince(companyID, refType, refID, kind, since)
	if err != nil {
		return nil, err
	}
	if e == nil {
		return nil, ErrValidasi{pesan}
	}
	return e, nil
}
