package service

// BillingService (SaaS Fase 2): status & riwayat langganan tenant,
// checkout Midtrans Snap, dan pemrosesan webhook notifikasi.
//
// Alur uangnya sengaja dua langkah yang terpisah tegas:
//   1. CHECKOUT hanya MEMBUAT payment (status menunggu) dan meminta
//      token Snap — ia TIDAK PERNAH menganggap pembayaran berhasil.
//   2. WEBHOOK bertanda tangan adalah satu-satunya jalan menuju
//      "lunas": di sanalah subscription berbayar baru diterbitkan
//      dengan masa berakhir MENUMPUK dari langganan berjalan.
// Callback Snap di browser tidak mengubah status apa pun di server.

import (
	"bytes"
	"crypto/rand"
	"crypto/sha512"
	"crypto/subtle"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"math/big"
	"net/http"
	"strconv"
	"strings"
	"time"

	"gorm.io/gorm"

	"inventrack/backend/internal/models"
	"inventrack/backend/internal/repository"
	"inventrack/backend/internal/util"
)

// ErrGateway: gerbang pembayaran eksternal (Midtrans) bermasalah —
// dipetakan handler ke HTTP 502 dengan pesan ramah. Pesan TIDAK
// memuat rincian mentah dari Midtrans maupun kredensial apa pun.
type ErrGateway struct{ Msg string }

func (e *ErrGateway) Error() string { return e.Msg }

// ErrTidakBerhak: konteks pemanggil tidak punya perusahaan (mis.
// akun Master mencoba memakai billing tenant) → 403.
type ErrTidakBerhak struct{ Msg string }

func (e *ErrTidakBerhak) Error() string { return e.Msg }

// BillingService menampung dependensi billing.
type BillingService struct {
	Repo     *repository.SaasRepo
	Saas     *SaasService
	Platform *PlatformSettingsService
	Logs     *repository.LogRepo
	// HTTPClient untuk memanggil Midtrans (timeout terpasang di
	// perakitan; boleh diganti pada pengujian).
	HTTPClient *http.Client
}

// ---------- Status & riwayat ----------

// LanggananStatusView adalah langganan berjalan untuk kartu status
// halaman Langganan: ringkasan efektif + tanggal mulai & paketnya.
type LanggananStatusView struct {
	StatusEfektif string `json:"status_efektif"`
	Jenis         string `json:"jenis,omitempty"`
	Mulai         string `json:"mulai,omitempty"`
	Berakhir      string `json:"berakhir,omitempty"`
	SisaHari      int    `json:"sisa_hari"`
	NamaPaket     string `json:"nama_paket,omitempty"`
	PlanID        *int64 `json:"plan_id,omitempty"`
}

// RiwayatLanggananView: satu baris subscriptions + nama paketnya.
type RiwayatLanggananView struct {
	ID        int64  `json:"id"`
	Jenis     string `json:"jenis"`
	Status    string `json:"status"`
	Mulai     string `json:"mulai"`
	Berakhir  string `json:"berakhir"`
	PlanID    *int64 `json:"plan_id,omitempty"`
	NamaPaket string `json:"nama_paket,omitempty"`
	PaymentID *int64 `json:"payment_id,omitempty"`
}

// RiwayatPembayaranView: satu baris payments untuk tabel riwayat
// (tanpa snap_token/payload — keduanya internal).
type RiwayatPembayaranView struct {
	ID        int64  `json:"id"`
	OrderID   string `json:"order_id"`
	PlanID    *int64 `json:"plan_id,omitempty"`
	NamaPaket string `json:"nama_paket,omitempty"`
	Jumlah    int64  `json:"jumlah"`
	Status    string `json:"status"`
	Dibuat    string `json:"dibuat_pada,omitempty"`
	PaidAt    string `json:"paid_at,omitempty"`
}

// StatusBillingView adalah respons GET /billing/status.
type StatusBillingView struct {
	Langganan         *LanggananStatusView    `json:"langganan"`
	RiwayatLangganan  []RiwayatLanggananView  `json:"riwayat_langganan"`
	RiwayatPembayaran []RiwayatPembayaranView `json:"riwayat_pembayaran"`
}

// Status menyusun status berjalan + riwayat perusahaan SENDIRI
// (company_id selalu dari klaim aktor — tidak ada parameter yang
// bisa menunjuk perusahaan lain).
func (s *BillingService) Status(cl *util.Claims) (*StatusBillingView, error) {
	if cl == nil || cl.CompanyID == 0 {
		return nil, &ErrTidakBerhak{Msg: "billing hanya untuk akun perusahaan"}
	}
	lang, comp, err := s.Saas.StatusLangganan(cl.CompanyID)
	if err != nil {
		return nil, err
	}
	if comp == nil {
		return nil, ErrTidakKetemu{"perusahaan tidak ditemukan"}
	}
	view := &StatusBillingView{
		RiwayatLangganan:  []RiwayatLanggananView{},
		RiwayatPembayaran: []RiwayatPembayaranView{},
	}
	namaPlan := map[int64]string{}
	if plans, err := s.Repo.ListPlans(); err == nil {
		for _, p := range plans {
			namaPlan[p.ID] = p.Nama
		}
	}
	berjalan, err := s.Repo.SubscriptionTerakhir(cl.CompanyID)
	if err != nil {
		return nil, err
	}
	lv := &LanggananStatusView{
		StatusEfektif: lang.StatusEfektif, Jenis: lang.Jenis,
		Berakhir: lang.Berakhir, SisaHari: lang.SisaHari,
	}
	if berjalan != nil {
		lv.Mulai = berjalan.Mulai
		lv.PlanID = berjalan.PlanID
		if berjalan.PlanID != nil {
			lv.NamaPaket = namaPlan[*berjalan.PlanID]
		}
	}
	view.Langganan = lv

	subs, err := s.Repo.ListSubscriptionsByCompany(cl.CompanyID)
	if err != nil {
		return nil, err
	}
	for _, sub := range subs {
		rv := RiwayatLanggananView{
			ID: sub.ID, Jenis: sub.Jenis, Status: sub.Status,
			Mulai: sub.Mulai, Berakhir: sub.Berakhir,
			PlanID: sub.PlanID, PaymentID: sub.PaymentID,
		}
		if sub.PlanID != nil {
			rv.NamaPaket = namaPlan[*sub.PlanID]
		}
		view.RiwayatLangganan = append(view.RiwayatLangganan, rv)
	}
	pays, err := s.Repo.ListPaymentsByCompany(cl.CompanyID)
	if err != nil {
		return nil, err
	}
	for _, p := range pays {
		rv := RiwayatPembayaranView{
			ID: p.ID, OrderID: p.OrderID, PlanID: p.PlanID,
			Jumlah: p.Jumlah, Status: p.Status, Dibuat: p.Dibuat, PaidAt: p.PaidAt,
		}
		if p.PlanID != nil {
			rv.NamaPaket = namaPlan[*p.PlanID]
		}
		view.RiwayatPembayaran = append(view.RiwayatPembayaran, rv)
	}
	return view, nil
}

// ---------- Checkout Snap ----------

// CheckoutResult dibalas ke browser untuk membuka Snap popup.
type CheckoutResult struct {
	OrderID     string `json:"order_id"`
	SnapToken   string `json:"snap_token"`
	RedirectURL string `json:"redirect_url"`
	Jumlah      int64  `json:"jumlah"`
}

const abjadOrder = "ABCDEFGHJKLMNPQRSTUVWXYZ23456789"

// acakOrder membuat 4 karakter acak untuk keunikan order_id.
func acakOrder() string {
	var b strings.Builder
	for i := 0; i < 4; i++ {
		n, err := rand.Int(rand.Reader, big.NewInt(int64(len(abjadOrder))))
		if err != nil {
			b.WriteByte(abjadOrder[time.Now().UnixNano()%int64(len(abjadOrder))])
			continue
		}
		b.WriteByte(abjadOrder[n.Int64()])
	}
	return b.String()
}

// snapBaseURL memilih host Midtrans menurut mode platform.
func snapBaseURL(mode string) string {
	if mode == ModeProduction {
		return "https://app.midtrans.com"
	}
	return "https://app.sandbox.midtrans.com"
}

// Checkout membuat payment + meminta token Snap. Harga yang
// dibayar adalah harga plan SAAT checkout (tersimpan di payment).
func (s *BillingService) Checkout(cl *util.Claims, planID int64) (*CheckoutResult, error) {
	if cl == nil || cl.CompanyID == 0 {
		return nil, &ErrTidakBerhak{Msg: "billing hanya untuk akun perusahaan"}
	}
	plan, err := s.Repo.FindPlan(planID)
	if err != nil {
		return nil, err
	}
	if plan == nil {
		return nil, ErrTidakKetemu{"paket langganan tidak ditemukan"}
	}
	if !plan.Aktif {
		return nil, ErrValidasi{"paket " + plan.Nama + " sedang tidak dijual"}
	}
	plat, err := s.Platform.Ambil()
	if err != nil {
		return nil, err
	}
	if !plat.MidtransTerkonfigurasi() {
		return nil, ErrValidasi{"Pembayaran belum dikonfigurasi oleh pengelola platform."}
	}
	comp, err := s.Repo.FindCompany(cl.CompanyID)
	if err != nil {
		return nil, err
	}
	namaPerusahaan := ""
	if comp != nil {
		namaPerusahaan = comp.Nama
	}

	// Baris payment dibuat DULU (status menunggu): riwayat tetap
	// punya jejak walau panggilan Snap sesudahnya gagal.
	var pay *models.Payment
	for percobaan := 0; percobaan < 3; percobaan++ {
		pay = &models.Payment{
			CompanyID: cl.CompanyID, PlanID: &plan.ID,
			OrderID: fmt.Sprintf("SUB-%d-%d-%s", cl.CompanyID, time.Now().Unix(), acakOrder()),
			Jumlah:  plan.Harga, Status: "menunggu",
		}
		if err := s.Repo.InsertPayment(pay); err == nil {
			break
		} else if percobaan == 2 {
			return nil, err
		}
	}

	if err := s.mintaTokenSnap(plat, pay, plan, cl, namaPerusahaan); err != nil {
		pay.Status = "gagal"
		_ = s.Repo.SimpanPayment(pay)
		return nil, err
	}
	if err := s.Repo.SimpanPayment(pay); err != nil {
		return nil, err
	}
	_ = s.Logs.Insert(models.ActivityLog{
		CompanyID: cl.CompanyID, UserID: &cl.UserID, UserName: cl.Name,
		Action: "CHECKOUT", Entity: "payments", EntityID: pay.OrderID,
		Description: fmt.Sprintf("Memulai pembayaran %s (%s) untuk %s",
			plan.Nama, pay.OrderID, namaPerusahaan),
	})
	return &CheckoutResult{
		OrderID: pay.OrderID, SnapToken: pay.SnapToken,
		RedirectURL: pay.RedirectURL, Jumlah: pay.Jumlah,
	}, nil
}

// mintaTokenSnap memanggil Snap API Midtrans dan mengisi token +
// redirect_url pada payment. Kegagalan apa pun (HTTP bukan 2xx,
// token kosong, timeout) menjadi ErrGateway berpesan ramah.
func (s *BillingService) mintaTokenSnap(plat *NilaiPlatform, pay *models.Payment, plan *models.Plan, cl *util.Claims, namaPerusahaan string) error {
	body := map[string]any{
		"transaction_details": map[string]any{
			"order_id":     pay.OrderID,
			"gross_amount": pay.Jumlah,
		},
		"item_details": []map[string]any{{
			"id":       fmt.Sprintf("PLAN-%d", plan.ID),
			"name":     "Langganan InvenTrack — " + plan.Nama,
			"price":    plan.Harga,
			"quantity": 1,
		}},
		"customer_details": map[string]any{
			"first_name":    cl.Name,
			"email":         cl.Email,
			"custom_field1": namaPerusahaan,
		},
	}
	mentah, err := json.Marshal(body)
	if err != nil {
		return err
	}
	klien := s.HTTPClient
	if klien == nil {
		klien = &http.Client{Timeout: 20 * time.Second}
	}
	req, err := http.NewRequest(http.MethodPost,
		snapBaseURL(plat.MidtransMode)+"/snap/v1/transactions", bytes.NewReader(mentah))
	if err != nil {
		return err
	}
	kredensial := base64.StdEncoding.EncodeToString([]byte(plat.MidtransServerKey + ":"))
	req.Header.Set("Authorization", "Basic "+kredensial)
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json")
	res, err := klien.Do(req)
	if err != nil {
		pay.Payload = `{"sumber":"snap","hasil":"koneksi gagal"}`
		return &ErrGateway{Msg: "Layanan pembayaran belum dapat dihubungi — pembayaran belum berhasil. Silakan coba lagi beberapa saat lagi."}
	}
	defer res.Body.Close()
	balasan, _ := io.ReadAll(io.LimitReader(res.Body, 1<<20))
	if res.StatusCode < 200 || res.StatusCode >= 300 {
		pay.Payload = fmt.Sprintf(`{"sumber":"snap","http":%d}`, res.StatusCode)
		return &ErrGateway{Msg: "Layanan pembayaran menolak permintaan — pembayaran belum berhasil. Silakan coba lagi beberapa saat lagi."}
	}
	var snap struct {
		Token       string `json:"token"`
		RedirectURL string `json:"redirect_url"`
	}
	if err := json.Unmarshal(balasan, &snap); err != nil || snap.Token == "" {
		pay.Payload = `{"sumber":"snap","hasil":"respons tidak dikenal"}`
		return &ErrGateway{Msg: "Layanan pembayaran memberi respons yang tidak dikenal — pembayaran belum berhasil. Silakan coba lagi beberapa saat lagi."}
	}
	pay.SnapToken = snap.Token
	pay.RedirectURL = snap.RedirectURL
	return nil
}

// ---------- Webhook notifikasi ----------

// NotifikasiMidtrans adalah bentuk notifikasi Midtrans yang kita
// pedulikan (field lain disimpan mentah di payload payment).
type NotifikasiMidtrans struct {
	OrderID           string `json:"order_id"`
	StatusCode        string `json:"status_code"`
	GrossAmount       string `json:"gross_amount"`
	SignatureKey      string `json:"signature_key"`
	TransactionStatus string `json:"transaction_status"`
	FraudStatus       string `json:"fraud_status"`
}

// ErrTandaTangan: signature webhook tidak cocok / platform belum
// terkonfigurasi — handler membalas 403.
var ErrTandaTangan = fmt.Errorf("tanda tangan notifikasi tidak sah")

// TandaTanganSah menghitung & membandingkan signature_key resmi
// Midtrans: hex(sha512(order_id + status_code + gross_amount +
// server_key)).
func TandaTanganSah(n NotifikasiMidtrans, serverKey string) bool {
	jumlah := sha512.Sum512([]byte(n.OrderID + n.StatusCode + n.GrossAmount + serverKey))
	harapan := hex.EncodeToString(jumlah[:])
	return subtle.ConstantTimeCompare(
		[]byte(strings.ToLower(n.SignatureKey)), []byte(harapan)) == 1
}

// statusDariNotifikasi memetakan transaction_status Midtrans ke
// status payment kita; "" berarti notifikasi diabaikan.
func statusDariNotifikasi(n NotifikasiMidtrans) string {
	switch n.TransactionStatus {
	case "settlement":
		return "lunas"
	case "capture":
		switch n.FraudStatus {
		case "", "accept":
			return "lunas"
		case "challenge":
			return "menunggu"
		default: // deny
			return "gagal"
		}
	case "pending":
		return "menunggu"
	case "deny", "cancel":
		return "gagal"
	case "expire":
		return "kedaluwarsa"
	}
	return ""
}

// parseWaktuLangganan membaca format tanggal langganan yang
// disimpan ("2006-01-02 15:04:05" lokal).
func parseWaktuLangganan(s string) (time.Time, error) {
	for _, pola := range []string{"2006-01-02 15:04:05", "2006-01-02 15:04", "2006-01-02"} {
		if t, err := time.ParseInLocation(pola, s, time.Local); err == nil {
			return t, nil
		}
	}
	return time.Time{}, fmt.Errorf("format tanggal tidak dikenal: %q", s)
}

// ProsesNotifikasi memproses SATU notifikasi webhook. Membalas:
//   - ErrTandaTangan → 403 (kunci belum diatur / signature salah);
//   - error lain → 500;
//   - nil → 200, termasuk notifikasi sah yang tidak mengubah apa
//     pun (order tak dikenal, status diabaikan, SUDAH lunas —
//     pengiriman ulang webhook tidak memperpanjang dua kali).
func (s *BillingService) ProsesNotifikasi(mentah []byte) error {
	var n NotifikasiMidtrans
	if err := json.Unmarshal(mentah, &n); err != nil {
		return ErrValidasi{"body notifikasi bukan JSON yang sah"}
	}
	plat, err := s.Platform.Ambil()
	if err != nil {
		return err
	}
	if !plat.MidtransTerkonfigurasi() || !TandaTanganSah(n, plat.MidtransServerKey) {
		return ErrTandaTangan
	}
	pay, err := s.Repo.FindPaymentByOrderID(n.OrderID)
	if err != nil {
		return err
	}
	if pay == nil {
		return nil // notifikasi sah untuk order yang tidak kita kenal
	}
	// Jumlah pada notifikasi bertanda tangan sah HARUS sama dengan
	// jumlah payment — ketidaksamaan berarti notifikasi ini bukan
	// untuk transaksi tersebut. gross_amount yang kosong atau tidak
	// ter-parse DITOLAK (notifikasi Midtrans yang sah selalu membawa
	// angka); sebelumnya nilai non-numerik melewati pemeriksaan ini
	// sepenuhnya (temuan ronde review lanjutan).
	f, perr := strconv.ParseFloat(n.GrossAmount, 64)
	if perr != nil || int64(f+0.5) != pay.Jumlah {
		return ErrTandaTangan
	}
	target := statusDariNotifikasi(n)
	if target == "" || pay.Status == "lunas" {
		// Diabaikan / sudah lunas: webhook berulang TIDAK mengubah
		// apa pun (idempoten) — terutama tidak memperpanjang lagi.
		return nil
	}
	now := time.Now()
	if target != "lunas" {
		// Transisi non-lunas HANYA sah dari status "menunggu":
		// notifikasi lama yang tiba terlambat (pengiriman ulang
		// Midtrans) tidak boleh menghidupkan lagi pembayaran yang
		// sudah kedaluwarsa/gagal (temuan ronde review lanjutan).
		// Transisi "lunas" sesudahnya tetap diproses di jalur
		// transaksi di bawah — uang yang benar-benar masuk selalu
		// menang atas status terminal non-lunas.
		if pay.Status != "menunggu" {
			return nil
		}
		pay.Status = target
		pay.Payload = string(mentah)
		return s.Repo.SimpanPayment(pay)
	}

	// Transisi lunas + penerbitan langganan dalam SATU transaksi
	// DB: keduanya berhasil atau keduanya batal.
	return s.Repo.DB.Transaction(func(tx *gorm.DB) error {
		txRepo := &repository.SaasRepo{DB: tx}
		// Baris pembayaran dibaca TERKUNCI (bacaan terkini, bukan
		// snapshot): webhook yang sama yang tiba bersamaan antre
		// di kunci ini, dan yang berikutnya membaca status "lunas"
		// yang sudah ter-commit — pemeriksaan di bawah ini dulu
		// membaca snapshot REPEATABLE READ sehingga 8 webhook
		// paralel untuk satu order menerbitkan 8 langganan
		// (temuan ronde review 2026-10-30).
		segar, err := txRepo.FindPaymentByOrderIDTerkunci(n.OrderID)
		if err != nil {
			return err
		}
		if segar == nil || segar.Status == "lunas" {
			return nil // balapan webhook ganda — yang pertama menang
		}
		// Kunci perusahaan menserialisasi penerbitan langganan
		// dengan settlement order LAIN perusahaan yang sama dan
		// dengan perpanjangan manual Master, agar hitung-tumpuk
		// di bawah membaca periode terakhir yang sudah final.
		if err := txRepo.KunciPerusahaan(segar.CompanyID); err != nil {
			return err
		}
		segar.Status = "lunas"
		segar.PaidAt = now.Format("2006-01-02 15:04:05")
		segar.Payload = string(mentah)
		if err := txRepo.SimpanPayment(segar); err != nil {
			return err
		}
		durasi := 1
		if segar.PlanID != nil {
			if plan, perr := txRepo.FindPlan(*segar.PlanID); perr == nil && plan != nil && plan.DurasiBulan > 0 {
				durasi = plan.DurasiBulan
			}
		}
		// MENUMPUK: periode baru mulai dari berakhirnya langganan
		// berjalan bila ia masih berlaku (trial/aktif), selain itu
		// dari sekarang (langganan sudah lampau → jangan diwarisi
		// tanggal matinya).
		mulai := now
		if berjalan, berr := txRepo.SubscriptionTerakhir(segar.CompanyID); berr == nil && berjalan != nil {
			if akhir, perr := parseWaktuLangganan(berjalan.Berakhir); perr == nil && akhir.After(now) {
				mulai = akhir
			}
		}
		if err := txRepo.TandaiLanggananSelesai(segar.CompanyID); err != nil {
			return err
		}
		sub := &models.Subscription{
			CompanyID: segar.CompanyID, PlanID: segar.PlanID,
			PaymentID: &segar.ID, Jenis: "berbayar", Status: "aktif",
			Mulai:    mulai.Format("2006-01-02 15:04:05"),
			Berakhir: mulai.AddDate(0, durasi, 0).Format("2006-01-02 15:04:05"),
		}
		if err := txRepo.InsertSubscription(sub); err != nil {
			return err
		}
		_ = s.Logs.Insert(models.ActivityLog{
			CompanyID: segar.CompanyID, UserName: "Sistem Pembayaran",
			Action: "PEMBAYARAN_LUNAS", Entity: "payments", EntityID: segar.OrderID,
			Description: fmt.Sprintf("Pembayaran %s lunas — langganan berbayar diterbitkan s.d. %s",
				segar.OrderID, sub.Berakhir),
		})
		return nil
	})
}
