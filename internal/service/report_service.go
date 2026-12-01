package service

import (
	"context"
	"errors"
	"fmt"

	"project_absensi_slip_gaji/internal/domain"
	"project_absensi_slip_gaji/internal/pdf"
	"project_absensi_slip_gaji/internal/repository"
)

type ReportService struct {
	reportRepo *repository.ReportRepository
	periodRepo *repository.PeriodRepository
}

func NewReportService(reportRepo *repository.ReportRepository, periodRepo *repository.PeriodRepository) *ReportService {
	return &ReportService{
		reportRepo: reportRepo,
		periodRepo: periodRepo,
	}
}

// GetAvailablePeriods mengambil semua periode yang sudah pernah dihitung (hasil_gaji ada)
func (s *ReportService) GetAvailablePeriods(ctx context.Context) ([]domain.Periode, error) {
	return s.reportRepo.GetPeriodsWithPayroll(ctx)
}

// GetSlipByID mengambil data slip gaji satu karyawan berdasarkan hasil_gaji_id
func (s *ReportService) GetSlipByID(ctx context.Context, hasilGajiID int) (*domain.SlipGajiData, error) {
	data, err := s.reportRepo.GetSlipByID(ctx, hasilGajiID)
	if err != nil {
		return nil, err
	}
	if data == nil {
		return nil, errors.New("data slip gaji tidak ditemukan")
	}
	return data, nil
}

// GetAllSlipsForPeriod mengambil semua slip gaji dalam satu periode untuk dicetak sekaligus
func (s *ReportService) GetAllSlipsForPeriod(ctx context.Context, periodID int) ([]domain.SlipGajiData, error) {
	return s.reportRepo.GetAllSlipsForPeriod(ctx, periodID)
}

// GetRekapPeriode mengambil rekapitulasi biaya gaji dan lembur untuk satu periode
func (s *ReportService) GetRekapPeriode(ctx context.Context, periodID int) (*domain.RekapPeriodeData, error) {
	data, err := s.reportRepo.GetRekapPeriode(ctx, periodID)
	if err != nil {
		return nil, err
	}
	if data == nil {
		return nil, errors.New("data periode tidak ditemukan atau belum pernah dihitung")
	}
	return data, nil
}

// GenerateSlipPDF menghasilkan file PDF biner untuk satu slip gaji
func (s *ReportService) GenerateSlipPDF(ctx context.Context, hasilGajiID int) ([]byte, *domain.SlipGajiData, error) {
	data, err := s.GetSlipByID(ctx, hasilGajiID)
	if err != nil {
		return nil, nil, err
	}

	bytes, err := pdf.GenerateSlipPDF(data)
	if err != nil {
		return nil, nil, fmt.Errorf("gagal membuat PDF slip gaji: %w", err)
	}
	return bytes, data, nil
}

// GenerateRekapPDF menghasilkan file PDF biner untuk rekap biaya gaji dan lembur
func (s *ReportService) GenerateRekapPDF(ctx context.Context, periodID int) ([]byte, *domain.RekapPeriodeData, error) {
	data, err := s.GetRekapPeriode(ctx, periodID)
	if err != nil {
		return nil, nil, err
	}

	bytes, err := pdf.GenerateRekapPDF(data)
	if err != nil {
		return nil, nil, fmt.Errorf("gagal membuat PDF rekap biaya: %w", err)
	}
	return bytes, data, nil
}

