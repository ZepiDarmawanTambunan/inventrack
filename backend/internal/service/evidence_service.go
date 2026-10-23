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

	if err := os.MkdirAll(s.UploadDir, 0o755); err != nil {
		return nil, err
	}
	// Nama berkas di server dibuat aman & unik; nama asli disimpan di metadata.
	safeKind := strings.ReplaceAll(kind, "/", "-")
	stamp := time.Now().Format("20060102-150405")
	uniq := fmt.Sprintf("%d", time.Now().UnixNano()%1000000)
	fileName := fmt.Sprintf("%s-%s-%s%s", stamp, safeKind, uniq, ext)
	full := filepath.Join(s.UploadDir, fileName)
	f, err := os.Create(full)
	if err != nil {
		return nil, err
	}
	written, copyErr := io.Copy(f, io.LimitReader(src, MaxDocBytes+1))
	closeErr := f.Close()
	if copyErr != nil || closeErr != nil {
		_ = os.Remove(full)
		return nil, fmt.Errorf("gagal menyimpan berkas bukti")
	}
	// Jaring pengaman: ukuran aktual melebihi batas dokumen terbesar.
	if written > MaxDocBytes || (isPhoto && written > MaxPhotoBytes) {
		_ = os.Remove(full)
		return nil, ErrValidasi{"ukuran berkas melebihi batas yang diizinkan"}
	}

	e := &models.Evidence{
		RefType: refType, RefID: refID, Kind: kind, FileName: origName,
		FilePath: fileName, ContentType: contentType, SizeBytes: written,
		AssetCode: assetCode, Note: note, UploadedBy: actor.Name,
	}
	id, err := s.Evidence.Insert(e, actor.UserID)
	if err != nil {
		_ = os.Remove(full)
		return nil, err
	}
	e.ID = id
	_ = s.Logs.Insert(models.ActivityLog{
		UserID: &actor.UserID, UserName: actor.Name, Action: "UPLOAD", Entity: "evidence",
		EntityID: fmt.Sprint(id), Description: "Mengunggah bukti " + kind + " untuk " + refType + " " + refID,
	})
	saved, err := s.Evidence.FindByID(id)
	if err == nil && saved != nil {
		return saved, nil
	}
	return e, nil
}

// RequireKind memeriksa gerbang bukti: bukti dengan jenis tertentu harus
// sudah ada untuk rujukan itu. Mengembalikan bukti yang ditemukan.
// Dipakai bersama oleh GR, BAST, label, dan peminjaman — satu aturan,
// ditulis satu kali di service.
func RequireKind(repo *repository.EvidenceRepo, refType, refID, kind, pesan string) (*models.Evidence, error) {
	e, err := repo.FindKind(refType, refID, kind)
	if err != nil {
		return nil, err
	}
	if e == nil {
		return nil, ErrValidasi{pesan}
	}
	return e, nil
}
