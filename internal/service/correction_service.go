package service

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/shopspring/decimal"
	"project_absensi_slip_gaji/internal/domain"
	"project_absensi_slip_gaji/internal/format"
	"project_absensi_slip_gaji/internal/repository"
)

var (
	ErrCorrectionZeroDiff   = errors.New("selisih nominal koreksi tidak boleh 0")
	ErrCorrectionEmptyReason = errors.New("alasan koreksi wajib diisi")
	ErrOriginPeriodNotClosed = errors.New("periode asal koreksi harus sudah berstatus ditutup (CLOSED)")
)

type CorrectionService struct {
	correctionRepo *repository.CorrectionRepository
	workerRepo     *repository.WorkerRepository
	periodRepo     *repository.PeriodRepository
	userRepo       *repository.UserRepository
}

func NewCorrectionService(
	correctionRepo *repository.CorrectionRepository,
	workerRepo *repository.WorkerRepository,
	periodRepo *repository.PeriodRepository,
	userRepo *repository.UserRepository,
) *CorrectionService {
	return &CorrectionService{
		correctionRepo: correctionRepo,
		workerRepo:     workerRepo,
		periodRepo:     periodRepo,
		userRepo:       userRepo,
	}
}

// GetAllCorrections mengambil semua daftar riwayat koreksi
func (s *CorrectionService) GetAllCorrections(ctx context.Context) ([]domain.Koreksi, error) {
	return s.correctionRepo.GetAll(ctx)
}

// GetFormData mengambil data yang dibutuhkan untuk form input koreksi (daftar pekerja aktif dan periode CLOSED)
func (s *CorrectionService) GetFormData(ctx context.Context) ([]domain.Pekerja, []domain.Periode, error) {
	workers, err := s.workerRepo.GetAll(ctx, "", nil)
	if err != nil {
		return nil, nil, fmt.Errorf("gagal memuat daftar pekerja: %w", err)
	}

	closedPeriods, err := s.correctionRepo.GetClosedPeriods(ctx, "")
	if err != nil {
		return nil, nil, fmt.Errorf("gagal memuat daftar periode tertutup: %w", err)
	}

	return workers, closedPeriods, nil
}

// CreateManualCorrection membuat koreksi gaji Cara A (MANUAL, Section 5.10):
// Admin memilih pekerja dan periode asal (CLOSED), mengisi nominal selisih (+ kurang bayar, - lebih bayar), dan alasan wajib.
// Koreksi otomatis masuk ke periode terbuka berikutnya dengan jenis pekerja yang sama.
func (s *CorrectionService) CreateManualCorrection(
	ctx context.Context, actorID int, pekerjaID int, periodeAsalID int, selisih decimal.Decimal, alasan string,
) error {
	if selisih.IsZero() {
		return ErrCorrectionZeroDiff
	}

	alasan = strings.TrimSpace(alasan)
	if alasan == "" {
		return ErrCorrectionEmptyReason
	}

	worker, err := s.workerRepo.GetByID(ctx, pekerjaID)
	if err != nil {
		return err
	}
	if worker == nil {
		return ErrWorkerNotFound
	}

	pAsal, err := s.periodRepo.GetByID(ctx, periodeAsalID)
	if err != nil {
		return err
	}
	if pAsal == nil {
		return errors.New("periode asal koreksi tidak ditemukan")
	}
	if pAsal.Status != "CLOSED" {
		return ErrOriginPeriodNotClosed
	}

	// Tentukan jenis periode terapan berdasarkan jenis pekerja:
	// HARIAN -> MINGGUAN, BULANAN -> BULANAN
	targetJenis := "MINGGUAN"
	if worker.Jenis == domain.JenisBulanan {
		targetJenis = "BULANAN"
	}

	// Periode terapan = periode non-CLOSED paling awal
	pTerapan, err := s.correctionRepo.GetEarliestOpenPeriod(ctx, targetJenis)
	if err != nil {
		return err
	}
	if pTerapan == nil {
		return fmt.Errorf("tidak ada periode terbuka untuk pekerja %s (%s). Silakan buat periode baru terlebih dahulu.",
			worker.Nama, worker.Jenis)
	}

	k := &domain.Koreksi{
		Jenis:            "MANUAL",
		PekerjaID:        pekerjaID,
		PeriodeAsalID:    periodeAsalID,
		PeriodeTerapanID: pTerapan.ID,
		Selisih:          selisih,
		Alasan:           alasan,
		DibuatOleh:       actorID,
	}

	if err := s.correctionRepo.Create(ctx, k); err != nil {
		return fmt.Errorf("gagal menyimpan koreksi: %s", repository.FormatDBError(err))
	}

	// Jika periode terapan saat ini sedang CALCULATED, kembalikan ke OPEN karena ada koreksi baru
	if s.periodRepo != nil && pTerapan.Status == "CALCULATED" {
		_ = s.periodRepo.ResetCalculatedPeriod(ctx, pTerapan.ID)
	}

	detail := fmt.Sprintf("Koreksi MANUAL pekerja %s (%s), asal periode #%d, terapan periode #%d: selisih=%s, alasan=%s",
		worker.Nama, worker.Kode, periodeAsalID, pTerapan.ID, format.Rupiah(selisih), alasan)
	entitasID := int64(k.ID)
	_ = s.userRepo.LogAktivitas(ctx, &actorID, "KOREKSI", "koreksi", &entitasID, detail)

	return nil
}

