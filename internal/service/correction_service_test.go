package service

import (
	"context"
	"database/sql"
	"testing"
	"time"

	"github.com/shopspring/decimal"
	"project_absensi_slip_gaji/internal/config"
	"project_absensi_slip_gaji/internal/domain"
	"project_absensi_slip_gaji/internal/repository"
)

func TestCorrectionService_Validation(t *testing.T) {
	svc := NewCorrectionService(nil, nil, nil, nil)
	ctx := context.Background()

	// 1. Selisih 0 harus ditolak
	err := svc.CreateManualCorrection(ctx, 1, 1, 1, decimal.Zero, "koreksi nihil")
	if err != ErrCorrectionZeroDiff {
		t.Errorf("Koreksi selisih 0 harus mengembalikan ErrCorrectionZeroDiff, dapat: %v", err)
	}

	// 2. Alasan kosong harus ditolak
	err = svc.CreateManualCorrection(ctx, 1, 1, 1, decimal.NewFromInt(50000), "   ")
	if err != ErrCorrectionEmptyReason {
		t.Errorf("Koreksi tanpa alasan harus mengembalikan ErrCorrectionEmptyReason, dapat: %v", err)
	}
}

func TestCorrectionService_Integration(t *testing.T) {
	cfg := config.Load()
	db, err := repository.NewDB(cfg.DBDSN)
	if err != nil {
		t.Skip("Database tidak tersedia:", err)
		return
	}
	defer db.Close()

	ctx := context.Background()
	userRepo := repository.NewUserRepository(db)
	workerRepo := repository.NewWorkerRepository(db)
	periodRepo := repository.NewPeriodRepository(db)
	correctionRepo := repository.NewCorrectionRepository(db)
	settingRepo := repository.NewSettingRepository(db)
	cashRepo := repository.NewCashAdvanceRepository(db)

	correctionSvc := NewCorrectionService(correctionRepo, workerRepo, periodRepo, userRepo)
	periodSvc := NewPeriodService(periodRepo, workerRepo, settingRepo, cashRepo, userRepo)

	// Bersihkan data koreksi uji coba sebelumnya jika ada
	_, _ = db.ExecContext(ctx, "DELETE FROM rincian_gaji WHERE koreksi_id IN (SELECT id FROM koreksi WHERE alasan LIKE '%shift siang%')")
	_, _ = db.ExecContext(ctx, "DELETE FROM koreksi WHERE alasan LIKE '%shift siang%'")

	// Buat periode asal di masa depan dan tutup sebagai CLOSED
	var maxTgl sql.NullTime
	_ = db.QueryRowContext(ctx, "SELECT MAX(tgl_selesai) FROM periode").Scan(&maxTgl)
	baseDate := time.Date(2035, 1, 1, 0, 0, 0, 0, time.UTC)
	if maxTgl.Valid && maxTgl.Time.After(baseDate) {
		baseDate = maxTgl.Time.AddDate(0, 0, 7)
	}
	tglMulaiAsal := baseDate
	tglSelesaiAsal := tglMulaiAsal.AddDate(0, 0, 5)

	resAsal, err := db.ExecContext(ctx, `
		INSERT INTO periode (jenis, tgl_mulai, tgl_selesai, status)
		VALUES ('MINGGUAN', ?, ?, 'OPEN')
	`, tglMulaiAsal.Format("2006-01-02"), tglSelesaiAsal.Format("2006-01-02"))
	if err != nil {
		t.Fatalf("Gagal insert periode asal: %v", err)
	}
	asalID64, _ := resAsal.LastInsertId()
	asalID := int(asalID64)

	// Buat juga periode terapan terbuka berikutnya
	tglMulaiTerapan := tglSelesaiAsal.AddDate(0, 0, 2)
	tglSelesaiTerapan := tglMulaiTerapan.AddDate(0, 0, 5)

	resTerapan, err := db.ExecContext(ctx, `
		INSERT INTO periode (jenis, tgl_mulai, tgl_selesai, status)
		VALUES ('MINGGUAN', ?, ?, 'OPEN')
	`, tglMulaiTerapan.Format("2006-01-02"), tglSelesaiTerapan.Format("2006-01-02"))
	if err != nil {
		t.Fatalf("Gagal insert periode terapan: %v", err)
	}
	terapanID64, _ := resTerapan.LastInsertId()
	terapanID := int(terapanID64)

	defer func() {
		_, _ = db.ExecContext(ctx, "DELETE FROM rincian_gaji WHERE koreksi_id IN (SELECT id FROM koreksi WHERE periode_asal_id = ?)", asalID)
		_, _ = db.ExecContext(ctx, "DELETE FROM koreksi WHERE periode_asal_id = ?", asalID)
		_, _ = db.ExecContext(ctx, "DELETE FROM hasil_gaji WHERE periode_id = ?", terapanID)
		_, _ = db.ExecContext(ctx, "DELETE FROM periode WHERE id = ?", terapanID)
		_, _ = db.ExecContext(ctx, "UPDATE periode SET status = 'OPEN' WHERE id = ?", asalID)
		_, _ = db.ExecContext(ctx, "DELETE FROM periode WHERE id = ?", asalID)
	}()

	// 1. Coba ajukan koreksi saat periode asal masih OPEN -> harus ditolak
	err = correctionSvc.CreateManualCorrection(ctx, 1, 1, asalID, decimal.NewFromInt(50000), "Kekurangan uang lembur")
	if err != ErrOriginPeriodNotClosed {
		t.Errorf("Koreksi dengan periode asal OPEN harus mengembalikan ErrOriginPeriodNotClosed, dapat: %v", err)
	}

	// 2. Tutup periode asal menjadi CLOSED
	_, err = db.ExecContext(ctx, "UPDATE periode SET status = 'CLOSED', ditutup_pada = NOW() WHERE id = ?", asalID)
	if err != nil {
		t.Fatalf("Gagal menutup periode asal: %v", err)
	}

	// 3. Simpan koreksi Cara A (MANUAL) -> harus berhasil
	selisihKoreksi := decimal.NewFromInt(75000) // + Rp 75.000 kurang bayar
	err = correctionSvc.CreateManualCorrection(ctx, 1, 1, asalID, selisihKoreksi, "Koreksi kekurangan bayar lembur shift siang")
	if err != nil {
		t.Fatalf("Gagal membuat koreksi manual: %v", err)
	}

	// 4. Periksa koreksi muncul di GetAllCorrections
	list, err := correctionSvc.GetAllCorrections(ctx)
	if err != nil {
		t.Fatalf("Gagal memuat daftar koreksi: %v", err)
	}
	var found *domain.Koreksi
	for _, k := range list {
		if k.PeriodeAsalID == asalID && k.PekerjaID == 1 {
			found = &k
			break
		}
	}
	if found == nil {
		t.Fatalf("Koreksi yang baru dibuat tidak ditemukan dalam daftar")
	}
	if found.PeriodeTerapanID == 0 {
		t.Fatalf("Periode terapan tidak boleh 0")
	}
	if !found.Selisih.Equal(selisihKoreksi) {
		t.Errorf("Selisih harus %s, dapat: %s", selisihKoreksi, found.Selisih)
	}

	// 5. Jalankan Hitung Gaji pada periode terapan -> nilai koreksi harus masuk ke hasil_gaji dan rincian_gaji
	err = periodSvc.CalculatePayroll(ctx, 1, found.PeriodeTerapanID, true)
	if err != nil {
		t.Fatalf("Gagal hitung gaji periode terapan #%d: %v", found.PeriodeTerapanID, err)
	}

	results, err := periodRepo.GetPayrollResults(ctx, found.PeriodeTerapanID)
	if err != nil {
		t.Fatalf("Gagal ambil hasil gaji periode terapan: %v", err)
	}

	var pekerjaHasil *domain.HasilGaji
	for _, hg := range results {
		if hg.PekerjaID == 1 {
			pekerjaHasil = &hg
			break
		}
	}
	if pekerjaHasil == nil {
		t.Fatalf("Pekerja ID 1 tidak ditemukan pada hasil gaji periode terapan")
	}
	if !pekerjaHasil.Koreksi.Equal(selisihKoreksi) {
		t.Errorf("Hasil gaji koreksi harus %s, tapi dapat: %s", selisihKoreksi, pekerjaHasil.Koreksi)
	}

	// Cek rincian gaji
	var rincianCount int
	err = db.QueryRowContext(ctx, `
		SELECT COUNT(*) FROM rincian_gaji 
		WHERE hasil_gaji_id = ? AND komponen = 'KOREKSI' AND koreksi_id = ?
	`, pekerjaHasil.ID, found.ID).Scan(&rincianCount)
	if err != nil || rincianCount == 0 {
		t.Errorf("Rincian gaji dengan komponen KOREKSI dan koreksi_id harus tercatat di database")
	}
}
