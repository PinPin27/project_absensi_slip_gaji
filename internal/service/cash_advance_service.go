package service

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"project_absensi_slip_gaji/internal/domain"
	"project_absensi_slip_gaji/internal/format"
	"project_absensi_slip_gaji/internal/repository"

	"github.com/shopspring/decimal"
)

// PESAN ERROR: JUMLAH KASBON HARUS LEBIH DARI 0.
var (
	ErrInvalidCashAdvanceAmount = errors.New("jumlah kasbon harus lebih besar dari 0")
)

// SERVICE KASBON: CEK ATURAN KASBON.
type CashAdvanceService struct {
	cashRepo   *repository.CashAdvanceRepository
	workerRepo *repository.WorkerRepository
	userRepo   *repository.UserRepository
	periodRepo *repository.PeriodRepository
}

// MEMBUAT SERVICE KASBON.
func NewCashAdvanceService(
	cashRepo *repository.CashAdvanceRepository,
	workerRepo *repository.WorkerRepository,
	userRepo *repository.UserRepository,
	periodRepo *repository.PeriodRepository,
) *CashAdvanceService {
	return &CashAdvanceService{
		cashRepo:   cashRepo,
		workerRepo: workerRepo,
		userRepo:   userRepo,
		periodRepo: periodRepo,
	}
}

// CATAT KASBON BARU.
func (s *CashAdvanceService) RecordKasbon(
	ctx context.Context, actorID int, workerID int, tanggal time.Time, jumlah decimal.Decimal, keterangan string,
) error {
	// CEK ATURAN: JUMLAH DAN TANGGAL.
	if jumlah.LessThanOrEqual(decimal.Zero) {
		return ErrInvalidCashAdvanceAmount
	}
	if tanggal.IsZero() {
		return errors.New("tanggal kasbon wajib diisi")
	}

	// CEK PEKERJA ADA.
	worker, err := s.workerRepo.GetByID(ctx, workerID)
	if err != nil {
		return err
	}
	if worker == nil {
		return ErrWorkerNotFound
	}

	// SIMPAN KASBON.
	keterangan = strings.TrimSpace(keterangan)

	k := &domain.Kasbon{
		PekerjaID:  workerID,
		Tanggal:    tanggal,
		Jumlah:     jumlah,
		Keterangan: keterangan,
	}

	if err := s.cashRepo.Create(ctx, k); err != nil {
		return err
	}

	// RESET PERIODE: GAJI HARUS DIHITUNG ULANG.
	if s.periodRepo != nil {
		_ = s.periodRepo.ResetCalculatedPeriodsForWorker(ctx, workerID)
	}

	// CATAT DI AUDIT LOG.
	detail := fmt.Sprintf("Catat kasbon %s (%s): %s pada %s. Ket: %s",
		worker.Nama, worker.Kode, format.Rupiah(jumlah), tanggal.Format("02/01/2006"), keterangan)
	entitasID := int64(k.ID)
	_ = s.userRepo.LogAktivitas(ctx, &actorID, "CATAT_KASBON", "kasbon", &entitasID, detail)

	return nil
}

// AMBIL SEMUA KASBON.
func (s *CashAdvanceService) GetAllKasbon(ctx context.Context) ([]domain.Kasbon, error) {
	return s.cashRepo.GetAllWorkersSummary(ctx)
}

// AMBIL RIWAYAT KASBON 1 PEKERJA.
func (s *CashAdvanceService) GetWorkerHistory(ctx context.Context, workerID int) ([]domain.Kasbon, error) {
	return s.cashRepo.GetWorkerHistory(ctx, workerID)
}
