package service

import (
	"context"
	"testing"
	"time"

	"project_absensi_slip_gaji/internal/config"
	"project_absensi_slip_gaji/internal/domain"
	"project_absensi_slip_gaji/internal/repository"
)

func TestCalculateLateness(t *testing.T) {
	shiftPagi := domain.Shift{
		ID:         1,
		Nama:       "Pagi",
		JamMulai:   "07:00:00",
		JamSelesai: "15:00:00",
	}
	tgl := time.Date(2026, 10, 26, 0, 0, 0, 0, time.UTC)

	// Kasus 5a: Masuk 07.15.59 -> 15 menit terlambat (TIDAK terlambat karena batas > 15)
	tm1559 := time.Date(2026, 10, 26, 7, 15, 59, 0, time.UTC)
	mnt1 := CalculateLateness(shiftPagi, tgl, &tm1559)
	if mnt1 != 15 {
		t.Errorf("Menit terlambat pada 07:15:59 harus 15, dapat: %d", mnt1)
	}
	if mnt1 > 15 {
		t.Errorf("07:15:59 seharusnya BELUM terlambat")
	}

	// Kasus 5b: Masuk 07.16.00 -> 16 menit terlambat (TERLAMBAT)
	tm1600 := time.Date(2026, 10, 26, 7, 16, 0, 0, time.UTC)
	mnt2 := CalculateLateness(shiftPagi, tgl, &tm1600)
	if mnt2 != 16 {
		t.Errorf("Menit terlambat pada 07:16:00 harus 16, dapat: %d", mnt2)
	}
	if !(mnt2 > 15) {
		t.Errorf("07:16:00 seharusnya SUDAH terlambat")
	}

	// Datang lebih awal (06.45) -> 0 menit
	tm0645 := time.Date(2026, 10, 26, 6, 45, 0, 0, time.UTC)
	mntEarly := CalculateLateness(shiftPagi, tgl, &tm0645)
	if mntEarly != 0 {
		t.Errorf("Datang lebih awal harus 0 menit terlambat, dapat: %d", mntEarly)
	}
}

func TestCalculateOvertime_ShiftSiang(t *testing.T) {
	// Kasus 6: Shift siang (15.00 - 23.00), keluar 00.10 hari berikutnya -> menit lembur 70
	shiftSiang := domain.Shift{
		ID:         2,
		Nama:       "Siang",
		JamMulai:   "15:00:00",
		JamSelesai: "23:00:00",
	}
	tglShift := time.Date(2026, 10, 26, 0, 0, 0, 0, time.UTC)
	jamKeluar := time.Date(2026, 10, 27, 0, 10, 0, 0, time.UTC) // 00.10 keesokan harinya

	menitLembur := CalculateOvertime(shiftSiang, tglShift, &jamKeluar, domain.StatusHadir)
	if menitLembur != 70 {
		t.Errorf("Menit lembur shift siang keluar 00:10 harus 70 menit, tapi dapat: %d", menitLembur)
	}
}

func TestCheckAttendanceAnomaly(t *testing.T) {
	tMasuk := time.Date(2026, 10, 26, 7, 0, 0, 0, time.UTC)
	tKeluarNormal := time.Date(2026, 10, 26, 15, 0, 0, 0, time.UTC)
	tKeluarJanggal := time.Date(2026, 10, 27, 0, 30, 0, 0, time.UTC) // 17.5 jam

	// Normal
	janggal, _ := CheckAttendanceAnomaly(domain.StatusHadir, &tMasuk, &tKeluarNormal)
	if janggal {
		t.Errorf("Absensi normal tidak boleh ditandai janggal")
	}

	// Jam keluar kosong pada status HADIR
	janggal, _ = CheckAttendanceAnomaly(domain.StatusHadir, &tMasuk, nil)
	if !janggal {
		t.Errorf("HADIR tanpa jam keluar harus ditandai janggal")
	}

	// Durasi > 16 jam
	janggal, _ = CheckAttendanceAnomaly(domain.StatusHadir, &tMasuk, &tKeluarJanggal)
	if !janggal {
		t.Errorf("Durasi > 16 jam harus ditandai janggal")
	}

	// Status selain HADIR (misal SAKIT tanpa jam) tidak boleh janggal
	janggal, _ = CheckAttendanceAnomaly(domain.StatusSakit, nil, nil)
	if janggal {
		t.Errorf("Status SAKIT tanpa jam tidak boleh dianggap data janggal")
	}
}

func TestAttendanceService_Integration(t *testing.T) {
	cfg := config.Load()
	db, err := repository.NewDB(cfg.DBDSN)
	if err != nil {
		t.Skip("Database tidak tersedia:", err)
		return
	}
	defer db.Close()

	userRepo := repository.NewUserRepository(db)
	workerRepo := repository.NewWorkerRepository(db)
	settingRepo := repository.NewSettingRepository(db)
	attendanceRepo := repository.NewAttendanceRepository(db)
	periodRepo := repository.NewPeriodRepository(db)
	attendanceSvc := NewAttendanceService(attendanceRepo, workerRepo, settingRepo, userRepo, periodRepo)
	ctx := context.Background()

	// 1. Tes Lembar Absensi Tanggal 26 Okt 2026 (Hari kerja Senin)
	tglSenin := time.Date(2026, 10, 26, 0, 0, 0, 0, time.UTC)
	sheet, err := attendanceSvc.GetAttendanceSheet(ctx, tglSenin)
	if err != nil {
		t.Fatalf("Gagal mengambil lembar absensi: %v", err)
	}
	if sheet.IsSunday || sheet.IsHoliday {
		t.Errorf("26 Okt 2026 adalah Senin hari kerja")
	}
	if len(sheet.Rows) == 0 {
		t.Fatalf("Lembar absensi harus memuat baris pekerja")
	}

	// Pekerja yang punya jadwal hari itu harus di urutan awal
	if !sheet.Rows[0].HasJadwal {
		t.Errorf("Baris pertama harus pekerja yang memiliki jadwal hari ini")
	}

	// 2. Tes Hari Minggu (1 Nov 2026) -> harus ditolak
	tglMinggu := time.Date(2026, 11, 1, 0, 0, 0, 0, time.UTC)
	err = attendanceSvc.SaveBatchAttendance(ctx, 1, tglMinggu, []AttendanceInputItem{
		{PekerjaID: 1, Status: domain.StatusHadir},
	})
	if err != ErrSundayNotWorkingDay {
		t.Errorf("Penyimpanan absensi hari Minggu harus mengembalikan ErrSundayNotWorkingDay, dapat: %v", err)
	}
}
