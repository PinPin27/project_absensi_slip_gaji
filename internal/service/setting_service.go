package service

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"project_absensi_slip_gaji/internal/domain"
	"project_absensi_slip_gaji/internal/repository"
)

var (
	ErrInvalidShiftData   = errors.New("data shift tidak valid")
	ErrInvalidHolidayData = errors.New("data hari libur tidak valid")
	ErrDuplicateHoliday   = errors.New("tanggal libur sudah terdaftar")
)

type SettingService struct {
	settingRepo *repository.SettingRepository
	userRepo    *repository.UserRepository
}

func NewSettingService(settingRepo *repository.SettingRepository, userRepo *repository.UserRepository) *SettingService {
	return &SettingService{
		settingRepo: settingRepo,
		userRepo:    userRepo,
	}
}

// === SHIFT ===

func (s *SettingService) GetAllShifts(ctx context.Context) ([]domain.Shift, error) {
	return s.settingRepo.GetAllShifts(ctx)
}

func (s *SettingService) UpdateShift(ctx context.Context, actorID, id int, jamMulai, jamSelesai string) error {
	jamMulai = strings.TrimSpace(jamMulai)
	jamSelesai = strings.TrimSpace(jamSelesai)

	if len(jamMulai) == 5 {
		jamMulai += ":00"
	}
	if len(jamSelesai) == 5 {
		jamSelesai += ":00"
	}

	shift, err := s.settingRepo.GetShiftByID(ctx, id)
	if err != nil {
		return err
	}
	if shift == nil {
		return errors.New("shift tidak ditemukan")
	}

	shift.JamMulai = jamMulai
	shift.JamSelesai = jamSelesai

	if err := s.settingRepo.UpdateShift(ctx, shift); err != nil {
		return err
	}

	detail := fmt.Sprintf("Perbarui jam shift %s: %s - %s", shift.Nama, jamMulai, jamSelesai)
	entitasID := int64(id)
	_ = s.userRepo.LogAktivitas(ctx, &actorID, "UBAH_SHIFT", "shift", &entitasID, detail)

	return nil
}

// === HARI LIBUR ===

func (s *SettingService) GetAllHolidays(ctx context.Context, tahun int) ([]domain.HariLibur, error) {
	return s.settingRepo.GetAllHolidays(ctx, tahun)
}

func (s *SettingService) CreateHoliday(ctx context.Context, actorID int, tanggal time.Time, keterangan string) error {
	if tanggal.IsZero() {
		return fmt.Errorf("%w: tanggal wajib diisi", ErrInvalidHolidayData)
	}
	keterangan = strings.TrimSpace(keterangan)
	if keterangan == "" {
		return fmt.Errorf("%w: keterangan libur wajib diisi", ErrInvalidHolidayData)
	}

	isHoliday, _, err := s.settingRepo.IsHoliday(ctx, tanggal)
	if err != nil {
		return err
	}
	if isHoliday {
		return ErrDuplicateHoliday
	}

	h := &domain.HariLibur{
		Tanggal:    tanggal,
		Keterangan: keterangan,
	}
	if err := s.settingRepo.CreateHoliday(ctx, h); err != nil {
		return err
	}

	detail := fmt.Sprintf("Tambah hari libur: %s (%s)", tanggal.Format("02/01/2006"), keterangan)
	_ = s.userRepo.LogAktivitas(ctx, &actorID, "TAMBAH_HARI_LIBUR", "hari_libur", nil, detail)

	return nil
}

func (s *SettingService) DeleteHoliday(ctx context.Context, actorID, id int) error {
	if err := s.settingRepo.DeleteHoliday(ctx, id); err != nil {
		return err
	}

	detail := fmt.Sprintf("Hapus hari libur ID: %d", id)
	entitasID := int64(id)
	_ = s.userRepo.LogAktivitas(ctx, &actorID, "HAPUS_HARI_LIBUR", "hari_libur", &entitasID, detail)

	return nil
}

// === PENGATURAN SISTEM ===

func (s *SettingService) GetAllSettings(ctx context.Context) ([]domain.Pengaturan, error) {
	return s.settingRepo.GetAllSettings(ctx)
}

func (s *SettingService) UpdateSetting(ctx context.Context, actorID int, key, value string) error {
	key = strings.TrimSpace(key)
	value = strings.TrimSpace(value)
	if key == "" || value == "" {
		return errors.New("kunci dan nilai pengaturan tidak boleh kosong")
	}

	if err := s.settingRepo.UpdateSetting(ctx, key, value); err != nil {
		return err
	}

	detail := fmt.Sprintf("Ubah pengaturan %s = %s", key, value)
	_ = s.userRepo.LogAktivitas(ctx, &actorID, "UBAH_PENGATURAN", "pengaturan", nil, detail)

	return nil
}
