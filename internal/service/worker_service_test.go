package service

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/shopspring/decimal"
	"project_absensi_slip_gaji/internal/config"
	"project_absensi_slip_gaji/internal/domain"
	"project_absensi_slip_gaji/internal/repository"
)

func TestWorkerService_Integration(t *testing.T) {
	cfg := config.Load()
	db, err := repository.NewDB(cfg.DBDSN)
	if err != nil {
		t.Skip("Database tidak tersedia:", err)
		return
	}
	defer db.Close()

	userRepo := repository.NewUserRepository(db)
	workerRepo := repository.NewWorkerRepository(db)
	periodRepo := repository.NewPeriodRepository(db)
	workerSvc := NewWorkerService(workerRepo, userRepo, periodRepo)
	ctx := context.Background()

	// 1. Ambil daftar pekerja yang sudah di-seed
	workers, err := workerSvc.GetAllWorkers(ctx, "", nil)
	if err != nil {
		t.Fatalf("Gagal mengambil daftar pekerja: %v", err)
	}
	if len(workers) < 11 {
		t.Fatalf("Jumlah pekerja dari seed harus minimal 11, dapat: %d", len(workers))
	}

	// 2. Ambil detail pekerja Agus Prasetyo (H003) yang memiliki kenaikan upah pada 2026-10-28
	var agus *domain.Pekerja
	for _, w := range workers {
		if w.Kode == "H003" {
			agus = &w
			break
		}
	}
	if agus == nil {
		t.Fatalf("Pekerja H003 tidak ditemukan")
	}

	// Cek riwayat upah Agus
	history, err := workerSvc.GetWageHistory(ctx, agus.ID)
	if err != nil {
		t.Fatalf("Gagal mengambil riwayat upah H003: %v", err)
	}
	if len(history) < 2 {
		t.Fatalf("H003 harus punya minimal 2 riwayat upah, dapat: %d", len(history))
	}

	// Cek aturan upah pada tanggal kerja tertentu (Section 5.2):
	// Sebelum 28 Okt 2026 -> 110.000
	wageBefore, err := workerRepo.GetWageAtDate(ctx, agus.ID, time.Date(2026, 10, 27, 0, 0, 0, 0, time.UTC))
	if err != nil || wageBefore == nil {
		t.Fatalf("Gagal mengambil upah sebelum 28 Okt: %v", err)
	}
	if !wageBefore.UpahHarian.Equal(decimal.NewFromInt(110000)) {
		t.Errorf("Upah H003 pada 27 Okt harus 110.000, tapi dapat: %s", wageBefore.UpahHarian)
	}

	// Pada / setelah 28 Okt 2026 -> 125.000
	wageAfter, err := workerRepo.GetWageAtDate(ctx, agus.ID, time.Date(2026, 10, 28, 0, 0, 0, 0, time.UTC))
	if err != nil || wageAfter == nil {
		t.Fatalf("Gagal mengambil upah pada 28 Okt: %v", err)
	}
	if !wageAfter.UpahHarian.Equal(decimal.NewFromInt(125000)) {
		t.Errorf("Upah H003 pada 28 Okt harus 125.000, tapi dapat: %s", wageAfter.UpahHarian)
	}

	// 3. Tes validasi: pekerja bulanan wajib ada gaji bulanan
	invalidMonthly := &domain.Pekerja{
		Kode:     "TEST_B",
		Nama:     "Pekerja Test",
		Jenis:    domain.JenisBulanan,
		TglMulai: time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC),
		Aktif:    true,
	}
	err = workerSvc.CreateWorker(ctx, 1, invalidMonthly, decimal.NewFromInt(100000), nil, "test")
	if err == nil {
		t.Errorf("Pembuatan pekerja bulanan tanpa gaji bulanan harus ditolak")
	}

	// 4. Tes validasi: tanggal berlaku upah ganda harus ditolak
	err = workerSvc.AddWageHistory(ctx, 1, agus.ID, time.Date(2026, 10, 28, 0, 0, 0, 0, time.UTC), decimal.NewFromInt(130000), nil, "test ganda")
	if err == nil {
		t.Errorf("Penambahan riwayat upah dengan tanggal berlaku yang sama harus ditolak")
	}

	// 5. Tes pembuatan kode otomatis (H... untuk Harian, B... untuk Bulanan)
	autoWorker := &domain.Pekerja{
		Nama:     "Pekerja Harian Baru",
		Jenis:    domain.JenisHarian,
		TglMulai: time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC),
		Aktif:    true,
	}
	err = workerSvc.CreateWorker(ctx, 1, autoWorker, decimal.NewFromInt(100000), nil, "Upah awal")
	if err != nil {
		t.Fatalf("Gagal membuat pekerja dengan kode otomatis: %v", err)
	}
	if !strings.HasPrefix(autoWorker.Kode, "H") {
		t.Errorf("Kode pekerja harian otomatis harus diawali 'H', dapat: %s", autoWorker.Kode)
	}
	// Bersihkan setelah tes
	_, _ = db.Exec("DELETE FROM riwayat_upah WHERE pekerja_id = ?", autoWorker.ID)
	_, _ = db.Exec("DELETE FROM pekerja WHERE id = ?", autoWorker.ID)
}
