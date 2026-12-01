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

var (
	ErrWorkerNotFound        = errors.New("pekerja tidak ditemukan")
	ErrDuplicateWageDate     = errors.New("sudah ada riwayat upah dengan tanggal berlaku yang sama")
	ErrInvalidWorkerData     = errors.New("data pekerja tidak valid")
	ErrMonthlySalaryRequired = errors.New("pekerja bulanan wajib memiliki nilai gaji bulanan")
)

type WorkerService struct {
	workerRepo *repository.WorkerRepository
	userRepo   *repository.UserRepository
	periodRepo *repository.PeriodRepository
}

func NewWorkerService(workerRepo *repository.WorkerRepository, userRepo *repository.UserRepository, periodRepo *repository.PeriodRepository) *WorkerService {
	return &WorkerService{
		workerRepo: workerRepo,
		userRepo:   userRepo,
		periodRepo: periodRepo,
	}
}

func (s *WorkerService) GetAllWorkers(ctx context.Context, filterJenis string, filterAktif *bool) ([]domain.Pekerja, error) {
	return s.workerRepo.GetAll(ctx, filterJenis, filterAktif)
}

func (s *WorkerService) GetWorkerByID(ctx context.Context, id int) (*domain.Pekerja, error) {
	p, err := s.workerRepo.GetByID(ctx, id)
	if err != nil {
		return nil, err
	}
	if p == nil {
		return nil, ErrWorkerNotFound
	}
	return p, nil
}

func (s *WorkerService) CreateWorker(ctx context.Context, actorID int, p *domain.Pekerja, upahHarian decimal.Decimal, gajiBulanan *decimal.Decimal, alasanUpah string) error {
	p.Nama = strings.TrimSpace(p.Nama)
	p.Kode = strings.TrimSpace(strings.ToUpper(p.Kode))

	if p.Nama == "" {
		return fmt.Errorf("%w: nama pekerja tidak boleh kosong", ErrInvalidWorkerData)
	}
	if p.Jenis != domain.JenisHarian && p.Jenis != domain.JenisBulanan {
		return fmt.Errorf("%w: jenis pekerja harus HARIAN atau BULANAN", ErrInvalidWorkerData)
	}

	// Buat kode otomatis jika tidak diisi manual
	if p.Kode == "" {
		nextKode, err := s.workerRepo.GenerateNextCode(ctx, p.Jenis)
		if err != nil {
			return fmt.Errorf("gagal membuat kode pekerja otomatis: %w", err)
		}
		p.Kode = nextKode
	}
	if p.TglMulai.IsZero() {
		return fmt.Errorf("%w: tanggal mulai kerja wajib diisi", ErrInvalidWorkerData)
	}
	if p.TglBerhenti != nil && p.TglBerhenti.Before(p.TglMulai) {
		return fmt.Errorf("%w: tanggal berhenti tidak boleh sebelum tanggal mulai", ErrInvalidWorkerData)
	}

	if upahHarian.LessThanOrEqual(decimal.Zero) {
		return fmt.Errorf("%w: upah harian harus lebih besar dari 0", ErrInvalidWorkerData)
	}

	if p.Jenis == domain.JenisBulanan {
		if gajiBulanan == nil || gajiBulanan.LessThanOrEqual(decimal.Zero) {
			return ErrMonthlySalaryRequired
		}
	} else {
		gajiBulanan = nil
	}

	if strings.TrimSpace(alasanUpah) == "" {
		alasanUpah = "Upah awal"
	}

	upahAwal := &domain.RiwayatUpah{
		BerlakuMulai: p.TglMulai,
		UpahHarian:   upahHarian,
		GajiBulanan:  gajiBulanan,
		Alasan:       alasanUpah,
	}

	if err := s.workerRepo.Create(ctx, p, upahAwal); err != nil {
		return err
	}

	// Catat audit log
	detail := fmt.Sprintf("Tambah pekerja baru: %s (%s) - %s. Upah: %s", p.Nama, p.Kode, p.Jenis, format.Rupiah(upahHarian))
	entitasID := int64(p.ID)
	_ = s.userRepo.LogAktivitas(ctx, &actorID, "TAMBAH_PEKERJA", "pekerja", &entitasID, detail)

	return nil
}

func (s *WorkerService) UpdateWorker(ctx context.Context, actorID int, p *domain.Pekerja) error {
	existing, err := s.workerRepo.GetByID(ctx, p.ID)
	if err != nil {
		return err
	}
	if existing == nil {
		return ErrWorkerNotFound
	}

	p.Nama = strings.TrimSpace(p.Nama)
	if p.Nama == "" {
		return fmt.Errorf("%w: nama pekerja tidak boleh kosong", ErrInvalidWorkerData)
	}
	if p.Jenis != domain.JenisHarian && p.Jenis != domain.JenisBulanan {
		return fmt.Errorf("%w: jenis pekerja harus HARIAN atau BULANAN", ErrInvalidWorkerData)
	}
	if p.TglMulai.IsZero() {
		return fmt.Errorf("%w: tanggal mulai kerja wajib diisi", ErrInvalidWorkerData)
	}
	if p.TglBerhenti != nil && p.TglBerhenti.Before(p.TglMulai) {
		return fmt.Errorf("%w: tanggal berhenti tidak boleh sebelum tanggal mulai", ErrInvalidWorkerData)
	}

	if err := s.workerRepo.Update(ctx, p); err != nil {
		return err
	}

	detail := fmt.Sprintf("Perbarui data pekerja %s: Aktif=%v, Berhenti=%v", p.Kode, p.Aktif, p.TglBerhenti != nil)
	entitasID := int64(p.ID)
	_ = s.userRepo.LogAktivitas(ctx, &actorID, "UBAH_PEKERJA", "pekerja", &entitasID, detail)

	return nil
}

func (s *WorkerService) GetWageHistory(ctx context.Context, pekerjaID int) ([]domain.RiwayatUpah, error) {
	return s.workerRepo.GetWageHistory(ctx, pekerjaID)
}

func (s *WorkerService) AddWageHistory(ctx context.Context, actorID, pekerjaID int, berlakuMulai time.Time, upahHarian decimal.Decimal, gajiBulanan *decimal.Decimal, alasan string) error {
	p, err := s.workerRepo.GetByID(ctx, pekerjaID)
	if err != nil {
		return err
	}
	if p == nil {
		return ErrWorkerNotFound
	}

	if berlakuMulai.IsZero() {
		return fmt.Errorf("%w: tanggal berlaku upah wajib diisi", ErrInvalidWorkerData)
	}
	if upahHarian.LessThanOrEqual(decimal.Zero) {
		return fmt.Errorf("%w: upah harian harus lebih dari 0", ErrInvalidWorkerData)
	}

	if p.Jenis == domain.JenisBulanan {
		if gajiBulanan == nil || gajiBulanan.LessThanOrEqual(decimal.Zero) {
			return ErrMonthlySalaryRequired
		}
	} else {
		gajiBulanan = nil
	}

	alasan = strings.TrimSpace(alasan)
	if alasan == "" {
		return fmt.Errorf("%w: alasan perubahan upah wajib diisi", ErrInvalidWorkerData)
	}

	// Cek tanggal berlaku ganda
	history, err := s.workerRepo.GetWageHistory(ctx, pekerjaID)
	if err != nil {
		return err
	}
	targetTglStr := berlakuMulai.Format("2006-01-02")
	for _, h := range history {
		if h.BerlakuMulai.Format("2006-01-02") == targetTglStr {
			return ErrDuplicateWageDate
		}
	}

	ru := &domain.RiwayatUpah{
		PekerjaID:    pekerjaID,
		BerlakuMulai: berlakuMulai,
		UpahHarian:   upahHarian,
		GajiBulanan:  gajiBulanan,
		Alasan:       alasan,
	}

	if err := s.workerRepo.AddWageHistory(ctx, ru); err != nil {
		return err
	}

	// Reset periode CALCULATED untuk pekerja ini jika ada (Section 5.9)
	if s.periodRepo != nil {
		_ = s.periodRepo.ResetCalculatedPeriodsForWorker(ctx, pekerjaID)
	}

	detail := fmt.Sprintf("Ubah upah pekerja %s (%s) per %s: Upah Harian=%s, Alasan=%s",
		p.Kode, p.Nama, format.TanggalID(berlakuMulai), format.Rupiah(upahHarian), alasan)
	if gajiBulanan != nil {
		detail += fmt.Sprintf(", Gaji Bulanan=%s", format.Rupiah(*gajiBulanan))
	}

	entitasID := int64(pekerjaID)
	_ = s.userRepo.LogAktivitas(ctx, &actorID, "UBAH_UPAH", "pekerja", &entitasID, detail)

	return nil
}
