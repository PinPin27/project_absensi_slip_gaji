package service

import (
	"bytes"
	"context"
	"testing"

	"project_absensi_slip_gaji/internal/config"
	"project_absensi_slip_gaji/internal/repository"
)

func TestReportService_Integration(t *testing.T) {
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
	settingRepo := repository.NewSettingRepository(db)
	cashRepo := repository.NewCashAdvanceRepository(db)
	periodRepo := repository.NewPeriodRepository(db)
	reportRepo := repository.NewReportRepository(db)

	periodSvc := NewPeriodService(periodRepo, workerRepo, settingRepo, cashRepo, userRepo)
	reportSvc := NewReportService(reportRepo, periodRepo)

	// Pastikan periode 1 (2026-10-26 s/d 2026-10-31 dari seed data) dihitung
	err = periodSvc.CalculatePayroll(ctx, 1, 1, true)
	if err != nil {
		t.Fatalf("Gagal hitung gaji periode 1: %v", err)
	}

	// 1. Tes Ambil Daftar Periode yang Memiliki Hasil Gaji
	periods, err := reportSvc.GetAvailablePeriods(ctx)
	if err != nil {
		t.Fatalf("Gagal ambil daftar periode report: %v", err)
	}
	if len(periods) == 0 {
		t.Fatalf("Harus ada minimal satu periode yang memiliki hasil gaji")
	}

	// 2. Ambil Semua Slip untuk Periode 1
	slips, err := reportSvc.GetAllSlipsForPeriod(ctx, 1)
	if err != nil {
		t.Fatalf("Gagal ambil slips periode 1: %v", err)
	}
	if len(slips) == 0 {
		t.Fatalf("Periode 1 harus memiliki data slip gaji karyawan")
	}

	sampleSlip := slips[0]
	if sampleSlip.HasilGaji.ID == 0 {
		t.Errorf("HasilGaji ID tidak boleh 0")
	}
	if sampleSlip.Pekerja.Nama == "" {
		t.Errorf("Nama pekerja tidak boleh kosong")
	}

	// 3. Tes Ambil Satu Slip Berdasarkan ID
	singleSlip, err := reportSvc.GetSlipByID(ctx, sampleSlip.HasilGaji.ID)
	if err != nil {
		t.Fatalf("Gagal ambil slip by id: %v", err)
	}
	if singleSlip.Pekerja.Kode != sampleSlip.Pekerja.Kode {
		t.Errorf("Kode pekerja tidak cocok: ingin %s, dapat %s", sampleSlip.Pekerja.Kode, singleSlip.Pekerja.Kode)
	}

	// 4. Tes Pembuatan PDF Slip Gaji
	pdfBytes, data, err := reportSvc.GenerateSlipPDF(ctx, sampleSlip.HasilGaji.ID)
	if err != nil {
		t.Fatalf("Gagal generate slip PDF: %v", err)
	}
	if len(pdfBytes) == 0 {
		t.Fatalf("Ukuran file PDF slip tidak boleh 0 byte")
	}
	// Periksa signature header PDF: %PDF-
	if !bytes.HasPrefix(pdfBytes, []byte("%PDF-")) {
		t.Errorf("File yang dihasilkan bukan format PDF valid (tidak memiliki magic header %%PDF-)")
	}
	if data == nil || data.Pekerja.Kode != sampleSlip.Pekerja.Kode {
		t.Errorf("Data return dari generate slip PDF tidak sesuai")
	}

	// 5. Tes Rekapitulasi Periode 1
	rekap, err := reportSvc.GetRekapPeriode(ctx, 1)
	if err != nil {
		t.Fatalf("Gagal ambil rekap periode 1: %v", err)
	}
	if rekap.SummaryTotal.JumlahPekerja != len(slips) {
		t.Errorf("Jumlah pekerja rekap total (%d) harus sama dengan jumlah slip (%d)",
			rekap.SummaryTotal.JumlahPekerja, len(slips))
	}
	if len(rekap.DaftarPekerja) != len(slips) {
		t.Errorf("Jumlah daftar pekerja rekap (%d) harus sama dengan jumlah slip (%d)",
			len(rekap.DaftarPekerja), len(slips))
	}

	// 6. Tes Pembuatan PDF Rekapitulasi
	rekapPDFBytes, rekapData, err := reportSvc.GenerateRekapPDF(ctx, 1)
	if err != nil {
		t.Fatalf("Gagal generate rekap PDF: %v", err)
	}
	if len(rekapPDFBytes) == 0 {
		t.Fatalf("Ukuran file PDF rekap tidak boleh 0 byte")
	}
	if !bytes.HasPrefix(rekapPDFBytes, []byte("%PDF-")) {
		t.Errorf("File rekap yang dihasilkan bukan format PDF valid (tidak memiliki magic header %%PDF-)")
	}
	if rekapData == nil || rekapData.Periode.ID != 1 {
		t.Errorf("Data return dari generate rekap PDF tidak sesuai")
	}
}

