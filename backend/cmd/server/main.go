// Titik masuk backend InvenTrack.
//
// Urutan menyala: baca & validasi config → buka database (GORM) →
// jalankan migrasi berversi (runner gaya golang-migrate; skema dari
// berkas .sql, BUKAN AutoMigrate) → seed data contoh bila diminta
// eksplisit (-seed atau SEED=true; seeder terpisah & idempoten) →
// rakit repository → service → handler → router Gin → dengarkan HTTP.
package main

import (
	"flag"
	"log/slog"
	"net/http"
	"os"
	"time"

	"inventrack/backend/internal/config"
	"inventrack/backend/internal/database"
	"inventrack/backend/internal/handler"
	"inventrack/backend/internal/models"
	"inventrack/backend/internal/repository"
	"inventrack/backend/internal/router"
	"inventrack/backend/internal/service"
	"inventrack/backend/internal/util"
)

func main() {
	seedFlag := flag.Bool("seed", false, "jalankan seeder data contoh setelah migrasi (idempoten)")
	flag.Parse()

	cfg := config.Load()
	if err := cfg.Validate(); err != nil {
		slog.Error("konfigurasi tidak valid", "error", err)
		os.Exit(1)
	}

	gdb, err := database.Open(cfg.DBDriver, cfg.DBDSN)
	if err != nil {
		slog.Error("database", "error", err)
		os.Exit(1)
	}
	sqlDB, err := database.SQLDB(gdb)
	if err != nil {
		slog.Error("database", "error", err)
		os.Exit(1)
	}
	defer sqlDB.Close()

	if err := database.MigrateUp(sqlDB, cfg.DBDriver); err != nil {
		slog.Error("migrasi", "error", err)
		os.Exit(1)
	}
	if ver, dirty, err := database.SchemaVersion(sqlDB); err == nil {
		slog.Info("skema database", "versi", ver, "dirty", dirty, "driver", cfg.DBDriver)
	}
	// SaaS Fase 1: fondasi platform (perusahaan 1, akun Master,
	// paket bawaan, langganan manual tenant 1) — SELALU, idempoten.
	if err := database.SeedPlatform(sqlDB); err != nil {
		slog.Error("seed platform", "error", err)
		os.Exit(1)
	}
	if *seedFlag || cfg.SeedEnabled {
		if err := database.Seed(sqlDB); err != nil {
			slog.Error("seed", "error", err)
			os.Exit(1)
		}
		slog.Info("seeder dijalankan (idempoten — dilewati bila data sudah ada)")
	}

	// Rakit lapisan: repository (GORM) → service → handler (Gin).
	roleRepo := &repository.RoleRepo{DB: gdb}
	userRepo := &repository.UserRepo{DB: gdb, Roles: roleRepo}
	saasRepo := &repository.SaasRepo{DB: gdb}
	// RBAC dinamis per-tenant: lengkapi peran bawaan yang belum ada
	// di tabel roles TIAP perusahaan tanpa menimpa pembagian yang
	// sudah diubah Owner perusahaan itu.
	if companies, err := saasRepo.ListCompanies(); err == nil {
		for _, comp := range companies {
			if err := roleRepo.EnsureDefaultsFor(comp.ID); err != nil {
				slog.Error("gagal memastikan peran bawaan tenant", "error", err, "company_id", comp.ID)
				os.Exit(1)
			}
		}
	} else {
		slog.Error("gagal membaca daftar perusahaan", "error", err)
		os.Exit(1)
	}
	itemRepo := &repository.ItemRepo{DB: gdb}
	logRepo := &repository.LogRepo{DB: gdb}
	evidenceRepo := &repository.EvidenceRepo{DB: gdb}
	grRepo := &repository.GRRepo{DB: gdb}
	bastRepo := &repository.BastRepo{DB: gdb}
	loanRepo := &repository.LoanRepo{DB: gdb}
	// M3 — repo persetujuan generik, mutasi, penghapusan, perawatan, vendor.
	approvalRepo := &repository.ApprovalRepo{DB: gdb}
	mutationRepo := &repository.MutationRepo{DB: gdb}
	disposalRepo := &repository.DisposalRepo{DB: gdb}
	maintenanceRepo := &repository.MaintenanceRepo{DB: gdb}
	vendorRepo := &repository.VendorRepo{DB: gdb}
	// M4 — repo opname, notifikasi, data master lokasi.
	opnameRepo := &repository.OpnameRepo{DB: gdb}
	notifRepo := &repository.NotificationRepo{DB: gdb}
	masterRepo := &repository.MasterRepo{DB: gdb}
	// Paket Dinamis — repo & service pengaturan (dibaca mesin
	// persetujuan, notifikasi, pengingat garansi, dan kop cetak).
	settingRepo := &repository.SettingRepo{DB: gdb}
	settingsSvc := &service.SettingsService{Repo: settingRepo, Logs: logRepo}
	// Cadangan org.nama per tenant = nama perusahaan SENDIRI dari
	// tabel companies (audit statis 2026-11-02): kop dokumen tenant
	// tidak boleh jatuh ke nama perusahaan pertama.
	settingsSvc.NamaPerusahaan = func(companyID int64) string {
		c, err := saasRepo.FindCompany(companyID)
		if err != nil || c == nil {
			return ""
		}
		return c.Nama
	}

	itemSvc := &service.ItemService{Items: itemRepo, Users: userRepo, Logs: logRepo}
	engine := &service.ApprovalEngine{Approvals: approvalRepo, Logs: logRepo, Settings: settingsSvc}
	m3Svc := &service.M3Service{
		Items: itemRepo, Evidence: evidenceRepo, Approvals: approvalRepo,
		Mutations: mutationRepo, Disposals: disposalRepo, Maintenance: maintenanceRepo,
		Vendors: vendorRepo, Loans: loanRepo, Logs: logRepo, ItemSvc: itemSvc, Engine: engine,
		Settings: settingsSvc,
	}
	// M4 — mesin notifikasi (outbox) lebih dulu: mesin persetujuan
	// memakainya sebagai kait pemicu, dan service M4 memakainya untuk
	// laporan rusak & pemicu berkala.
	notifSvc := &service.NotifService{
		Repo: notifRepo, Items: itemRepo, Loans: loanRepo, Opname: opnameRepo,
		Logs: logRepo, Sender: service.OutboxPengirim{}, Settings: settingsSvc,
		GaransiFunc: m3Svc.PengingatGaransi,
		TiketFunc: func(companyID int64) ([]models.MaintenanceTicket, error) {
			return m3Svc.DaftarTiket(companyID, "")
		},
	}
	engine.Notif = notifSvc
	m4Svc := &service.M4Service{
		Items: itemRepo, Users: userRepo, Evidence: evidenceRepo, Opname: opnameRepo,
		GRs: grRepo, Basts: bastRepo, Loans: loanRepo, Mutations: mutationRepo,
		Disposals: disposalRepo, Master: masterRepo, Logs: logRepo,
		ItemSvc: itemSvc, Engine: engine, Notif: notifSvc,
	}
	masterSvc := &service.MasterService{
		Master: masterRepo, Items: itemRepo, Users: userRepo,
		Vendors: vendorRepo, Logs: logRepo, Roles: roleRepo,
	}
	// SaaS Fase 1: layanan platform (pendaftaran, langganan, paket,
	// ringkasan Master) — dipakai handler SaaS, pengaya profil auth,
	// dan SubscriptionGuard di router.
	saasSvc := &service.SaasService{
		Repo: saasRepo, Users: userRepo, Logs: logRepo,
		JWTSecret: cfg.JWTSecret, JWTTTL: cfg.JWTTTLHours,
	}
	// SaaS Fase 2: pengaturan platform terenkripsi (kunci diturunkan
	// sekali dari PLATFORM_SECRET_KEY) + billing Midtrans Snap.
	platformSvc := &service.PlatformSettingsService{
		Repo: saasRepo, Kunci: util.TurunkanKunciPlatform(cfg.PlatformSecretKey),
	}
	billingSvc := &service.BillingService{
		Repo: saasRepo, Saas: saasSvc, Platform: platformSvc, Logs: logRepo,
		HTTPClient: &http.Client{Timeout: 30 * time.Second},
	}
	// SaaS Fase 3: panel Master penuh — monitoring & pengelolaan
	// perusahaan, akun, paket, dan pembayaran lintas perusahaan.
	adminSvc := &service.PlatformAdminService{
		Repo: saasRepo, Saas: saasSvc, Logs: logRepo, Users: userRepo,
	}
	// SaaS Fase 4: tiket pengaduan (sumber hitungan terbuka untuk
	// ringkasan Master dipasang ke SaasService) + Login Google.
	tiketRepo := &repository.TicketRepo{DB: gdb}
	saasSvc.Tiket = tiketRepo
	tiketSvc := &service.TicketService{
		Repo: tiketRepo, Notif: notifRepo, Logs: logRepo,
		Saas: saasRepo, Users: userRepo,
	}
	googleSvc := &service.GoogleService{
		Cfg: cfg, Atur: platformSvc, Users: userRepo,
		Saas: saasSvc, Logs: logRepo,
	}
	// Branding per perusahaan + global (2026-10-31): resolusi tiga
	// lapis (settings tenant → platform_settings → bawaan kode);
	// disematkan ke profil lewat SaasService.PerkayaUser.
	brandingSvc := &service.BrandingService{
		Settings: settingRepo, Platform: platformSvc,
		Logs: logRepo, UploadDir: cfg.UploadDir,
	}
	saasSvc.Branding = brandingSvc
	h := &handler.Handler{
		Auth:         &service.AuthService{Users: userRepo, Logs: logRepo, JWTSecret: cfg.JWTSecret, JWTTTL: cfg.JWTTTLHours, Saas: saasSvc},
		Saas:         saasSvc,
		Platform:     platformSvc,
		Billing:      billingSvc,
		Admin:        adminSvc,
		Google:       googleSvc,
		Tiket:        tiketSvc,
		Branding:     brandingSvc,
		Items:        itemSvc,
		DashboardSvc: &service.DashboardService{Items: itemRepo},
		Logs:         logRepo,
		ItemsRepo:    itemRepo,
		UsersRepo:    userRepo,
		Evidence:     &service.EvidenceService{Evidence: evidenceRepo, Logs: logRepo, UploadDir: cfg.UploadDir},
		Cycle: &service.CycleService{
			Items: itemRepo, Evidence: evidenceRepo, GRs: grRepo,
			Basts: bastRepo, Loans: loanRepo, Logs: logRepo, ItemSvc: itemSvc,
			Engine: engine,
		},
		EvidenceRepo: evidenceRepo,
		UploadDir:    cfg.UploadDir,
		M3:           m3Svc,
		Approvals:    approvalRepo,
		Vendors:      vendorRepo,
		M4:           m4Svc,
		Master:       masterSvc,
		Notif:        notifSvc,
		Settings:     settingsSvc,
		RolesSvc:     &service.RoleService{Roles: roleRepo, Logs: logRepo},
	}

	addr := ":" + cfg.Port
	slog.Info("InvenTrack API berjalan", "alamat", "http://localhost"+addr, "driver_db", cfg.DBDriver)
	if err := router.New(cfg, h).Run(addr); err != nil {
		slog.Error("server", "error", err)
		os.Exit(1)
	}
}
