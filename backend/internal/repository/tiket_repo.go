package repository

// TicketRepo mengakses tiket pengaduan (SaaS Fase 4, migrasi
// 000010). Berbeda dari repo tenant biasa, repo ini dipakai dari
// DUA sisi: TicketService tenant (selalu tersaring company_id —
// perusahaan lain tidak terlihat sama sekali) dan TicketService
// Master (lintas perusahaan, dijaga RequireMaster di router).

import (
	"errors"
	"strings"
	"time"

	"gorm.io/gorm"

	"inventrack/backend/internal/models"
)

type TicketRepo struct{ DB *gorm.DB }

// capWaktu adalah format cap waktu teks yang dipakai seluruh skema.
func capWaktu(t time.Time) string { return t.Format("2006-01-02 15:04:05") }

// query menyusun query tiket + nama pembuat & perusahaan (JOIN
// sekali jalan — bukan query per baris).
func (r *TicketRepo) query() *gorm.DB {
	return r.DB.Table("tickets").
		Select("tickets.*, pembuat.name AS nama_pembuat, companies.nama AS nama_perusahaan").
		Joins("LEFT JOIN users AS pembuat ON pembuat.id = tickets.dibuat_oleh").
		Joins("LEFT JOIN companies ON companies.id = tickets.company_id")
}

// InsertTicket menyimpan tiket baru (cap waktu diisi bawaan
// database; ditutup_pada diisi belakangan oleh UpdateTiket).
func (r *TicketRepo) InsertTicket(t *models.Ticket) (int64, error) {
	if err := r.DB.Create(t).Error; err != nil {
		return 0, err
	}
	return t.ID, nil
}

// InsertMessage menyimpan satu pesan utas tiket.
func (r *TicketRepo) InsertMessage(m *models.TicketMessage) (int64, error) {
	if err := r.DB.Create(m).Error; err != nil {
		return 0, err
	}
	return m.ID, nil
}

// ListByCompany mengembalikan tiket MILIK SATU perusahaan (saring
// status opsional) + totalnya, terbaru lebih dulu.
func (r *TicketRepo) ListByCompany(companyID int64, status string, limit, offset int) ([]models.Ticket, int, error) {
	q := r.DB.Table("tickets").Where("company_id = ?", companyID)
	if status != "" {
		q = q.Where("status = ?", status)
	}
	var total int64
	if err := q.Count(&total).Error; err != nil {
		return nil, 0, err
	}
	out := []models.Ticket{}
	err := r.query().Where("tickets.company_id = ?", companyID).
		Scopes(func(db *gorm.DB) *gorm.DB {
			if status != "" {
				return db.Where("tickets.status = ?", status)
			}
			return db
		}).
		Order("tickets.id DESC").Limit(limit).Offset(offset).Find(&out).Error
	return out, int(total), err
}

// FindByCompany mencari tiket dari ID di dalam SATU perusahaan —
// tiket perusahaan lain tidak ditemukan (nil), bukan terlarang:
// isolasi tenant ditegakkan sebagai 404.
func (r *TicketRepo) FindByCompany(companyID, id int64) (*models.Ticket, error) {
	var t models.Ticket
	err := r.query().Where("tickets.company_id = ? AND tickets.id = ?", companyID, id).
		Take(&t).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, nil
	}
	return &t, err
}

// FindByID mencari tiket dari ID tanpa saring perusahaan (jalur
// Master — RequireMaster adalah penegaknya).
func (r *TicketRepo) FindByID(id int64) (*models.Ticket, error) {
	var t models.Ticket
	err := r.query().Where("tickets.id = ?", id).Take(&t).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, nil
	}
	return &t, err
}

// TiketFilter adalah saringan daftar tiket Master.
type TiketFilter struct {
	Q         string // judul tiket / nama perusahaan
	Status    string
	Prioritas string
}

// ListSemua mengembalikan tiket lintas perusahaan untuk panel
// Master (saringan status/prioritas/pencarian) + totalnya.
func (r *TicketRepo) ListSemua(f TiketFilter, limit, offset int) ([]models.Ticket, int, error) {
	saring := func(db *gorm.DB) *gorm.DB {
		if f.Status != "" {
			db = db.Where("tickets.status = ?", f.Status)
		}
		if f.Prioritas != "" {
			db = db.Where("tickets.prioritas = ?", f.Prioritas)
		}
		if f.Q != "" {
			aman := strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`).Replace(f.Q)
			suka := "%" + aman + "%"
			db = db.Where("(tickets.judul LIKE ? OR companies.nama LIKE ?)", suka, suka)
		}
		return db
	}
	var total int64
	if err := saring(r.DB.Table("tickets").
		Joins("LEFT JOIN companies ON companies.id = tickets.company_id")).
		Count(&total).Error; err != nil {
		return nil, 0, err
	}
	out := []models.Ticket{}
	err := saring(r.query()).Order("tickets.id DESC").
		Limit(limit).Offset(offset).Find(&out).Error
	return out, int(total), err
}

// HitunganPerStatus menghitung tiket per status. companyID > 0
// membatasi ke satu perusahaan; 0 = seluruh platform (Master).
func (r *TicketRepo) HitunganPerStatus(companyID int64) (map[string]int, error) {
	type baris struct {
		Status string
		N      int
	}
	rows := []baris{}
	q := r.DB.Table("tickets").Select("status, COUNT(*) AS n").Group("status")
	if companyID > 0 {
		q = q.Where("company_id = ?", companyID)
	}
	if err := q.Scan(&rows).Error; err != nil {
		return nil, err
	}
	out := map[string]int{}
	for _, b := range rows {
		out[b.Status] = b.N
	}
	return out, nil
}

// HitunganTerbuka menghitung tiket yang masih menunggu tindak
// lanjut Master (baru + diproses + menunggu) — untuk lencana
// MasterShell & ringkasan dashboard Master.
func (r *TicketRepo) HitunganTerbuka() (int, error) {
	var n int64
	err := r.DB.Table("tickets").
		Where("status IN ?", []string{models.TiketBaru, models.TiketDiproses, models.TiketMenunggu}).
		Count(&n).Error
	return int(n), err
}

// ListMessages mengembalikan seluruh pesan satu tiket kronologis
// (terlama dulu), beserta nama pengirimnya.
func (r *TicketRepo) ListMessages(ticketID int64) ([]models.TicketMessage, error) {
	out := []models.TicketMessage{}
	err := r.DB.Table("ticket_messages").
		Select("ticket_messages.*, users.name AS nama_pengirim").
		Joins("LEFT JOIN users ON users.id = ticket_messages.pengirim_id").
		Where("ticket_messages.ticket_id = ?", ticketID).
		Order("ticket_messages.id").Find(&out).Error
	return out, err
}

// UpdateTiket menerapkan perubahan kolom tiket (status/progres/
// ditutup_pada) dan selalu menyegarkan diperbarui_pada.
func (r *TicketRepo) UpdateTiket(id int64, kolom map[string]any) error {
	kolom["diperbarui_pada"] = capWaktu(time.Now())
	return r.DB.Table("tickets").Where("id = ?", id).Updates(kolom).Error
}

// Sentuh menyegarkan diperbarui_pada (pesan baru masuk ke utas).
func (r *TicketRepo) Sentuh(id int64) error {
	return r.DB.Table("tickets").Where("id = ?", id).
		Update("diperbarui_pada", capWaktu(time.Now())).Error
}
