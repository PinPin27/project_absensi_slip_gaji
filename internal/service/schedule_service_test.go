package service

import (
	"context"
	"testing"
	"time"

	"project_absensi_slip_gaji/internal/config"
	"project_absensi_slip_gaji/internal/domain"
	"project_absensi_slip_gaji/internal/repository"
)

func TestGetMondayOfWeek(t *testing.T) {
	tests := []struct {
		name     string
		input    time.Time
		expected string // YYYY-MM-DD (Senin)
	}{
		{
			name:     "Hari Senin tetap Senin",
			input:    time.Date(2026, 10, 26, 14, 0, 0, 0, time.UTC), // Senin
			expected: "2026-10-26",
		},
		{
			name:     "Hari Rabu mundur ke Senin",
			input:    time.Date(2026, 10, 28, 9, 30, 0, 0, time.UTC), // Rabu
			expected: "2026-10-26",
		},
		{
			name:     "Hari Sabtu mundur ke Senin",
			input:    time.Date(2026, 10, 31, 23, 0, 0, 0, time.UTC), // Sabtu
			expected: "2026-10-26",
		},
		{
			name:     "Hari Minggu mundur ke Senin minggu itu",
			input:    time.Date(2026, 11, 1, 10, 0, 0, 0, time.UTC), // Minggu
			expected: "2026-10-26",
		},
		{
			name:     "Hari Senin minggu baru",
			input:    time.Date(2026, 11, 2, 8, 0, 0, 0, time.UTC), // Senin
			expected: "2026-11-02",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := GetMondayOfWeek(tt.input)
			gotStr := got.Format("2006-01-02")
			if gotStr != tt.expected {
				t.Errorf("GetMondayOfWeek(%v) = %s; ingin %s", tt.input, gotStr, tt.expected)
			}
		})
	}
}

func TestScheduleService_Integration(t *testing.T) {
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
	scheduleRepo := repository.NewScheduleRepository(db)
	periodRepo := repository.NewPeriodRepository(db)
	schedSvc := NewScheduleService(scheduleRepo, workerRepo, settingRepo, userRepo, periodRepo)
	ctx := context.Background()

	// 1. Ambil matriks jadwal minggu 26-31 Okt 2026
	refMonday := time.Date(2026, 10, 26, 0, 0, 0, 0, time.UTC)
	matrix, err := schedSvc.GetWeeklySchedule(ctx, refMonday)
	if err != nil {
		t.Fatalf("Gagal mengambil matriks jadwal: %v", err)
	}

	if len(matrix.HariList) != 6 {
		t.Errorf("Jumlah hari kerja harus 6 (Senin-Sabtu), dapat: %d", len(matrix.HariList))
	}
	if len(matrix.Rows) == 0 {
		t.Fatalf("Matriks harus memuat pekerja aktif")
	}

	// 2. Simpan jadwal satu pekerja (pekerja 1 pada tgl 26 Okt shift 1)
	schList := []domain.JadwalShift{
		{
			PekerjaID: 1,
			Tanggal:   refMonday,
			ShiftID:   1, // Shift Pagi
		},
	}
	err = schedSvc.SaveWeeklySchedule(ctx, 1, schList)
	if err != nil {
		t.Fatalf("Gagal menyimpan jadwal: %v", err)
	}

	// 3. Tes Salin Jadwal dari 26-31 Okt 2026 ke 2-7 Nov 2026
	targetMonday := time.Date(2026, 11, 2, 0, 0, 0, 0, time.UTC)
	copied, err := schedSvc.CopyPreviousWeekSchedule(ctx, 1, targetMonday)
	if err != nil {
		t.Fatalf("Gagal salin jadwal: %v", err)
	}
	if copied == 0 {
		t.Logf("Tidak ada jadwal baru yang disalin atau sudah terisi")
	}

	// Ambil jadwal minggu target untuk memverifikasi
	targetMatrix, err := schedSvc.GetWeeklySchedule(ctx, targetMonday)
	if err != nil {
		t.Fatalf("Gagal memuat jadwal minggu target: %v", err)
	}
	if len(targetMatrix.Rows) == 0 {
		t.Fatalf("Matriks target harus memuat pekerja")
	}
}
