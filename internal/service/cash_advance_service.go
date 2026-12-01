package service

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/shopspring/decimal"
	"project_absensi_slip_gaji/internal/domain"
	"project_absensi_slip_gaji/internal/format"
	"project_absensi_slip_gaji/internal/repository"
)

var (
	ErrInvalidCashAdvanceAmount = errors.New("jumlah kasbon harus lebih besar dari 0")
)

type CashAdvanceService struct {
	cashRepo   *repository.CashAdvanceRepository
	workerRepo *repository.WorkerRepository
	userRepo   *repository.UserRepository
	periodRepo *repository.PeriodRepository
}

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

func (s *CashAdvanceService) RecordKasbon(
	ctx context.Context, actorID int, workerID int, tanggal time.Time, jumlah decimal.Decimal, keterangan string,
) error {
	if jumlah.LessThanOrEqual(decimal.Zero) {
		return ErrInvalidCashAdvanceAmount
	}
	if tanggal.IsZero() {
		return errors.New("tanggal kasbon wajib diisi")
	}

	worker, err := s.workerRepo.GetByID(ctx, workerID)
	if err != nil {
		return err
	}
	if worker == nil {
		return ErrWorkerNotFound
	}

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

	// Reset periode CALCULATED untuk pekerja ini jika ada (Section 5.9)
	if s.periodRepo != nil {
		_ = s.periodRepo.ResetCalculatedPeriodsForWorker(ctx, workerID)
	}

	detail := fmt.Sprintf("Catat kasbon %s (%s): %s pada %s. Ket: %s",
		worker.Nama, worker.Kode, format.Rupiah(jumlah), tanggal.Format("02/01/2006"), keterangan)
	entitasID := int64(k.ID)
	_ = s.userRepo.LogAktivitas(ctx, &actorID, "CATAT_KASBON", "kasbon", &entitasID, detail)

	return nil
}

func (s *CashAdvanceService) GetAllKasbon(ctx context.Context) ([]domain.Kasbon, error) {
	return s.cashRepo.GetAllWorkersSummary(ctx)
}

func (s *CashAdvanceService) GetWorkerHistory(ctx context.Context, workerID int) ([]domain.Kasbon, error) {
	return s.cashRepo.GetWorkerHistory(ctx, workerID)
}
