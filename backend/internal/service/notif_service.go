package service

// Mesin notifikasi M4 — OUTBOX, bukan pengirim sungguhan.
//
// Kejujuran desain (juga dinyatakan di PENJELASAN_KODE): user belum
// memberikan kredensial Fonnte (WhatsApp) maupun SMTP (Email), jadi
// aplikasi TIDAK mengirim apa pun keluar. Setiap peristiwa membuat
// baris di tabel notifications lewat antarmuka Pengirim di bawah —
// hari ini implementasinya OutboxPengirim yang hanya MENCATAT:
// kanal internal berstatus "Tercatat", kanal WhatsApp/Email berstatus
// "Menunggu Pengiriman". Bila kredensial tersedia, cukup ganti
// implementasi Pengirim (satu tempat) tanpa menyentuh pemicu.
//
// Pemicu mengikuti prototipe: persetujuan menunggu, peminjaman
// terlambat, stok menipis/habis, garansi mendekati habis, jadwal
// perawatan, jadwal opname, dan laporan rusak dari scan QR. Setiap
// pemicu punya toggle + kanal di notification_settings — toggle mati
// berarti Emit berhenti membuat baris untuk pemicu itu.

import (
	"fmt"
	"time"

	"inventrack/backend/internal/models"
	"inventrack/backend/internal/repository"
	"inventrack/backend/internal/util"
)

// Pengirim adalah antarmuka pengiriman notifikasi. Implementasi hari
// ini (OutboxPengirim) mencatat ke outbox; implementasi masa depan
// (Fonnte/SMTP) mengembalikan status hasil pengiriman sebenarnya.
type Pengirim interface {
	// Kirim "mengirim" satu notifikasi dan mengembalikan status akhir
	// yang dicatat di outbox.
	Kirim(n *models.Notification) string
}

// OutboxPengirim adalah Pengirim yang hanya mencatat (tanpa kredensial
// eksternal): internal langsung "Tercatat"; WhatsApp/Email menunggu di
// outbox sampai pengirim nyata disambungkan.
type OutboxPengirim struct{}

// Kirim menerapkan aturan status outbox di atas.
func (OutboxPengirim) Kirim(n *models.Notification) string {
	if n.Channel == "internal" {
		return "Tercatat"
	}
	return "Menunggu Pengiriman"
}

// Pemicu adalah definisi bawaan satu jenis peristiwa notifikasi:
// label tampilan, kanal bawaan, dan peran penerima bawaannya.
type Pemicu struct {
	EventType string
	Label     string
	Channel   string
	Roles     []string
}

// DaftarPemicu adalah ketujuh pemicu prototipe + laporan rusak.
var DaftarPemicu = []Pemicu{
	{"persetujuan_menunggu", "Persetujuan menunggu ditindaklanjuti", "email",
		[]string{models.RolePimpinan, models.RoleOwner}},
	{"peminjaman_terlambat", "Peminjaman melewati tanggal kembali", "whatsapp",
		[]string{models.RoleAdminInventaris}},
	{"stok_menipis", "Stok habis pakai menipis / habis", "whatsapp",
		[]string{models.RoleAdminInventaris}},
	{"garansi_mendekati_habis", "Garansi aset mendekati habis", "email",
		[]string{models.RoleAdminInventaris}},
	{"jadwal_perawatan", "Jadwal perawatan / servis aset", "internal",
		[]string{models.RoleAdminInventaris}},
	{"jadwal_opname", "Jadwal stock opname", "internal",
		[]string{models.RoleAuditor}},
	{"laporan_rusak", "Laporan barang rusak dari lapangan (scan QR)", "internal",
		[]string{models.RoleAdminInventaris}},
}

// pemicuByType mencari definisi pemicu dari jenis peristiwanya.
func pemicuByType(eventType string) *Pemicu {
	for i := range DaftarPemicu {
		if DaftarPemicu[i].EventType == eventType {
			return &DaftarPemicu[i]
		}
	}
	return nil
}

// NotifService menjalankan mesin notifikasi: pengaturan, Emit, daftar
// untuk pemanggil, dan pemeriksaan pemicu berkala (stok, keterlambatan,
// garansi, jadwal) yang dijalankan saat daftar notifikasi dibaca.
type NotifService struct {
	Repo   *repository.NotificationRepo
	Items  *repository.ItemRepo
	Loans  *repository.LoanRepo
	Opname *repository.OpnameRepo
	Logs   *repository.LogRepo
	Sender Pengirim
	// GaransiFunc memasok daftar peringatan garansi satu tenant
	// (dipinjam dari M3Service.PengingatGaransi agar rumusnya satu
	// sumber).
	GaransiFunc func(companyID int64) ([]models.WarrantyAlert, error)
	// TiketFunc memasok tiket perawatan aktif satu tenant untuk
	// pemicu jadwal.
	TiketFunc func(companyID int64) ([]models.MaintenanceTicket, error)
	// Settings (Paket Dinamis, opsional): isi notifikasi untuk empat
	// pemicu utama dirender dari template pengaturan
	// (notif.template_<pemicu>). Nil / template kosong → rumusan bawaan
	// yang dihitung pemanggil (perilaku sebelum Paket Dinamis).
	Settings *SettingsService
}

// renderIsi merender isi notifikasi satu pemicu dari template
// pengaturan. fallback adalah rumusan bawaan (identik dengan teks
// yang dihasilkan template bawaan) — dipakai bila Settings tidak ada.
func (s *NotifService) renderIsi(companyID int64, eventType string, ctx map[string]string, fallback string) string {
	if s.Settings == nil {
		return fallback
	}
	kunci := KunciTemplateNotif(eventType)
	if kunci == "" {
		return fallback
	}
	tpl := s.Settings.Untuk(companyID).Nilai(kunci)
	if tpl == "" {
		return fallback
	}
	return RenderTemplate(tpl, ctx)
}

// PastikanPengaturan membuat baris pengaturan bawaan TENANT untuk
// pemicu yang belum punya baris — pengaturan sistem, BUKAN data
// contoh, jadi tidak masuk seeder (dan tetap muncul di database
// yang sudah lama berjalan).
func (s *NotifService) PastikanPengaturan(companyID int64) error {
	for _, p := range DaftarPemicu {
		existing, err := s.Repo.FindSetting(companyID, p.EventType)
		if err != nil {
			return err
		}
		if existing == nil {
			if err := s.Repo.UpsertSetting(&models.NotificationSetting{
				CompanyID: companyID,
				EventType: p.EventType, Label: p.Label, Channel: p.Channel, Enabled: true,
			}); err != nil {
				return err
			}
		}
	}
	return nil
}

// DaftarPengaturan mengembalikan toggle pemicu milik tenant
// (membuat baris bawaan lebih dulu bila belum ada).
func (s *NotifService) DaftarPengaturan(companyID int64) ([]models.NotificationSetting, error) {
	if err := s.PastikanPengaturan(companyID); err != nil {
		return nil, err
	}
	return s.Repo.ListSettings(companyID)
}

// UbahPengaturan mengubah kanal & toggle satu pemicu milik tenant.
func (s *NotifService) UbahPengaturan(companyID int64, eventType, channel string, aktif bool) (*models.NotificationSetting, error) {
	p := pemicuByType(eventType)
	if p == nil {
		return nil, ErrValidasi{"jenis peristiwa tidak dikenal: " + eventType}
	}
	if channel != "internal" && channel != "whatsapp" && channel != "email" {
		return nil, ErrValidasi{"kanal harus internal, whatsapp, atau email"}
	}
	if err := s.PastikanPengaturan(companyID); err != nil {
		return nil, err
	}
	set := &models.NotificationSetting{
		CompanyID: companyID,
		EventType: eventType, Label: p.Label, Channel: channel, Enabled: aktif,
	}
	if err := s.Repo.UpsertSetting(set); err != nil {
		return nil, err
	}
	return s.Repo.FindSetting(companyID, eventType)
}

// Emit mencatat satu peristiwa ke outbox: satu baris per peran penerima
// bawaan pemicu. Toggle pemicu yang mati → tidak ada baris yang dibuat.
// Mengembalikan jumlah baris yang dibuat.
func (s *NotifService) Emit(companyID int64, eventType, judul, isi, refType, refID string) (int, error) {
	p := pemicuByType(eventType)
	if p == nil {
		return 0, nil // peristiwa tak dikenal: abaikan dengan aman
	}
	set, err := s.Repo.FindSetting(companyID, eventType)
	if err != nil {
		return 0, err
	}
	channel := p.Channel
	if set != nil {
		if !set.Enabled {
			return 0, nil // toggle mati: pemicu berhenti di sini
		}
		channel = set.Channel
	}
	sender := s.Sender
	if sender == nil {
		sender = OutboxPengirim{}
	}
	dibuat := 0
	for _, role := range p.Roles {
		n := &models.Notification{
			CompanyID: companyID,
			EventType: eventType, Title: judul, Body: isi,
			RecipientRole: role, Channel: channel,
			RefType: refType, RefID: refID,
		}
		n.Status = sender.Kirim(n)
		if _, err := s.Repo.Insert(n); err != nil {
			return dibuat, err
		}
		dibuat++
	}
	return dibuat, nil
}

// EmitPersetujuan adalah kait pemicu "persetujuan menunggu" — dipanggil
// ApprovalEngine setiap pengajuan baru lahir. Kegagalan notifikasi
// TIDAK boleh menggagalkan transaksi utama, jadi error ditelan di sini
// (outbox adalah catatan pendamping, bukan gerbang).
func (s *NotifService) EmitPersetujuan(a *models.Approval) {
	if s == nil {
		return
	}
	isi := s.renderIsi(a.CompanyID, "persetujuan_menunggu", map[string]string{
		"judul": a.Title, "nomor": a.ApprovalNo, "pemohon": a.Applicant,
		"jenjang": fmt.Sprint(a.Stage), "total": fmt.Sprint(a.StagesTotal),
		"barang": a.Title, "kode": a.ApprovalNo,
		"jumlah": fmt.Sprint(a.TotalValue),
	}, fmt.Sprintf("%s (%s) diajukan %s — menunggu keputusan jenjang %d dari %d.",
		a.Title, a.ApprovalNo, a.Applicant, a.Stage, a.StagesTotal))
	_, _ = s.Emit(a.CompanyID, "persetujuan_menunggu",
		"Pengajuan "+a.Kind+" menunggu persetujuan", isi,
		"approvals", a.ApprovalNo)
}

// DaftarUntuk memuat notifikasi milik pemanggil: pemegang izin
// roles.manage melihat semua notifikasi TENANT-nya; peran lain
// hanya yang ditujukan ke perannya / dirinya. Sebelum memuat,
// pemicu berkala tenant itu diperiksa (PeriksaPemicu).
func (s *NotifService) DaftarUntuk(actor *util.Claims, limit int) ([]models.Notification, error) {
	_ = s.PeriksaPemicu(actor.CompanyID)
	// "Lihat semua notifikasi" kini sifat izin roles.manage
	// (bawaan hanya Owner) — bukan lagi nama peran.
	all := actorHas(actor, "roles.manage")
	return s.Repo.ListFor(actor.CompanyID, actor.Role, actor.UserID, all, limit)
}

// TandaiDibaca menandai satu notifikasi sebagai dibaca.
func (s *NotifService) TandaiDibaca(actor *util.Claims, id int64) error {
	ada, err := s.Repo.MarkRead(actor.CompanyID, id, time.Now().Format("2006-01-02 15:04"))
	if err != nil {
		return err
	}
	if !ada {
		return ErrTidakKetemu{"notifikasi tidak ditemukan"}
	}
	return nil
}

// PeriksaPemicu menjalankan pemicu berkala yang dapat diturunkan dari
// keadaan data saat ini: stok di bawah minimum, peminjaman terlambat,
// garansi mendekati habis, tiket perawatan terjadwal dekat, dan sesi
// opname Draf. Setiap (peristiwa, rujukan) hanya dibuat SEKALI sehari
// (ExistsToday) agar daftar tidak dibanjiri duplikat.
func (s *NotifService) PeriksaPemicu(companyID int64) error {
	today := time.Now().Format("2006-01-02")
	emitBaru := func(eventType, judul, isi, refType, refID string) {
		exists, err := s.Repo.ExistsToday(companyID, eventType, refType, refID, today)
		if err == nil && !exists {
			_, _ = s.Emit(companyID, eventType, judul, isi, refType, refID)
		}
	}

	// Stok menipis / habis.
	if stocks, err := s.Items.ListStocks(companyID); err == nil {
		for _, st := range stocks {
			if st.Qty < st.MinQty {
				isi := s.renderIsi(companyID, "stok_menipis", map[string]string{
					"barang": st.Name, "kode": st.Code, "jumlah": fmt.Sprint(st.Qty),
					"unit": st.Unit, "satuan": st.Unit, "minimum": fmt.Sprint(st.MinQty),
					"tanggal": today,
				}, fmt.Sprintf("Stok %s (%s) tersisa %d %s, di bawah minimum %d — perlu pengadaan.", st.Name, st.Code, st.Qty, st.Unit, st.MinQty))
				emitBaru("stok_menipis", "Stok menipis — "+st.Name, isi, "stocks", st.Code)
			}
		}
	}
	// Peminjaman terlambat (masih Dipinjam & lewat tanggal kembali).
	if loans, err := s.Loans.List(companyID); err == nil {
		for _, l := range loans {
			if l.Status == "Dipinjam" && l.DueDate != "" && l.DueDate < today {
				isi := s.renderIsi(companyID, "peminjaman_terlambat", map[string]string{
					"kode": l.LoanNo, "nomor": l.LoanNo, "barang": l.ItemCode,
					"peminjam": l.Borrower, "tanggal": l.DueDate,
					"unit": l.BorrowerUnit,
				}, fmt.Sprintf("Peminjaman %s (%s oleh %s) seharusnya kembali %s dan belum dikembalikan.", l.LoanNo, l.ItemCode, l.Borrower, l.DueDate))
				emitBaru("peminjaman_terlambat", "Peminjaman terlambat — "+l.ItemCode, isi, "loans", l.LoanNo)
			}
		}
	}
	// Garansi mendekati habis / habis.
	if s.GaransiFunc != nil {
		if alerts, err := s.GaransiFunc(companyID); err == nil {
			for _, g := range alerts {
				isi := s.renderIsi(companyID, "garansi_mendekati_habis", map[string]string{
					"kode": g.ItemCode, "barang": g.ItemName, "tanggal": g.Until,
					"kelompok": g.Bucket, "sisa": fmt.Sprint(g.DaysLeft),
					"jumlah": fmt.Sprint(g.DaysLeft),
				}, fmt.Sprintf("Garansi %s (%s) berakhir %s — kelompok %s (sisa %d hari).", g.ItemCode, g.ItemName, g.Until, g.Bucket, g.DaysLeft))
				emitBaru("garansi_mendekati_habis", "Garansi mendekati habis — "+g.ItemCode, isi, "items", g.ItemCode)
			}
		}
	}
	// Jadwal perawatan: tiket aktif yang jadwalnya ≤ 3 hari lagi / lewat.
	if s.TiketFunc != nil {
		if tickets, err := s.TiketFunc(companyID); err == nil {
			batas := time.Now().AddDate(0, 0, 3).Format("2006-01-02")
			for _, t := range tickets {
				if t.Status == "Dalam Perbaikan" && t.ScheduleDate != "" && t.ScheduleDate <= batas {
					emitBaru("jadwal_perawatan",
						"Jadwal perawatan — "+t.ItemCode,
						fmt.Sprintf("Tiket %s untuk %s terjadwal %s (vendor: %s).", t.TicketNo, t.ItemCode, t.ScheduleDate, t.VendorName),
						"maintenance", t.TicketNo)
				}
			}
		}
	}
	// Jadwal opname: sesi yang masih Draf (belum difinalisasi).
	if sessions, err := s.Opname.List(companyID, "Draf"); err == nil {
		for _, sn := range sessions {
			emitBaru("jadwal_opname",
				"Stock opname belum selesai — "+sn.OpnameNo,
				fmt.Sprintf("Sesi opname %s (%s, tanggal %s, pemimpin %s) masih berstatus Draf dan dapat dilanjutkan petugas mana pun.", sn.OpnameNo, sn.Title, sn.AuditDate, sn.LeaderName),
				"opname", sn.OpnameNo)
		}
	}
	return nil
}
