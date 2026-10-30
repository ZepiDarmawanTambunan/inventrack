package service

// TicketService (SaaS Fase 4): tiket pengaduan perusahaan → Master.
//
// Dua sisi pemakaian dari satu service:
//   - TENANT (actor = klaim pengguna perusahaan): semua baca/tulis
//     tersaring company aktor — tiket perusahaan lain tidak
//     ditemukan (404), sesuai kaidah isolasi tenant Fase 1.
//   - MASTER (route dijaga RequireMaster): membaca lintas
//     perusahaan, membalas, dan mengubah KEMAJUAN (status/progres).
//     Setiap perubahan kemajuan menulis pesan SISTEM ke utas dan
//     notifikasi dalam aplikasi untuk perusahaan pemilik tiket.
//
// Status: baru → diproses → menunggu → selesai → ditutup.
// Progres 0–100; berstatus selesai selalu berarti progres 100;
// tiket ditutup bersifat akhir (tidak bisa dibalas/diubah lagi).

import (
	"fmt"
	"strconv"
	"strings"
	"time"

	"inventrack/backend/internal/models"
	"inventrack/backend/internal/repository"
	"inventrack/backend/internal/util"
)

// KategoriTiket adalah daftar kategori pengaduan yang sah.
var KategoriTiket = []string{"Teknis", "Pembayaran", "Akun", "Lainnya"}

// PrioritasTiket adalah daftar prioritas yang sah.
var PrioritasTiket = []string{"Rendah", "Sedang", "Tinggi"}

// LabelStatusTiket memetakan status tersimpan ke label tampilan.
var LabelStatusTiket = map[string]string{
	models.TiketBaru:     "Baru",
	models.TiketDiproses: "Diproses",
	models.TiketMenunggu: "Menunggu Info",
	models.TiketSelesai:  "Selesai",
	models.TiketDitutup:  "Ditutup",
}

func statusTiketSah(s string) bool {
	_, ok := LabelStatusTiket[s]
	return ok
}

func termasuk(daftar []string, v string) bool {
	for _, d := range daftar {
		if d == v {
			return true
		}
	}
	return false
}

// TicketService menampung repo tiket & notifikasi.
type TicketService struct {
	Repo  *repository.TicketRepo
	Notif *repository.NotificationRepo
	Logs  *repository.LogRepo
	// Lookup konteks untuk sisi Master (detail menampilkan nama
	// perusahaan & pembuat tiket).
	Saas  *repository.SaasRepo
	Users *repository.UserRepo
}

// DaftarTiketView adalah respons daftar tiket (kedua sisi):
// halaman baris + total + hitungan per status.
type DaftarTiketView struct {
	Daftar     []models.Ticket `json:"daftar"`
	Total      int             `json:"total"`
	Halaman    int             `json:"halaman"`
	PerHalaman int             `json:"per_halaman"`
	Hitungan   map[string]int  `json:"hitungan"`
}

// DetailTiketView adalah respons detail: tiket + seluruh utasnya
// (+ info perusahaan & pembuat untuk sisi Master).
type DetailTiketView struct {
	Tiket      *models.Ticket            `json:"tiket"`
	Pesan      []models.TicketMessage    `json:"pesan"`
	Perusahaan *models.PerusahaanRingkas `json:"perusahaan,omitempty"`
	Pembuat    *PembuatView              `json:"pembuat,omitempty"`
}

// PembuatView adalah ringkasan akun pembuat tiket (sisi Master).
type PembuatView struct {
	ID    int64  `json:"id"`
	Nama  string `json:"nama"`
	Email string `json:"email"`
}

// BuatInput adalah body pembuatan tiket oleh tenant.
type BuatTiketInput struct {
	Kategori  string `json:"kategori"`
	Prioritas string `json:"prioritas"`
	Judul     string `json:"judul"`
	Isi       string `json:"isi"`
}

// Buat membuat tiket baru (status baru, progres 0) beserta pesan
// pertamanya dari isi pengaduan.
func (s *TicketService) Buat(actor *util.Claims, in BuatTiketInput) (*models.Ticket, error) {
	kategori := strings.TrimSpace(in.Kategori)
	prioritas := strings.TrimSpace(in.Prioritas)
	judul := strings.TrimSpace(in.Judul)
	isi := strings.TrimSpace(in.Isi)
	if !termasuk(KategoriTiket, kategori) {
		return nil, ErrValidasi{"kategori tiket tidak dikenal: " + kategori + " (pilihan: Teknis, Pembayaran, Akun, Lainnya)"}
	}
	if prioritas == "" {
		prioritas = "Sedang"
	}
	if !termasuk(PrioritasTiket, prioritas) {
		return nil, ErrValidasi{"prioritas tiket tidak dikenal: " + prioritas + " (pilihan: Rendah, Sedang, Tinggi)"}
	}
	if judul == "" {
		return nil, ErrValidasi{"judul tiket wajib diisi"}
	}
	if isi == "" {
		return nil, ErrValidasi{"isi pengaduan wajib diisi"}
	}
	t := &models.Ticket{
		CompanyID: actor.CompanyID, DibuatOleh: actor.UserID,
		Kategori: kategori, Prioritas: prioritas, Judul: judul,
		Status: models.TiketBaru, Progres: 0,
	}
	id, err := s.Repo.InsertTicket(t)
	if err != nil {
		return nil, err
	}
	if _, err := s.Repo.InsertMessage(&models.TicketMessage{
		TicketID: id, PengirimID: &actor.UserID, Sisi: models.SisiOwner, Isi: isi,
	}); err != nil {
		return nil, err
	}
	_ = s.Logs.Insert(models.ActivityLog{
		CompanyID: actor.CompanyID, UserID: &actor.UserID, UserName: actor.Name,
		Action: "TICKET_CREATE", Entity: "tickets", EntityID: fmt.Sprint(id),
		Description: "Membuat tiket pengaduan ke Master: " + judul,
	})
	return s.Repo.FindByCompany(actor.CompanyID, id)
}

// DaftarTenant mengembalikan tiket perusahaan aktor sendiri.
func (s *TicketService) DaftarTenant(actor *util.Claims, status string, halaman, perHalaman int) (*DaftarTiketView, error) {
	if status != "" && !statusTiketSah(status) {
		return nil, ErrValidasi{"status tiket tidak dikenal: " + status}
	}
	daftar, total, err := s.Repo.ListByCompany(actor.CompanyID, status,
		perHalaman, (halaman-1)*perHalaman)
	if err != nil {
		return nil, err
	}
	hitungan, err := s.Repo.HitunganPerStatus(actor.CompanyID)
	if err != nil {
		return nil, err
	}
	return &DaftarTiketView{
		Daftar: daftar, Total: total, Halaman: halaman,
		PerHalaman: perHalaman, Hitungan: hitungan,
	}, nil
}

// DetailTenant mengembalikan tiket + utasnya — hanya milik
// perusahaan aktor (perusahaan lain → ErrTidakKetemu/404).
func (s *TicketService) DetailTenant(actor *util.Claims, id int64) (*DetailTiketView, error) {
	t, err := s.Repo.FindByCompany(actor.CompanyID, id)
	if err != nil {
		return nil, err
	}
	if t == nil {
		return nil, ErrTidakKetemu{"tiket tidak ditemukan"}
	}
	pesan, err := s.Repo.ListMessages(id)
	if err != nil {
		return nil, err
	}
	return &DetailTiketView{Tiket: t, Pesan: pesan}, nil
}

// BalasTenant menambahkan balasan perusahaan ke utas tiketnya.
// Tiket yang sudah ditutup bersifat akhir → 422.
func (s *TicketService) BalasTenant(actor *util.Claims, id int64, isi string) (*models.TicketMessage, error) {
	isi = strings.TrimSpace(isi)
	if isi == "" {
		return nil, ErrValidasi{"isi balasan wajib diisi"}
	}
	t, err := s.Repo.FindByCompany(actor.CompanyID, id)
	if err != nil {
		return nil, err
	}
	if t == nil {
		return nil, ErrTidakKetemu{"tiket tidak ditemukan"}
	}
	if t.Status == models.TiketDitutup {
		return nil, ErrValidasi{"tiket sudah ditutup — buat tiket baru bila masih ada kendala"}
	}
	m := &models.TicketMessage{
		TicketID: id, PengirimID: &actor.UserID, Sisi: models.SisiOwner, Isi: isi,
	}
	if _, err := s.Repo.InsertMessage(m); err != nil {
		return nil, err
	}
	_ = s.Repo.Sentuh(id)
	return m, nil
}

// TutupTenant menutup tiket milik perusahaan aktor — hanya sah
// dari status selesai (Master sudah menyatakan pekerjaan tuntas;
// perusahaan mengonfirmasi dengan menutupnya). Menulis pesan
// sistem penutup ke utas.
func (s *TicketService) TutupTenant(actor *util.Claims, id int64) (*models.Ticket, error) {
	t, err := s.Repo.FindByCompany(actor.CompanyID, id)
	if err != nil {
		return nil, err
	}
	if t == nil {
		return nil, ErrTidakKetemu{"tiket tidak ditemukan"}
	}
	if t.Status != models.TiketSelesai {
		return nil, ErrValidasi{"tiket hanya dapat ditutup setelah berstatus Selesai (status sekarang: " +
			LabelStatusTiket[t.Status] + ")"}
	}
	now := time.Now().Format("2006-01-02 15:04:05")
	if err := s.Repo.UpdateTiket(id, map[string]any{
		"status": models.TiketDitutup, "ditutup_pada": now,
	}); err != nil {
		return nil, err
	}
	_, _ = s.Repo.InsertMessage(&models.TicketMessage{
		TicketID: id, Sisi: models.SisiSistem,
		Isi: "Tiket ditutup oleh perusahaan.",
	})
	_ = s.Logs.Insert(models.ActivityLog{
		CompanyID: actor.CompanyID, UserID: &actor.UserID, UserName: actor.Name,
		Action: "TICKET_CLOSE", Entity: "tickets", EntityID: fmt.Sprint(id),
		Description: "Menutup tiket pengaduan: " + t.Judul,
	})
	return s.Repo.FindByCompany(actor.CompanyID, id)
}

// ---------- Sisi Master ----------

// DaftarMaster mengembalikan antrean tiket lintas perusahaan.
func (s *TicketService) DaftarMaster(f repository.TiketFilter, halaman, perHalaman int) (*DaftarTiketView, error) {
	if f.Status != "" && !statusTiketSah(f.Status) {
		return nil, ErrValidasi{"status tiket tidak dikenal: " + f.Status}
	}
	if f.Prioritas != "" && !termasuk(PrioritasTiket, f.Prioritas) {
		return nil, ErrValidasi{"prioritas tiket tidak dikenal: " + f.Prioritas}
	}
	daftar, total, err := s.Repo.ListSemua(f, perHalaman, (halaman-1)*perHalaman)
	if err != nil {
		return nil, err
	}
	hitungan, err := s.Repo.HitunganPerStatus(0)
	if err != nil {
		return nil, err
	}
	return &DaftarTiketView{
		Daftar: daftar, Total: total, Halaman: halaman,
		PerHalaman: perHalaman, Hitungan: hitungan,
	}, nil
}

// DetailMaster mengembalikan tiket + utas + konteks perusahaan &
// pembuatnya untuk panel Master.
func (s *TicketService) DetailMaster(id int64) (*DetailTiketView, error) {
	t, err := s.Repo.FindByID(id)
	if err != nil {
		return nil, err
	}
	if t == nil {
		return nil, ErrTidakKetemu{"tiket tidak ditemukan"}
	}
	pesan, err := s.Repo.ListMessages(id)
	if err != nil {
		return nil, err
	}
	v := &DetailTiketView{Tiket: t, Pesan: pesan}
	if s.Saas != nil {
		if comp, err := s.Saas.FindCompany(t.CompanyID); err == nil && comp != nil {
			v.Perusahaan = &models.PerusahaanRingkas{ID: comp.ID, Nama: comp.Nama}
		}
	}
	if s.Users != nil {
		if u, err := s.Users.FindByID(t.DibuatOleh); err == nil && u != nil {
			v.Pembuat = &PembuatView{ID: u.ID, Nama: u.Name, Email: u.Email}
		}
	}
	return v, nil
}

// BalasMaster menambahkan balasan Master ke utas tiket mana pun
// (kecuali yang sudah ditutup → 422).
func (s *TicketService) BalasMaster(masterID int64, id int64, isi string) (*models.TicketMessage, error) {
	isi = strings.TrimSpace(isi)
	if isi == "" {
		return nil, ErrValidasi{"isi balasan wajib diisi"}
	}
	t, err := s.Repo.FindByID(id)
	if err != nil {
		return nil, err
	}
	if t == nil {
		return nil, ErrTidakKetemu{"tiket tidak ditemukan"}
	}
	if t.Status == models.TiketDitutup {
		return nil, ErrValidasi{"tiket sudah ditutup — tidak dapat dibalas lagi"}
	}
	m := &models.TicketMessage{
		TicketID: id, PengirimID: &masterID, Sisi: models.SisiMaster, Isi: isi,
	}
	if _, err := s.Repo.InsertMessage(m); err != nil {
		return nil, err
	}
	_ = s.Repo.Sentuh(id)
	return m, nil
}

// KemajuanInput adalah body PUT /master/tiket/:id/kemajuan —
// kedua field opsional, minimal satu harus dikirim.
type KemajuanInput struct {
	Status  *string `json:"status"`
	Progres *int    `json:"progres"`
}

// Kemajuan menerapkan perubahan status dan/atau progres oleh
// Master. Aturan: status selesai MEMAKSA progres 100; status
// ditutup mengisi ditutup_pada; tiket yang sudah ditutup tidak
// dapat diubah lagi. Setiap perubahan efektif menulis pesan
// sistem ke utas ("Status diubah menjadi Diproses • Progres 50%")
// dan notifikasi dalam aplikasi untuk perusahaan pemilik tiket.
func (s *TicketService) Kemajuan(id int64, in KemajuanInput) (*models.Ticket, error) {
	if in.Status == nil && in.Progres == nil {
		return nil, ErrValidasi{"tidak ada perubahan kemajuan yang dikirim — isi status dan/atau progres"}
	}
	if in.Status != nil && !statusTiketSah(*in.Status) {
		return nil, ErrValidasi{"status tiket tidak dikenal: " + *in.Status}
	}
	if in.Progres != nil && (*in.Progres < 0 || *in.Progres > 100) {
		return nil, ErrValidasi{"progres harus antara 0 sampai 100"}
	}
	t, err := s.Repo.FindByID(id)
	if err != nil {
		return nil, err
	}
	if t == nil {
		return nil, ErrTidakKetemu{"tiket tidak ditemukan"}
	}
	if t.Status == models.TiketDitutup {
		return nil, ErrValidasi{"tiket sudah ditutup — kemajuannya tidak dapat diubah lagi"}
	}
	statusBaru := t.Status
	if in.Status != nil {
		statusBaru = *in.Status
	}
	progresBaru := t.Progres
	if in.Progres != nil {
		progresBaru = *in.Progres
	}
	if statusBaru == models.TiketSelesai {
		progresBaru = 100
	}
	bagian := []string{}
	kolom := map[string]any{}
	if statusBaru != t.Status {
		kolom["status"] = statusBaru
		bagian = append(bagian, "Status diubah menjadi "+LabelStatusTiket[statusBaru])
		if statusBaru == models.TiketDitutup {
			kolom["ditutup_pada"] = time.Now().Format("2006-01-02 15:04:05")
		}
	}
	if progresBaru != t.Progres {
		kolom["progres"] = progresBaru
		bagian = append(bagian, "Progres "+strconv.Itoa(progresBaru)+"%")
	}
	if len(bagian) == 0 {
		// Nilai yang dikirim sama dengan keadaan — tidak ada
		// perubahan efektif: kembalikan keadaan tanpa menulis
		// pesan/notifikasi hampa.
		return t, nil
	}
	if err := s.Repo.UpdateTiket(id, kolom); err != nil {
		return nil, err
	}
	pesanSistem := strings.Join(bagian, " • ")
	_, _ = s.Repo.InsertMessage(&models.TicketMessage{
		TicketID: id, Sisi: models.SisiSistem, Isi: pesanSistem,
	})
	s.beriTahuPerusahaan(t, pesanSistem)
	baru, err := s.Repo.FindByID(id)
	if err != nil {
		return nil, err
	}
	return baru, nil
}

// beriTahuPerusahaan mencatat notifikasi dalam aplikasi untuk
// perusahaan pemilik tiket (ditujukan ke peran Owner perusahaan
// itu) setiap kemajuan berubah. Kegagalannya tidak menggagalkan
// perubahan kemajuan — notifikasi adalah pendamping.
func (s *TicketService) beriTahuPerusahaan(t *models.Ticket, pesanSistem string) {
	if s.Notif == nil {
		return
	}
	_, _ = s.Notif.Insert(&models.Notification{
		CompanyID:     t.CompanyID,
		EventType:     "tiket_pengaduan",
		Title:         "Kemajuan tiket pengaduan",
		Body:          fmt.Sprintf("Tiket #%d %q — %s.", t.ID, t.Judul, pesanSistem),
		RecipientRole: models.RoleOwner,
		Channel:       "internal",
		Status:        "Tercatat",
		RefType:       "tiket",
		RefID:         strconv.FormatInt(t.ID, 10),
	})
}
