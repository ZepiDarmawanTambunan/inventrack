// Package router merangkai route HTTP InvenTrack di atas Gin.
//
// Peta penjagaan route sejak RBAC dinamis (migrasi 000006):
//   - grup /api/v1 terproteksi JWT (middleware.AuthChecked — akun
//     dimuat ulang per request, izin efektif selalu segar dari DB);
//   - SETIAP route dijaga IZIN dari katalog rbac (middleware
//     .RequirePermission), bukan lagi nama peran: Super Admin dapat
//     membagi ulang izin per peran dari aplikasi tanpa mengubah kode;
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
	e.POST("/api/v1/auth/login", h.Login)

	api := e.Group("/api/v1")
	// AuthChecked: setiap permintaan memeriksa ulang akun ke database —
	// pengguna nonaktif tertolak walau tokennya belum kedaluwarsa, dan
	// perubahan peran/izin langsung berlaku tanpa menunggu login ulang.
	api.Use(middleware.AuthChecked(cfg.JWTSecret, h.UsersRepo.FindByID))
	{
		api.GET("/auth/me", h.Me)

		// ---------- Baca per modul (dijaga izin menu modulnya) ----------
		api.GET("/dashboard", middleware.RequirePermission(rbac.MenuPerm("dashboard")), h.Dashboard)
		api.GET("/items", middleware.RequirePermission(rbac.MenuPerm("inventaris")), h.ListItems)
		api.GET("/items/:id", middleware.RequirePermission(rbac.MenuPerm("inventaris")), h.GetItem)
		api.GET("/logs", middleware.RequirePermission("logs.view"), h.ListLogs)
		// Referensi formulir lintas modul — cukup login.
		api.GET("/locations", h.ListLocations)
		api.GET("/categories", h.ListCategories)
		api.GET("/units", h.ListUnits)
		api.GET("/vendors", h.ListVendors)
		api.GET("/evidence", h.ListEvidence)
		api.GET("/evidence/:id/file", h.DownloadEvidence)

		api.GET("/goods-receipts", middleware.RequirePermission(rbac.MenuPerm("gudang")), h.ListReceipts)
		api.GET("/stocks", middleware.RequirePermission(rbac.MenuPerm("gudang")), h.ListStocks)
		api.GET("/labels/pending", middleware.RequirePermission(rbac.MenuPerm("label")), h.PendingLabels)
		api.GET("/items/:id/label", middleware.RequirePermission(rbac.MenuPerm("label")), h.LabelData)
		api.GET("/basts", middleware.RequirePermission(rbac.MenuPerm("bast")), h.ListBasts)
		api.GET("/basts/:id/print", middleware.RequirePermission(rbac.MenuPerm("bast")), h.PrintBast)
		api.GET("/loans", middleware.RequirePermission(rbac.MenuPerm("peminjaman")), h.ListLoans)
		api.GET("/loans/:id", middleware.RequirePermission(rbac.MenuPerm("peminjaman")), h.GetLoan)
		api.GET("/approvals", middleware.RequirePermission(rbac.MenuPerm("persetujuan")), h.ListApprovals)
		api.GET("/approvals/:id", middleware.RequirePermission(rbac.MenuPerm("persetujuan")), h.GetApproval)
		api.GET("/mutations", middleware.RequirePermission(rbac.MenuPerm("migrasi")), h.ListMutations)
		api.GET("/mutations/:id", middleware.RequirePermission(rbac.MenuPerm("migrasi")), h.GetMutation)
		api.GET("/mutations/:id/print", middleware.RequirePermission(rbac.MenuPerm("migrasi")), h.PrintMutationBA)
		api.GET("/disposals", middleware.RequirePermission(rbac.MenuPerm("penghapusan")), h.ListDisposals)
		api.GET("/disposals/:id/print", middleware.RequirePermission(rbac.MenuPerm("penghapusan")), h.PrintDisposalBA)
		api.GET("/maintenance", middleware.RequirePermission(rbac.MenuPerm("perawatan")), h.ListTickets)
		api.GET("/maintenance/warranty", middleware.RequirePermission(rbac.MenuPerm("perawatan")), h.WarrantyAlerts)
		api.GET("/maintenance/costs", middleware.RequirePermission(rbac.MenuPerm("perawatan")), h.MaintenanceCosts)
		api.GET("/opname", middleware.RequirePermission(rbac.MenuPerm("opname")), h.ListOpname)
		api.GET("/opname/:id", middleware.RequirePermission(rbac.MenuPerm("opname")), h.GetOpname)
		api.GET("/opname/:id/print", middleware.RequirePermission(rbac.MenuPerm("opname")), h.PrintOpnameBA)
		api.GET("/reports/kib", middleware.RequirePermission(rbac.MenuPerm("laporan")), h.ReportKIB)
		api.GET("/reports/kib/print", middleware.RequirePermission(rbac.MenuPerm("laporan")), h.PrintKIB)
		api.GET("/reports/dbr", middleware.RequirePermission(rbac.MenuPerm("laporan")), h.ReportDBR)
		api.GET("/reports/dbr/print", middleware.RequirePermission(rbac.MenuPerm("laporan")), h.PrintDBR)
		api.GET("/reports/semester", middleware.RequirePermission(rbac.MenuPerm("laporan")), h.ReportSemester)
		api.GET("/reports/semester/print", middleware.RequirePermission(rbac.MenuPerm("laporan")), h.PrintSemester)
		api.GET("/reports/penyusutan", middleware.RequirePermission(rbac.MenuPerm("laporan")), h.ReportPenyusutan)
		api.GET("/reports/penyusutan/print", middleware.RequirePermission(rbac.MenuPerm("laporan")), h.PrintPenyusutan)
		api.GET("/notifications", middleware.RequirePermission(rbac.MenuPerm("notifikasi")), h.ListNotifications)
		api.GET("/notifications/settings", middleware.RequirePermission(rbac.MenuPerm("notifikasi")), h.ListNotifSettings)
		api.GET("/scan", middleware.RequirePermission(rbac.MenuPerm("scan")), h.ScanLookup)
		api.GET("/floorplan", middleware.RequirePermission(rbac.MenuPerm("denah")), h.Floorplan)
		api.GET("/documents", middleware.RequirePermission(rbac.MenuPerm("dokumen")), h.ListDocuments)
		api.GET("/master", middleware.RequirePermission(rbac.MenuPerm("master")), h.MasterOverview)

		// ---------- Tulis inventaris & siklus aset ----------
		api.POST("/items", middleware.RequirePermission("items.create"), h.CreateItem)
		api.PUT("/items/:id", middleware.RequirePermission("items.update"), h.UpdateItem)
		api.POST("/goods-receipts", middleware.RequirePermission("receipts.create"), h.CreateReceipt)
		api.POST("/goods-receipts/:id/register", middleware.RequirePermission("receipts.register"), h.RegisterReceipt)
		api.POST("/items/:id/label/verify", middleware.RequirePermission("labels.verify"), h.VerifyLabel)
		api.POST("/items/:id/label/temp", middleware.RequirePermission("labels.temp"), h.TempLabel)
		api.POST("/basts", middleware.RequirePermission("basts.create"), h.CreateBast)
		// Unggah bukti: izin umum ATAU izin khusus opname (Auditor) —
		// pembedaan jenis buktinya ditegakkan EvidenceService.
		api.POST("/evidence", middleware.RequireAnyPermission("evidence.upload", "evidence.upload_opname"), h.UploadEvidence)

		// ---------- Peminjaman & persetujuan ----------
		api.POST("/loans", middleware.RequirePermission("loans.create"), h.CreateLoan)
		api.POST("/loans/:id/checkout", middleware.RequirePermission("loans.checkout"), h.CheckoutLoan)
		api.POST("/loans/:id/return", middleware.RequirePermission("loans.return"), h.ReturnLoan)
		api.POST("/loans/:id/approve", middleware.RequirePermission("loans.approve"), h.ApproveLoan)
		// Keputusan pengajuan: route menerima pemegang salah satu izin
		// putus; ketepatan jenjangnya (biasa vs akhir) diperiksa mesin
		// persetujuan di service (izinBolehMemutus).
		api.POST("/approvals/:id/decide", middleware.RequireAnyPermission("approvals.decide", "approvals.decide_final"), h.DecideApproval)

		// ---------- Mutasi, penghapusan, perawatan ----------
		api.POST("/mutations", middleware.RequirePermission("mutations.create"), h.CreateMutation)
		api.POST("/mutations/:id/execute", middleware.RequirePermission("mutations.execute"), h.ExecuteMutation)
		api.POST("/disposals", middleware.RequirePermission("disposals.create"), h.CreateDisposal)
		api.POST("/maintenance", middleware.RequirePermission("maintenance.create"), h.CreateTicket)
		api.POST("/maintenance/:id/close", middleware.RequirePermission("maintenance.close"), h.CloseTicket)

		// ---------- Opname (dipimpin pemegang izin opname) ----------
		api.POST("/opname", middleware.RequirePermission("opname.create"), h.CreateOpname)
		api.POST("/opname/:id/mark", middleware.RequirePermission("opname.mark"), h.MarkOpname)
		api.POST("/opname/:id/finalize", middleware.RequirePermission("opname.finalize"), h.FinalizeOpname)

		// ---------- Notifikasi & scan ----------
		api.POST("/notifications/:id/read", middleware.RequirePermission(rbac.MenuPerm("notifikasi")), h.ReadNotification)
		api.POST("/notifications/check", middleware.RequirePermission(rbac.MenuPerm("notifikasi")), h.CheckNotifications)
		api.PUT("/notifications/settings", middleware.RequirePermission("notifications.manage"), h.UpdateNotifSetting)
		api.POST("/scan/lapor-rusak", middleware.RequirePermission("scan.report"), h.ScanReport)

		// ---------- Data master (tulis) ----------
		master := middleware.RequirePermission("master.manage")
		api.POST("/master/categories", master, h.SaveCategory)
		api.PUT("/master/categories/:id", master, h.SaveCategory)
		api.DELETE("/master/categories/:id", master, h.DeleteCategory)
		api.POST("/master/units", master, h.SaveUnit)
		api.PUT("/master/units/:id", master, h.SaveUnit)
		api.DELETE("/master/units/:id", master, h.DeleteUnit)
		api.POST("/master/vendors", master, h.SaveVendor)
		api.PUT("/master/vendors/:id", master, h.SaveVendor)
		api.DELETE("/master/vendors/:id", master, h.DeleteVendor)
		api.POST("/master/stocks", master, h.SaveStock)
		api.PUT("/master/stocks/:id", master, h.SaveStock)
		api.DELETE("/master/stocks/:id", master, h.DeleteStock)
		api.POST("/master/buildings", master, h.SaveBuilding)
		api.PUT("/master/buildings/:id", master, h.SaveBuilding)
		api.DELETE("/master/buildings/:id", master, h.DeleteBuilding)
		api.POST("/master/floors", master, h.SaveFloor)
		api.PUT("/master/floors/:id", master, h.SaveFloor)
		api.DELETE("/master/floors/:id", master, h.DeleteFloor)
		api.POST("/master/rooms", master, h.SaveRoom)
		api.PUT("/master/rooms/:id", master, h.SaveRoom)
		api.DELETE("/master/rooms/:id", master, h.DeleteRoom)
		api.POST("/master/warehouses", master, h.SaveWarehouse)
		api.PUT("/master/warehouses/:id", master, h.SaveWarehouse)
		api.DELETE("/master/warehouses/:id", master, h.DeleteWarehouse)
		api.POST("/master/zones", master, h.SaveZone)
		api.PUT("/master/zones/:id", master, h.SaveZone)
		api.DELETE("/master/zones/:id", master, h.DeleteZone)

		// ---------- Pengguna, peran, pengaturan ----------
		users := middleware.RequirePermission("users.manage")
		api.GET("/users", users, h.ListUsers)
		api.POST("/users", users, h.CreateUser)
		api.PUT("/users/:id", users, h.UpdateUser)

		roles := middleware.RequirePermission("roles.manage")
		api.GET("/roles", roles, h.ListRoles)
		api.POST("/roles", roles, h.CreateRole)
		api.PUT("/roles/:nama", roles, h.UpdateRole)
		api.PUT("/roles/:nama/permissions", roles, h.UpdateRolePermissions)
		api.DELETE("/roles/:nama", roles, h.DeleteRole)

		api.GET("/settings", middleware.RequirePermission("settings.view"), h.GetSettings)
		api.PUT("/settings", middleware.RequirePermission("settings.update"), h.UpdateSettings)
	}

	// 404 JSON untuk jalur tak dikenal (kontrak format respons seragam).
	e.NoRoute(func(c *gin.Context) {
		c.JSON(http.StatusNotFound, gin.H{"error": "route tidak ditemukan"})
	})
	return e
}
