// Package router merangkai route HTTP InvenTrack di atas Gin.
//
// Peta penjagaan route sejak SaaS Fase 1 (di atas RBAC dinamis
// migrasi 000006):
//   - grup /api/v1 terproteksi JWT (middleware.AuthChecked — akun
//     dimuat ulang per request, izin efektif selalu segar dari DB);
//   - grup TENANT (semua modul aplikasi) dijaga TenantOnly (akun
//     Master ditolak 403 berpesan jelas) + SubscriptionGuard
//     (langganan kedaluwarsa/suspend → 402, kecuali jalur allowlist
//     /auth/me, /billing/*, /tiket/*, /platform/*);
//   - grup /master/* dijaga RequireMaster (akun tenant ditolak 403);
//   - SETIAP route tenant dijaga IZIN dari katalog rbac (middleware
//     .RequirePermission), bukan nama peran: Owner dapat membagi
//     ulang izin per peran dari aplikasi tanpa mengubah kode;
//   - endpoint baca per modul dijaga izin menu.<modul> yang sama
//     dengan yang menyaring sidebar frontend — mencabut menu dari
//     peran juga menutup endpoint bacanya;
//   - endpoint referensi formulir (locations/categories/units/vendors
//     /evidence baca) cukup login: dipakai lintas modul oleh pemegang
//     menu apa pun;
//   - cakupan unit tetap ditegakkan di service/repository (wilayah),
//     terpisah dari izin (aksi) — keduanya harus lulus.
package router

import (
	"net/http"

	"github.com/gin-gonic/gin"

	"inventrack/backend/internal/config"
	"inventrack/backend/internal/handler"
	"inventrack/backend/internal/middleware"
	"inventrack/backend/internal/rbac"
)

// New menyusun *gin.Engine utama aplikasi.
func New(cfg config.Config, h *handler.Handler) *gin.Engine {
	gin.SetMode(gin.ReleaseMode)
	e := gin.New()
	e.Use(gin.Logger(), gin.Recovery(), middleware.Keamanan(),
		middleware.BatasUkuranBody(25<<20), middleware.WajibJSON(),
		middleware.CORS(cfg.AllowOrigins))

	e.GET("/api/v1/health", h.Health)
	// Webhook notifikasi Midtrans (SaaS Fase 2): PUBLIK tanpa JWT —
	// keamanannya tanda tangan SHA-512 dengan server key platform
	// yang diverifikasi BillingService. Harus di luar grup
	// terproteksi & di luar SubscriptionGuard.
	e.POST("/api/v1/webhooks/midtrans", h.MidtransWebhook)
	e.POST("/api/v1/auth/login", h.Login)
	// Pendaftaran perusahaan baru (publik): membuat perusahaan +
	// Owner + trial 30 hari, membalas token (auto-login).
	e.POST("/api/v1/auth/register", h.RegisterCompany)
	// Login dengan Google (SaaS Fase 4): PUBLIK — browser
	// dinavigasikan ke start dari halaman login/daftar dan Google
	// mengalihkan kembali ke callback. Selalu membalas 302 ke
	// aplikasi web (tidak pernah JSON).
	e.GET("/api/v1/auth/google/start", h.GoogleStart)
	e.GET("/api/v1/auth/google/callback", h.GoogleCallback)
	// Konfigurasi publik platform (Fase 2, dibuka publik Fase 4):
	// client key Snap, mode & client id Google dibutuhkan SEBELUM
	// login (tombol Google di /login & muat snap.js di halaman
	// langganan pra-sesi) — semua nilainya memang publik menurut
	// desain (server key/secret TIDAK pernah ikut). Boleh publik
	// juga berarti bebas dari SubscriptionGuard.
	e.GET("/api/v1/platform/public-config", h.PublicConfig)
	// Berkas branding GLOBAL publik (2026-10-31): logo & favicon
	// untuk halaman pra-login (masuk/daftar) — perusahaan pengguna
	// belum diketahui sebelum login, jadi yang disajikan hanya
	// lapisan global Master. 404 anggun bila belum diatur.
	e.GET("/api/v1/platform/branding/logo", h.PublicBrandingLogo)
	e.GET("/api/v1/platform/branding/favicon", h.PublicBrandingFavicon)

	// Pemeriksa langganan untuk SubscriptionGuard — nil bila layanan
	// SaaS tidak terpasang (guard nonaktif; pemakaian tes lama).
	var cekLangganan middleware.PemeriksaLangganan
	if h.Saas != nil {
		cekLangganan = func(companyID int64) (string, error) {
			l, _, err := h.Saas.StatusLangganan(companyID)
			if err != nil {
				return "", err
			}
			if l == nil {
				// Perusahaan tidak ditemukan (barisnya hilang):
				// status langganan tidak mungkin sah — kunci
				// (fail-closed), jangan loloskan semua endpoint
				// data. Galat DB sesaat di atas tetap fail-open
				// sesuai desain SubscriptionGuard.
				return "kedaluwarsa", nil
			}
			return l.StatusEfektif, nil
		}
	}

	api := e.Group("/api/v1")
	// AuthChecked: setiap permintaan memeriksa ulang akun ke database —
	// pengguna nonaktif tertolak walau tokennya belum kedaluwarsa, dan
	// perubahan peran/izin langsung berlaku tanpa menunggu login ulang.
	api.Use(middleware.AuthChecked(cfg.JWTSecret, h.UsersRepo.FindByID))
	{
		// Profil: boleh untuk tenant (termasuk yang terkunci — layar
		// kunci membutuhkannya) maupun Master.
		api.GET("/auth/me", h.Me)
		// Layanan mandiri akun (2026-11-02): ganti kata sandi sendiri
		// & ubah nama tampil. Sengaja di grup api (BUKAN grup tenant):
		// sama seperti /auth/me, keduanya tetap dapat dipakai saat
		// langganan kedaluwarsa/disuspend — memulihkan akun tidak
		// boleh ikut terkunci oleh status langganan.
		api.PUT("/auth/sandi", h.GantiSandiSendiri)
		api.PUT("/auth/profil", h.UbahProfilSendiri)

		// ---------- Area Master platform ----------
		masterGrp := api.Group("/master", middleware.RequireMaster())
		masterGrp.GET("/ringkasan", h.MasterSummary)
		// Pengaturan platform terenkripsi (Fase 2): token Midtrans
		// & Google — GET selalu ter-masking, PUT parsial.
		masterGrp.GET("/pengaturan", h.MasterGetPengaturan)
		masterGrp.PUT("/pengaturan", h.MasterPutPengaturan)
		// Branding global Master: unggah/hapus logo & favicon
		// global (nilai teksnya lewat GET/PUT /pengaturan di atas).
		masterGrp.POST("/pengaturan/branding/logo", h.MasterUploadBrandingLogo)
		masterGrp.DELETE("/pengaturan/branding/logo", h.MasterDeleteBrandingLogo)
		masterGrp.POST("/pengaturan/branding/favicon", h.MasterUploadBrandingFavicon)
		masterGrp.DELETE("/pengaturan/branding/favicon", h.MasterDeleteBrandingFavicon)
		// Ganti kata sandi Master (lanjutan SaaS — menutup celah
		// §22.11): verifikasi sandi saat ini di service; sesi tetap
		// hidup sesudahnya.
		masterGrp.PUT("/sandi", h.MasterGantiSandi)
		// Panel Master penuh (Fase 3): monitoring & pengelolaan
		// perusahaan, akun lintas perusahaan, katalog paket, dan
		// pembayaran platform.
		masterGrp.GET("/perusahaan", h.MasterListPerusahaan)
		masterGrp.GET("/perusahaan/:id", h.MasterDetailPerusahaan)
		masterGrp.POST("/perusahaan/:id/suspend", h.MasterSuspendPerusahaan)
		masterGrp.POST("/perusahaan/:id/aktifkan", h.MasterAktifkanPerusahaan)
		masterGrp.POST("/perusahaan/:id/perpanjang", h.MasterPerpanjangPerusahaan)
		// Atur jangka waktu langganan (permintaan Master): tambah/
		// kurangi hari-bulan berpenjaga & tetapkan tanggal berakhir
		// langsung — melengkapi perpanjangan manual di atasnya.
		masterGrp.POST("/perusahaan/:id/langganan/atur", h.MasterAturLanggananPerusahaan)
		masterGrp.GET("/akun", h.MasterListAkun)
		masterGrp.POST("/akun/:id/nonaktifkan", h.MasterNonaktifkanAkun)
		masterGrp.POST("/akun/:id/aktifkan", h.MasterAktifkanAkun)
		masterGrp.GET("/paket", h.MasterListPaket)
		masterGrp.POST("/paket", h.MasterCreatePaket)
		masterGrp.PUT("/paket/:id", h.MasterUpdatePaket)
		masterGrp.DELETE("/paket/:id", h.MasterDeletePaket)
		masterGrp.GET("/pembayaran", h.MasterListPembayaran)
		// Tiket pengaduan (Fase 4): antrean lintas perusahaan,
		// balasan Master, dan pembaruan kemajuan (status/progres).
		masterGrp.GET("/tiket", h.MasterListTiket)
		masterGrp.GET("/tiket/:id", h.MasterDetailTiket)
		masterGrp.POST("/tiket/:id/pesan", h.MasterBalasTiket)
		masterGrp.PUT("/tiket/:id/kemajuan", h.MasterKemajuanTiket)

		// ---------- Area tenant (aplikasi perusahaan) ----------
		tenant := api.Group("", middleware.TenantOnly(),
			middleware.SubscriptionGuard(cekLangganan))
		{
			// Langganan: paket yang dijual (termasuk saat terkunci —
			// prefix /billing/ ada di allowlist guard).
			tenant.GET("/billing/paket", h.ListPlans)
			// Billing (Fase 2): status/riwayat & checkout Snap —
			// khusus pemegang izin billing.kelola (Owner bawaan).
			billing := middleware.RequirePermission("billing.kelola")
			tenant.GET("/billing/status", billing, h.BillingStatus)
			tenant.POST("/billing/checkout", billing, h.BillingCheckout)
			// Tiket pengaduan ke Master (Fase 4): lihat = izin menu
			// tiket, buat = tiket.buat, balas = tiket.balas. Prefix
			// /tiket ada di allowlist SubscriptionGuard — perusahaan
			// kedaluwarsa/disuspend tetap dapat mengadu.
			tenant.GET("/tiket", middleware.RequirePermission(rbac.MenuPerm("tiket")), h.ListTiket)
			tenant.POST("/tiket", middleware.RequirePermission("tiket.buat"), h.CreateTiket)
			tenant.GET("/tiket/:id", middleware.RequirePermission(rbac.MenuPerm("tiket")), h.DetailTiket)
			tenant.POST("/tiket/:id/pesan", middleware.RequirePermission("tiket.balas"), h.BalasTiket)
			tenant.POST("/tiket/:id/tutup", middleware.RequirePermission("tiket.balas"), h.TutupTiket)

			// ---------- Baca per modul (dijaga izin menu modulnya) ----------
			tenant.GET("/dashboard", middleware.RequirePermission(rbac.MenuPerm("dashboard")), h.Dashboard)
			tenant.GET("/items", middleware.RequirePermission(rbac.MenuPerm("inventaris")), h.ListItems)
			tenant.GET("/items/:id", middleware.RequirePermission(rbac.MenuPerm("inventaris")), h.GetItem)
			tenant.GET("/logs", middleware.RequirePermission("logs.view"), h.ListLogs)
			// Berkas branding efektif perusahaan pemanggil
			// (perusahaan → global) — cukup login, seperti
			// referensi lintas modul: semua akun perusahaan
			// melihat branding perusahaannya.
			tenant.GET("/branding/logo", h.GetBrandingLogo)
			tenant.GET("/branding/favicon", h.GetBrandingFavicon)
			// Referensi formulir lintas modul — cukup login.
			tenant.GET("/locations", h.ListLocations)
			tenant.GET("/categories", h.ListCategories)
			tenant.GET("/units", h.ListUnits)
			tenant.GET("/vendors", h.ListVendors)
			tenant.GET("/evidence", h.ListEvidence)
			tenant.GET("/evidence/:id/file", h.DownloadEvidence)

			tenant.GET("/goods-receipts", middleware.RequirePermission(rbac.MenuPerm("gudang")), h.ListReceipts)
			tenant.GET("/stocks", middleware.RequirePermission(rbac.MenuPerm("gudang")), h.ListStocks)
			tenant.GET("/labels/pending", middleware.RequirePermission(rbac.MenuPerm("label")), h.PendingLabels)
			tenant.GET("/items/:id/label", middleware.RequirePermission(rbac.MenuPerm("label")), h.LabelData)
			tenant.GET("/basts", middleware.RequirePermission(rbac.MenuPerm("bast")), h.ListBasts)
			tenant.GET("/basts/:id/print", middleware.RequirePermission(rbac.MenuPerm("bast")), h.PrintBast)
			tenant.GET("/loans", middleware.RequirePermission(rbac.MenuPerm("peminjaman")), h.ListLoans)
			tenant.GET("/loans/:id", middleware.RequirePermission(rbac.MenuPerm("peminjaman")), h.GetLoan)
			tenant.GET("/approvals", middleware.RequirePermission(rbac.MenuPerm("persetujuan")), h.ListApprovals)
			tenant.GET("/approvals/:id", middleware.RequirePermission(rbac.MenuPerm("persetujuan")), h.GetApproval)
			tenant.GET("/mutations", middleware.RequirePermission(rbac.MenuPerm("migrasi")), h.ListMutations)
			tenant.GET("/mutations/:id", middleware.RequirePermission(rbac.MenuPerm("migrasi")), h.GetMutation)
			tenant.GET("/mutations/:id/print", middleware.RequirePermission(rbac.MenuPerm("migrasi")), h.PrintMutationBA)
			tenant.GET("/disposals", middleware.RequirePermission(rbac.MenuPerm("penghapusan")), h.ListDisposals)
			tenant.GET("/disposals/:id/print", middleware.RequirePermission(rbac.MenuPerm("penghapusan")), h.PrintDisposalBA)
			tenant.GET("/maintenance", middleware.RequirePermission(rbac.MenuPerm("perawatan")), h.ListTickets)
			tenant.GET("/maintenance/warranty", middleware.RequirePermission(rbac.MenuPerm("perawatan")), h.WarrantyAlerts)
			tenant.GET("/maintenance/costs", middleware.RequirePermission(rbac.MenuPerm("perawatan")), h.MaintenanceCosts)
			tenant.GET("/opname", middleware.RequirePermission(rbac.MenuPerm("opname")), h.ListOpname)
			tenant.GET("/opname/:id", middleware.RequirePermission(rbac.MenuPerm("opname")), h.GetOpname)
			tenant.GET("/opname/:id/print", middleware.RequirePermission(rbac.MenuPerm("opname")), h.PrintOpnameBA)
			tenant.GET("/reports/kib", middleware.RequirePermission(rbac.MenuPerm("laporan")), h.ReportKIB)
			tenant.GET("/reports/kib/print", middleware.RequirePermission(rbac.MenuPerm("laporan")), h.PrintKIB)
			tenant.GET("/reports/dbr", middleware.RequirePermission(rbac.MenuPerm("laporan")), h.ReportDBR)
			tenant.GET("/reports/dbr/print", middleware.RequirePermission(rbac.MenuPerm("laporan")), h.PrintDBR)
			tenant.GET("/reports/semester", middleware.RequirePermission(rbac.MenuPerm("laporan")), h.ReportSemester)
			tenant.GET("/reports/semester/print", middleware.RequirePermission(rbac.MenuPerm("laporan")), h.PrintSemester)
			tenant.GET("/reports/penyusutan", middleware.RequirePermission(rbac.MenuPerm("laporan")), h.ReportPenyusutan)
			tenant.GET("/reports/penyusutan/print", middleware.RequirePermission(rbac.MenuPerm("laporan")), h.PrintPenyusutan)
			tenant.GET("/notifications", middleware.RequirePermission(rbac.MenuPerm("notifikasi")), h.ListNotifications)
			tenant.GET("/notifications/settings", middleware.RequirePermission(rbac.MenuPerm("notifikasi")), h.ListNotifSettings)
			tenant.GET("/scan", middleware.RequirePermission(rbac.MenuPerm("scan")), h.ScanLookup)
			tenant.GET("/floorplan", middleware.RequirePermission(rbac.MenuPerm("denah")), h.Floorplan)
			tenant.GET("/documents", middleware.RequirePermission(rbac.MenuPerm("dokumen")), h.ListDocuments)
			tenant.GET("/master", middleware.RequirePermission(rbac.MenuPerm("master")), h.MasterOverview)

			// ---------- Tulis inventaris & siklus aset ----------
			tenant.POST("/items", middleware.RequirePermission("items.create"), h.CreateItem)
			tenant.PUT("/items/:id", middleware.RequirePermission("items.update"), h.UpdateItem)
			tenant.POST("/goods-receipts", middleware.RequirePermission("receipts.create"), h.CreateReceipt)
			tenant.POST("/goods-receipts/:id/register", middleware.RequirePermission("receipts.register"), h.RegisterReceipt)
			tenant.POST("/items/:id/label/verify", middleware.RequirePermission("labels.verify"), h.VerifyLabel)
			tenant.POST("/items/:id/label/temp", middleware.RequirePermission("labels.temp"), h.TempLabel)
			tenant.POST("/basts", middleware.RequirePermission("basts.create"), h.CreateBast)
			// Unggah bukti: izin umum ATAU izin khusus opname (Auditor) —
			// pembedaan jenis buktinya ditegakkan EvidenceService.
			tenant.POST("/evidence", middleware.RequireAnyPermission("evidence.upload", "evidence.upload_opname"), h.UploadEvidence)

			// ---------- Peminjaman & persetujuan ----------
			tenant.POST("/loans", middleware.RequirePermission("loans.create"), h.CreateLoan)
			tenant.POST("/loans/:id/checkout", middleware.RequirePermission("loans.checkout"), h.CheckoutLoan)
			tenant.POST("/loans/:id/return", middleware.RequirePermission("loans.return"), h.ReturnLoan)
			tenant.POST("/loans/:id/approve", middleware.RequirePermission("loans.approve"), h.ApproveLoan)
			// Keputusan pengajuan: route menerima pemegang salah satu izin
			// putus; ketepatan jenjangnya (biasa vs akhir) diperiksa mesin
			// persetujuan di service (izinBolehMemutus).
			tenant.POST("/approvals/:id/decide", middleware.RequireAnyPermission("approvals.decide", "approvals.decide_final"), h.DecideApproval)

			// ---------- Mutasi, penghapusan, perawatan ----------
			tenant.POST("/mutations", middleware.RequirePermission("mutations.create"), h.CreateMutation)
			tenant.POST("/mutations/:id/execute", middleware.RequirePermission("mutations.execute"), h.ExecuteMutation)
			tenant.POST("/disposals", middleware.RequirePermission("disposals.create"), h.CreateDisposal)
			tenant.POST("/maintenance", middleware.RequirePermission("maintenance.create"), h.CreateTicket)
			tenant.POST("/maintenance/:id/close", middleware.RequirePermission("maintenance.close"), h.CloseTicket)

			// ---------- Opname (dipimpin pemegang izin opname) ----------
			tenant.POST("/opname", middleware.RequirePermission("opname.create"), h.CreateOpname)
			tenant.POST("/opname/:id/mark", middleware.RequirePermission("opname.mark"), h.MarkOpname)
			tenant.POST("/opname/:id/finalize", middleware.RequirePermission("opname.finalize"), h.FinalizeOpname)

			// ---------- Notifikasi & scan ----------
			tenant.POST("/notifications/:id/read", middleware.RequirePermission(rbac.MenuPerm("notifikasi")), h.ReadNotification)
			tenant.POST("/notifications/check", middleware.RequirePermission(rbac.MenuPerm("notifikasi")), h.CheckNotifications)
			tenant.PUT("/notifications/settings", middleware.RequirePermission("notifications.manage"), h.UpdateNotifSetting)
			tenant.POST("/scan/lapor-rusak", middleware.RequirePermission("scan.report"), h.ScanReport)

			// ---------- Data master tenant (tulis) ----------
			master := middleware.RequirePermission("master.manage")
			tenant.POST("/master/categories", master, h.SaveCategory)
			tenant.PUT("/master/categories/:id", master, h.SaveCategory)
			tenant.DELETE("/master/categories/:id", master, h.DeleteCategory)
			tenant.POST("/master/units", master, h.SaveUnit)
			tenant.PUT("/master/units/:id", master, h.SaveUnit)
			tenant.DELETE("/master/units/:id", master, h.DeleteUnit)
			tenant.POST("/master/vendors", master, h.SaveVendor)
			tenant.PUT("/master/vendors/:id", master, h.SaveVendor)
			tenant.DELETE("/master/vendors/:id", master, h.DeleteVendor)
			tenant.POST("/master/stocks", master, h.SaveStock)
			tenant.PUT("/master/stocks/:id", master, h.SaveStock)
			tenant.DELETE("/master/stocks/:id", master, h.DeleteStock)
			tenant.POST("/master/buildings", master, h.SaveBuilding)
			tenant.PUT("/master/buildings/:id", master, h.SaveBuilding)
			tenant.DELETE("/master/buildings/:id", master, h.DeleteBuilding)
			tenant.POST("/master/floors", master, h.SaveFloor)
			tenant.PUT("/master/floors/:id", master, h.SaveFloor)
			tenant.DELETE("/master/floors/:id", master, h.DeleteFloor)
			tenant.POST("/master/rooms", master, h.SaveRoom)
			tenant.PUT("/master/rooms/:id", master, h.SaveRoom)
			tenant.DELETE("/master/rooms/:id", master, h.DeleteRoom)
			tenant.POST("/master/warehouses", master, h.SaveWarehouse)
			tenant.PUT("/master/warehouses/:id", master, h.SaveWarehouse)
			tenant.DELETE("/master/warehouses/:id", master, h.DeleteWarehouse)
			tenant.POST("/master/zones", master, h.SaveZone)
			tenant.PUT("/master/zones/:id", master, h.SaveZone)
			tenant.DELETE("/master/zones/:id", master, h.DeleteZone)

			// ---------- Pengguna, peran, pengaturan ----------
			users := middleware.RequirePermission("users.manage")
			tenant.GET("/users", users, h.ListUsers)
			tenant.POST("/users", users, h.CreateUser)
			tenant.PUT("/users/:id", users, h.UpdateUser)

			roles := middleware.RequirePermission("roles.manage")
			tenant.GET("/roles", roles, h.ListRoles)
			tenant.POST("/roles", roles, h.CreateRole)
			tenant.PUT("/roles/:nama", roles, h.UpdateRole)
			tenant.PUT("/roles/:nama/permissions", roles, h.UpdateRolePermissions)
			tenant.DELETE("/roles/:nama", roles, h.DeleteRole)

			tenant.GET("/settings", middleware.RequirePermission("settings.view"), h.GetSettings)
			tenant.PUT("/settings", middleware.RequirePermission("settings.update"), h.UpdateSettings)

			// Branding perusahaan: baca = settings.view, ubah &
			// unggah/hapus berkas = settings.update (bawaan: Owner).
			tenant.GET("/pengaturan/branding", middleware.RequirePermission("settings.view"), h.GetBrandingPengaturan)
			tenant.PUT("/pengaturan/branding", middleware.RequirePermission("settings.update"), h.PutBrandingPengaturan)
			tenant.POST("/pengaturan/branding/logo", middleware.RequirePermission("settings.update"), h.UploadBrandingLogo)
			tenant.DELETE("/pengaturan/branding/logo", middleware.RequirePermission("settings.update"), h.DeleteBrandingLogo)
			tenant.POST("/pengaturan/branding/favicon", middleware.RequirePermission("settings.update"), h.UploadBrandingFavicon)
			tenant.DELETE("/pengaturan/branding/favicon", middleware.RequirePermission("settings.update"), h.DeleteBrandingFavicon)
		}
	}

	// 404 JSON untuk jalur tak dikenal (kontrak format respons seragam).
	e.NoRoute(func(c *gin.Context) {
		c.JSON(http.StatusNotFound, gin.H{"error": "route tidak ditemukan"})
	})
	return e
}
