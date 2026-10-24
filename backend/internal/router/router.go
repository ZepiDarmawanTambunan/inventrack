// Package router merangkai route HTTP InvenTrack di atas Gin.
//
// Peta penjagaan route (kontrak sama seperti era stdlib — refaktor M2
// hanya mengganti mesinnya, bukan perilakunya):
//   - grup /api/v1 terproteksi JWT (middleware.Auth) kecuali login & health;
//   - Auditor read-only di semua route (middleware.WriteGuard);
//   - tulis inventaris & transaksi siklus aset hanya Super Admin, Admin
//     Inventaris, Admin Unit — Pegawai & Pimpinan tidak mencatat;
//   - pengajuan peminjaman boleh Pegawai; persetujuan hanya Pimpinan /
//     Super Admin (fondasi M3).
package router

import (
	"net/http"

	"github.com/gin-gonic/gin"

	"inventrack/backend/internal/config"
	"inventrack/backend/internal/handler"
	"inventrack/backend/internal/middleware"
	"inventrack/backend/internal/models"
)

// New menyusun *gin.Engine utama aplikasi.
func New(cfg config.Config, h *handler.Handler) *gin.Engine {
	gin.SetMode(gin.ReleaseMode)
	e := gin.New()
	e.Use(gin.Logger(), gin.Recovery(), middleware.CORS(cfg.AllowOrigins))

	e.GET("/api/v1/health", h.Health)
	e.POST("/api/v1/auth/login", h.Login)

	api := e.Group("/api/v1")
	// AuthChecked: setiap permintaan memeriksa ulang akun ke database —
	// pengguna nonaktif tertolak walau tokennya belum kedaluwarsa, dan
	// perubahan peran/unit langsung berlaku tanpa menunggu login ulang.
	api.Use(middleware.AuthChecked(cfg.JWTSecret, h.UsersRepo.FindByID), middleware.WriteGuard())
	{
		api.GET("/auth/me", h.Me)
		api.GET("/dashboard", h.Dashboard)
		api.GET("/items", h.ListItems)
		api.GET("/items/:id", h.GetItem)
		api.GET("/logs", h.ListLogs)
		api.GET("/locations", h.ListLocations)
		api.GET("/categories", h.ListCategories)
		api.GET("/units", h.ListUnits)

		// M2 — baca umum untuk semua peran login.
		api.GET("/evidence", h.ListEvidence)
		api.GET("/evidence/:id/file", h.DownloadEvidence)
		api.GET("/goods-receipts", h.ListReceipts)
		api.GET("/stocks", h.ListStocks)
		api.GET("/labels/pending", h.PendingLabels)
		api.GET("/items/:id/label", h.LabelData)
		api.GET("/basts", h.ListBasts)
		api.GET("/basts/:id/print", h.PrintBast)
		api.GET("/loans", h.ListLoans)
		api.GET("/loans/:id", h.GetLoan)

		// M3 — baca umum untuk semua peran login.
		api.GET("/approvals", h.ListApprovals)
		api.GET("/approvals/:id", h.GetApproval)
		api.GET("/mutations", h.ListMutations)
		api.GET("/mutations/:id", h.GetMutation)
		api.GET("/mutations/:id/print", h.PrintMutationBA)
		api.GET("/disposals", h.ListDisposals)
		api.GET("/disposals/:id/print", h.PrintDisposalBA)
		api.GET("/vendors", h.ListVendors)
		api.GET("/maintenance", h.ListTickets)
		api.GET("/maintenance/warranty", h.WarrantyAlerts)
		api.GET("/maintenance/costs", h.MaintenanceCosts)

		// M2 — tulis oleh peran pencatat.
		w := api.Group("")
		w.Use(middleware.RequireRoles(
			models.RoleSuperAdmin, models.RoleAdminInventaris, models.RoleAdminUnit))
		w.POST("/items", h.CreateItem)
		w.PUT("/items/:id", h.UpdateItem)
		w.POST("/goods-receipts", h.CreateReceipt)
		w.POST("/goods-receipts/:id/register", h.RegisterReceipt)
		w.POST("/items/:id/label/verify", h.VerifyLabel)
		w.POST("/items/:id/label/temp", h.TempLabel)
		w.POST("/basts", h.CreateBast)
		w.POST("/loans/:id/checkout", h.CheckoutLoan)
		w.POST("/loans/:id/return", h.ReturnLoan)
		// M3 — tulis modul persetujuan/mutasi/penghapusan/perawatan.
		w.POST("/mutations", h.CreateMutation)
		w.POST("/mutations/:id/execute", h.ExecuteMutation)
		w.POST("/disposals", h.CreateDisposal)
		w.POST("/maintenance", h.CreateTicket)
		w.POST("/maintenance/:id/close", h.CloseTicket)

		// Unggah bukti: peran pencatat + Auditor KHUSUS bukti opname
		// (WriteGuard mempersempit Auditor ke ref_tipe=opname saja).
		evidenceRoles := middleware.RequireRoles(
			models.RoleSuperAdmin, models.RoleAdminInventaris, models.RoleAdminUnit, models.RoleAuditor)
		api.POST("/evidence", evidenceRoles, h.UploadEvidence)

		// Pengajuan peminjaman: Pegawai boleh mengajukan.
		loanRoles := middleware.RequireRoles(
			models.RoleSuperAdmin, models.RoleAdminInventaris, models.RoleAdminUnit, models.RolePegawai)
		api.POST("/loans", loanRoles, h.CreateLoan)

		// Persetujuan: Pimpinan / Super Admin — sejak M3 berjalan lewat
		// mesin jenjang generik + pemisahan tugas di service.
		approveRoles := middleware.RequireRoles(models.RoleSuperAdmin, models.RolePimpinan)
		api.POST("/loans/:id/approve", approveRoles, h.ApproveLoan)
		api.POST("/approvals/:id/decide", approveRoles, h.DecideApproval)

		// M4 — baca umum untuk semua peran login.
		api.GET("/opname", h.ListOpname)
		api.GET("/opname/:id", h.GetOpname)
		api.GET("/opname/:id/print", h.PrintOpnameBA)
		api.GET("/reports/kib", h.ReportKIB)
		api.GET("/reports/kib/print", h.PrintKIB)
		api.GET("/reports/dbr", h.ReportDBR)
		api.GET("/reports/dbr/print", h.PrintDBR)
		api.GET("/reports/semester", h.ReportSemester)
		api.GET("/reports/semester/print", h.PrintSemester)
		api.GET("/reports/penyusutan", h.ReportPenyusutan)
		api.GET("/reports/penyusutan/print", h.PrintPenyusutan)
		api.GET("/notifications", h.ListNotifications)
		api.GET("/notifications/settings", h.ListNotifSettings)
		api.GET("/scan", h.ScanLookup)
		api.GET("/floorplan", h.Floorplan)
		api.GET("/documents", h.ListDocuments)
		api.GET("/master", h.MasterOverview)

		// M4 — opname DIPIMPIN Auditor: inilah satu-satunya modul tulis
		// yang dibuka untuk Auditor (WriteGuard mengecualikan /opname).
		opnameRoles := middleware.RequireRoles(
			models.RoleSuperAdmin, models.RoleAdminInventaris, models.RoleAdminUnit, models.RoleAuditor)
		api.POST("/opname", opnameRoles, h.CreateOpname)
		api.POST("/opname/:id/mark", opnameRoles, h.MarkOpname)
		api.POST("/opname/:id/finalize", opnameRoles, h.FinalizeOpname)

		// M4 — notifikasi: tandai dibaca & periksa pemicu (semua peran);
		// ubah pengaturan hanya pengelola (Super Admin / Admin Inventaris).
		api.POST("/notifications/:id/read", h.ReadNotification)
		api.POST("/notifications/check", h.CheckNotifications)
		settingRoles := middleware.RequireRoles(models.RoleSuperAdmin, models.RoleAdminInventaris)
		api.PUT("/notifications/settings", settingRoles, h.UpdateNotifSetting)

		// M4 — lapor rusak dari lapangan lewat scan QR (bukan Auditor).
		reportRoles := middleware.RequireRoles(
			models.RoleSuperAdmin, models.RoleAdminInventaris, models.RoleAdminUnit, models.RolePegawai)
		api.POST("/scan/lapor-rusak", reportRoles, h.ScanReport)

		// M4 — data master: tulis hanya Super Admin & Admin Inventaris;
		// hapus berpengaman ditegakkan di service.
		masterRoles := middleware.RequireRoles(models.RoleSuperAdmin, models.RoleAdminInventaris)
		api.POST("/master/categories", masterRoles, h.SaveCategory)
		api.PUT("/master/categories/:id", masterRoles, h.SaveCategory)
		api.DELETE("/master/categories/:id", masterRoles, h.DeleteCategory)
		api.POST("/master/units", masterRoles, h.SaveUnit)
		api.PUT("/master/units/:id", masterRoles, h.SaveUnit)
		api.DELETE("/master/units/:id", masterRoles, h.DeleteUnit)
		api.POST("/master/vendors", masterRoles, h.SaveVendor)
		api.PUT("/master/vendors/:id", masterRoles, h.SaveVendor)
		api.DELETE("/master/vendors/:id", masterRoles, h.DeleteVendor)
		api.POST("/master/stocks", masterRoles, h.SaveStock)
		api.PUT("/master/stocks/:id", masterRoles, h.SaveStock)
		api.DELETE("/master/stocks/:id", masterRoles, h.DeleteStock)
		api.POST("/master/buildings", masterRoles, h.SaveBuilding)
		api.PUT("/master/buildings/:id", masterRoles, h.SaveBuilding)
		api.DELETE("/master/buildings/:id", masterRoles, h.DeleteBuilding)
		api.POST("/master/floors", masterRoles, h.SaveFloor)
		api.PUT("/master/floors/:id", masterRoles, h.SaveFloor)
		api.DELETE("/master/floors/:id", masterRoles, h.DeleteFloor)
		api.POST("/master/rooms", masterRoles, h.SaveRoom)
		api.PUT("/master/rooms/:id", masterRoles, h.SaveRoom)
		api.DELETE("/master/rooms/:id", masterRoles, h.DeleteRoom)
		api.POST("/master/warehouses", masterRoles, h.SaveWarehouse)
		api.PUT("/master/warehouses/:id", masterRoles, h.SaveWarehouse)
		api.DELETE("/master/warehouses/:id", masterRoles, h.DeleteWarehouse)
		api.POST("/master/zones", masterRoles, h.SaveZone)
		api.PUT("/master/zones/:id", masterRoles, h.SaveZone)
		api.DELETE("/master/zones/:id", masterRoles, h.DeleteZone)

		// M4 — manajemen pengguna: HANYA Super Admin.
		saRoles := middleware.RequireRoles(models.RoleSuperAdmin)
		api.GET("/users", saRoles, h.ListUsers)
		api.POST("/users", saRoles, h.CreateUser)
		api.PUT("/users/:id", saRoles, h.UpdateUser)

		// Paket Dinamis — pengaturan: dibaca peran pengelola
		// (Super Admin, Admin Inventaris, Pimpinan); diubah HANYA
		// Super Admin. Validasi nilai & pencatatan perubahan di
		// SettingsService.
		settingReadRoles := middleware.RequireRoles(
			models.RoleSuperAdmin, models.RoleAdminInventaris, models.RolePimpinan)
		api.GET("/settings", settingReadRoles, h.GetSettings)
		api.PUT("/settings", saRoles, h.UpdateSettings)
	}

	// 404 JSON untuk jalur tak dikenal (kontrak format respons seragam).
	e.NoRoute(func(c *gin.Context) {
		c.JSON(http.StatusNotFound, gin.H{"error": "route tidak ditemukan"})
	})
	return e
}
