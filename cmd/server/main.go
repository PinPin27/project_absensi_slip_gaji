package main

import (
	"fmt"
	"log"
	"net/http"
	_ "time/tzdata"

	"project_absensi_slip_gaji/internal/config"
	"project_absensi_slip_gaji/internal/domain"
	appHttp "project_absensi_slip_gaji/internal/http"
	"project_absensi_slip_gaji/internal/repository"
	"project_absensi_slip_gaji/internal/service"
)

func main() {
	cfg := config.Load()

	fmt.Println("=== Sistem Penggajian Konveksi Mitra Jaya ===")
	fmt.Printf("Menghubungkan ke database: %s\n", cfg.DBDSN)

	db, err := repository.NewDB(cfg.DBDSN)
	if err != nil {
		log.Fatalf("Gagal inisialisasi database: %v\nPastikan MySQL XAMPP sudah menyala dan cmd/setup sudah dijalankan.", err)
	}
	defer db.Close()

	fmt.Println("[OK] Terhubung ke database MariaDB/MySQL.")

	// Pastikan jam shift standar (Pagi 07:00:00 - 15:00:00, Siang 15:00:00 - 23:00:00)
	_, _ = db.Exec(`UPDATE shift SET jam_mulai = '07:00:00', jam_selesai = '15:00:00' WHERE nama = 'Pagi' OR id = 1`)
	_, _ = db.Exec(`UPDATE shift SET jam_mulai = '15:00:00', jam_selesai = '23:00:00' WHERE nama = 'Siang' OR id = 2`)

	// Inisialisasi Repositori
	userRepo := repository.NewUserRepository(db)
	dashboardRepo := repository.NewDashboardRepository(db)
	workerRepo := repository.NewWorkerRepository(db)
	settingRepo := repository.NewSettingRepository(db)
	scheduleRepo := repository.NewScheduleRepository(db)
	attendanceRepo := repository.NewAttendanceRepository(db)
	cashRepo := repository.NewCashAdvanceRepository(db)
	periodRepo := repository.NewPeriodRepository(db)
	correctionRepo := repository.NewCorrectionRepository(db)
	reportRepo := repository.NewReportRepository(db)

	// Inisialisasi Layanan
	authService := service.NewAuthService(userRepo)
	workerService := service.NewWorkerService(workerRepo, userRepo, periodRepo)
	settingService := service.NewSettingService(settingRepo, userRepo)
	scheduleService := service.NewScheduleService(scheduleRepo, workerRepo, settingRepo, userRepo, periodRepo)
	attendanceService := service.NewAttendanceService(attendanceRepo, workerRepo, settingRepo, userRepo, periodRepo)
	cashService := service.NewCashAdvanceService(cashRepo, workerRepo, userRepo, periodRepo)
	periodService := service.NewPeriodService(periodRepo, workerRepo, settingRepo, cashRepo, userRepo)
	correctionService := service.NewCorrectionService(correctionRepo, workerRepo, periodRepo, userRepo)
	reportService := service.NewReportService(reportRepo, periodRepo)

	// Inisialisasi Sesi & Tampilan Template
	sm := appHttp.NewSessionManager()
	renderer := appHttp.NewTemplateRenderer("web/templates", sm)
	mw := appHttp.NewMiddleware(sm, renderer)

	// Inisialisasi Handlers
	authHandler := appHttp.NewAuthHandler(authService, sm, renderer)
	dashboardHandler := appHttp.NewDashboardHandler(dashboardRepo, renderer)
	workerHandler := appHttp.NewWorkerHandler(workerService, settingService, scheduleService, sm, renderer)
	settingHandler := appHttp.NewSettingHandler(settingService, sm, renderer)
	scheduleHandler := appHttp.NewScheduleHandler(scheduleService, sm, renderer)
	attendanceHandler := appHttp.NewAttendanceHandler(attendanceService, sm, renderer)
	cashAdvanceHandler := appHttp.NewCashAdvanceHandler(cashService, workerService, sm, renderer)
	periodHandler := appHttp.NewPeriodHandler(periodService, sm, renderer)
	correctionHandler := appHttp.NewCorrectionHandler(correctionService, sm, renderer)
	reportHandler := appHttp.NewReportHandler(reportService, sm, renderer)

	// Routing dengan ServeMux bawaan Go
	mux := http.NewServeMux()

	// File Statis
	fileServer := http.FileServer(http.Dir("web/static"))
	mux.Handle("GET /static/", http.StripPrefix("/static/", fileServer))

	// Halaman Login & Logout
	mux.HandleFunc("GET /login", authHandler.LoginForm)
	mux.HandleFunc("POST /login", authHandler.LoginSubmit)
	mux.HandleFunc("POST /logout", authHandler.Logout)

	// Halaman Utama & Dasbor
	mux.HandleFunc("GET /", func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/" {
			http.NotFound(w, r)
			return
		}
		http.Redirect(w, r, "/dashboard", http.StatusSeeOther)
	})
	mux.HandleFunc("GET /dashboard", mw.RequireAuth(dashboardHandler.Index))

	// Rute Data Pekerja & Riwayat Upah (Hanya ADMIN)
	adminRole := []domain.Peran{domain.PeranAdmin}
	mux.HandleFunc("GET /pekerja", mw.RequireRole(adminRole, workerHandler.Index))
	mux.HandleFunc("GET /pekerja/tambah", mw.RequireRole(adminRole, workerHandler.CreateForm))
	mux.HandleFunc("POST /pekerja/tambah", mw.RequireRole(adminRole, workerHandler.CreateSubmit))
	mux.HandleFunc("GET /pekerja/detail", mw.RequireRole(adminRole, workerHandler.Detail))
	mux.HandleFunc("GET /pekerja/ubah", mw.RequireRole(adminRole, workerHandler.UpdateForm))
	mux.HandleFunc("POST /pekerja/ubah", mw.RequireRole(adminRole, workerHandler.UpdateSubmit))
	mux.HandleFunc("POST /pekerja/upah/tambah", mw.RequireRole(adminRole, workerHandler.AddWageSubmit))

	// Rute Jadwal Shift (Hanya ADMIN)
	mux.HandleFunc("GET /jadwal", mw.RequireRole(adminRole, scheduleHandler.Index))
	mux.HandleFunc("POST /jadwal/simpan", mw.RequireRole(adminRole, scheduleHandler.Save))
	mux.HandleFunc("POST /jadwal/salin", mw.RequireRole(adminRole, scheduleHandler.CopyPreviousWeek))
	mux.HandleFunc("POST /jadwal/ubah-shift", mw.RequireRole(adminRole, scheduleHandler.ChangeShift))

	// Rute Absensi Massal (Hanya ADMIN)
	mux.HandleFunc("GET /absensi", mw.RequireRole(adminRole, attendanceHandler.Index))
	mux.HandleFunc("POST /absensi/simpan", mw.RequireRole(adminRole, attendanceHandler.SaveBatch))
	mux.HandleFunc("POST /absensi/terapkan-status", mw.RequireRole(adminRole, attendanceHandler.ApplySelectedStatus))
	// Rute Kasbon (Hanya ADMIN)
	mux.HandleFunc("GET /kasbon", mw.RequireRole(adminRole, cashAdvanceHandler.Index))
	mux.HandleFunc("GET /kasbon/tambah", mw.RequireRole(adminRole, cashAdvanceHandler.CreateForm))
	mux.HandleFunc("POST /kasbon/tambah", mw.RequireRole(adminRole, cashAdvanceHandler.CreateSubmit))
	mux.HandleFunc("GET /kasbon/detail", mw.RequireRole(adminRole, cashAdvanceHandler.Detail))
	// Rute Periode & Hitung
	bothRoles := []domain.Peran{domain.PeranAdmin, domain.PeranPemilik}
	pemilikRole := []domain.Peran{domain.PeranPemilik}

	mux.HandleFunc("GET /periode", mw.RequireRole(bothRoles, periodHandler.Index))
	mux.HandleFunc("GET /periode/tambah", mw.RequireRole(adminRole, periodHandler.CreateForm))
	mux.HandleFunc("POST /periode/tambah", mw.RequireRole(adminRole, periodHandler.CreateSubmit))
	mux.HandleFunc("GET /periode/pratinjau", mw.RequireRole(bothRoles, periodHandler.Preview))
	mux.HandleFunc("POST /periode/hitung", mw.RequireRole(adminRole, periodHandler.Calculate))
	mux.HandleFunc("POST /periode/ajukan", mw.RequireRole(adminRole, periodHandler.SubmitForClosure))
	mux.HandleFunc("GET /periode/konfirmasi-tutup", mw.RequireRole(pemilikRole, periodHandler.ConfirmClosureForm))
	mux.HandleFunc("POST /periode/setujui-tutup", mw.RequireRole(pemilikRole, periodHandler.ApproveAndCloseSubmit))

	// Rute Koreksi Gaji (Cara A: Manual)
	mux.HandleFunc("GET /koreksi", mw.RequireRole(bothRoles, correctionHandler.Index))
	mux.HandleFunc("GET /koreksi/tambah", mw.RequireRole(adminRole, correctionHandler.CreateForm))
	mux.HandleFunc("POST /koreksi/tambah", mw.RequireRole(adminRole, correctionHandler.CreateSubmit))

	// Rute Slip Gaji (ADMIN dan PEMILIK)
	mux.HandleFunc("GET /slip", mw.RequireRole(bothRoles, reportHandler.SlipIndex))
	mux.HandleFunc("GET /slip/detail", mw.RequireRole(bothRoles, reportHandler.SlipDetail))
	mux.HandleFunc("GET /slip/pdf", mw.RequireRole(bothRoles, reportHandler.SlipPDF))
	mux.HandleFunc("GET /slip/cetak-semua", mw.RequireRole(bothRoles, reportHandler.SlipPrintAll))

	// Rute Rekap Biaya Gaji & Lembur (ADMIN dan PEMILIK)
	mux.HandleFunc("GET /rekap", mw.RequireRole(bothRoles, reportHandler.RekapIndex))
	mux.HandleFunc("GET /rekap/pdf", mw.RequireRole(bothRoles, reportHandler.RekapPDF))

	// Rute Pengaturan Sistem, Shift, Hari Libur (Hanya ADMIN)
	mux.HandleFunc("GET /pengaturan", mw.RequireRole(adminRole, settingHandler.Index))
	mux.HandleFunc("POST /pengaturan/parameter", mw.RequireRole(adminRole, settingHandler.UpdateParameter))
	mux.HandleFunc("POST /pengaturan/shift/ubah", mw.RequireRole(adminRole, settingHandler.UpdateShift))
	mux.HandleFunc("POST /pengaturan/libur/tambah", mw.RequireRole(adminRole, settingHandler.AddHoliday))
	mux.HandleFunc("POST /pengaturan/libur/hapus", mw.RequireRole(adminRole, settingHandler.DeleteHoliday))

	// Rute Audit Log (ADMIN dan PEMILIK)
	mux.HandleFunc("GET /audit", mw.RequireAuth(func(w http.ResponseWriter, r *http.Request) {
		filterAksi := r.URL.Query().Get("aksi")
		logs, err := userRepo.GetAuditLogs(r.Context(), 100, filterAksi)
		if err != nil {
			http.Error(w, "Gagal memuat audit log: "+err.Error(), http.StatusInternalServerError)
			return
		}
		renderer.Render(w, r, "audit.html", map[string]any{
			"Title":      "Audit Log Aktivitas",
			"ActiveMenu": "audit",
			"Logs":       logs,
			"FilterAksi": filterAksi,
		})
	}))

	// Terapkan Global Middleware: Session & CSRF
	handlerWithMiddleware := mw.SessionMiddleware(mw.CSRFMiddleware(mux))

	fmt.Printf("[OK] Server web siap berjalan di http://localhost%s\n", cfg.AppAddr)
	if err := http.ListenAndServe(cfg.AppAddr, handlerWithMiddleware); err != nil {
		log.Fatalf("Server berhenti dengan error: %v", err)
	}
}
