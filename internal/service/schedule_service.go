package service

import (
	"context"
	"fmt"
	"time"

	"project_absensi_slip_gaji/internal/domain"
	"project_absensi_slip_gaji/internal/repository"
)

type ScheduleService struct {
	scheduleRepo *repository.ScheduleRepository
	workerRepo   *repository.WorkerRepository
	settingRepo  *repository.SettingRepository
	userRepo     *repository.UserRepository
	periodRepo   *repository.PeriodRepository
}

func NewScheduleService(
	scheduleRepo *repository.ScheduleRepository,
	workerRepo *repository.WorkerRepository,
	settingRepo *repository.SettingRepository,
	userRepo *repository.UserRepository,
	periodRepo *repository.PeriodRepository,
) *ScheduleService {
	return &ScheduleService{
		scheduleRepo: scheduleRepo,
		workerRepo:   workerRepo,
		settingRepo:  settingRepo,
		userRepo:     userRepo,
		periodRepo:   periodRepo,
	}
}

// GetMondayOfWeek mengembalikan tanggal hari Senin pada minggu dari tanggal acuan
func GetMondayOfWeek(t time.Time) time.Time {
	weekday := int(t.Weekday())
	// Go: Sunday = 0, Monday = 1, ..., Saturday = 6
	offset := (weekday + 6) % 7
	monday := t.AddDate(0, 0, -offset)
	return time.Date(monday.Year(), monday.Month(), monday.Day(), 0, 0, 0, 0, monday.Location())
}

func (s *ScheduleService) GetWeeklySchedule(ctx context.Context, refDate time.Time) (*domain.JadwalMingguan, error) {
	monday := GetMondayOfWeek(refDate)
	saturday := monday.AddDate(0, 0, 5)

	namaHariID := [...]string{"Senin", "Selasa", "Rabu", "Kamis", "Jumat", "Sabtu"}
	var hariList []domain.HariKolom

	for i := 0; i < 6; i++ {
		tgl := monday.AddDate(0, 0, i)
		isLibur, ket, _ := s.settingRepo.IsHoliday(ctx, tgl)
		hariList = append(hariList, domain.HariKolom{
			Tanggal:     tgl,
			TanggalStr:  tgl.Format("2006-01-02"),
			NamaHari:    namaHariID[i],
			IsHariLibur: isLibur,
			Keterangan:  ket,
		})
	}

	// Ambil semua pekerja aktif
	workers, err := s.workerRepo.GetAll(ctx, "", nil)
	if err != nil {
		return nil, fmt.Errorf("gagal memuat pekerja: %w", err)
	}

	// Filter pekerja yang aktif pada rentang minggu ini
	var activeWorkers []domain.Pekerja
	for _, w := range workers {
		if w.TglMulai.After(saturday) {
			continue
		}
		if w.TglBerhenti != nil && w.TglBerhenti.Before(monday) {
			continue
		}
		activeWorkers = append(activeWorkers, w)
	}

	// Ambil jadwal shift yang sudah ada
	existingSchedules, err := s.scheduleRepo.GetSchedulesBetween(ctx, monday, saturday)
	if err != nil {
		return nil, fmt.Errorf("gagal memuat jadwal shift: %w", err)
	}

	// Index jadwal per pekerja dan tanggal: [pekerjaID][YYYY-MM-DD] -> ShiftID
	schedMap := make(map[int]map[string]int)
	for _, sch := range existingSchedules {
		if _, ok := schedMap[sch.PekerjaID]; !ok {
			schedMap[sch.PekerjaID] = make(map[string]int)
		}
		schedMap[sch.PekerjaID][sch.Tanggal.Format("2006-01-02")] = sch.ShiftID
	}

	var rows []domain.PekerjaJadwalRow
	for _, w := range activeWorkers {
		row := domain.PekerjaJadwalRow{
			Pekerja: w,
			Shifts:  make(map[string]int),
		}
		if m, exists := schedMap[w.ID]; exists {
			row.Shifts = m
		}
		rows = append(rows, row)
	}

	// Ambil daftar shift
	shifts, err := s.settingRepo.GetAllShifts(ctx)
	if err != nil {
		return nil, fmt.Errorf("gagal memuat shift: %w", err)
	}

	return &domain.JadwalMingguan{
		TglSenin: monday,
		TglSabtu: saturday,
		HariList: hariList,
		Rows:     rows,
		Shifts:   shifts,
	}, nil
}

func (s *ScheduleService) SaveWeeklySchedule(ctx context.Context, actorID int, schedules []domain.JadwalShift) error {
	if len(schedules) == 0 {
		return nil
	}

	// Cek penguncian periode CLOSED
	if s.periodRepo != nil {
		for _, sch := range schedules {
			closed, err := s.periodRepo.IsClosedForWorkerDate(ctx, sch.PekerjaID, sch.Tanggal)
			if err != nil {
				return err
			}
			if closed {
				return ErrPeriodClosed
			}
		}
	}

	err := s.scheduleRepo.SaveSchedules(ctx, schedules)
	if err != nil {
		return fmt.Errorf("gagal menyimpan jadwal shift: %s", repository.FormatDBError(err))
	}

	// Reset status periode CALCULATED yang terpengaruh kembali ke OPEN (Section 5.9)
	if s.periodRepo != nil {
		for _, sch := range schedules {
			_ = s.periodRepo.ResetCalculatedPeriodForWorkerDate(ctx, sch.PekerjaID, sch.Tanggal)
		}
	}

	detail := fmt.Sprintf("Perbarui %d entri jadwal shift mingguan", len(schedules))
	_ = s.userRepo.LogAktivitas(ctx, &actorID, "UBAH_JADWAL", "jadwal_shift", nil, detail)

	return nil
}

func (s *ScheduleService) CopyPreviousWeekSchedule(ctx context.Context, actorID int, targetMonday time.Time) (int, error) {
	srcMonday := targetMonday.AddDate(0, 0, -7)

	copiedCount, err := s.scheduleRepo.CopyWeekSchedule(ctx, srcMonday, targetMonday)
	if err != nil {
		return 0, fmt.Errorf("gagal menyalin jadwal: %s", repository.FormatDBError(err))
	}

	// Reset status periode CALCULATED pada minggu target jika ada
	if s.periodRepo != nil && copiedCount > 0 {
		// Reset periode mingguan / bulanan yang mencakup rentang target
		for d := 0; d < 6; d++ {
			tgl := targetMonday.AddDate(0, 0, d)
			// Ambil periode berstatus CALCULATED pada tanggal tersebut
			_ = s.periodRepo.ResetCalculatedPeriodForWorkerDate(ctx, 1, tgl)
		}
	}

	detail := fmt.Sprintf("Salin %d jadwal shift dari minggu %s ke minggu %s",
		copiedCount, srcMonday.Format("02/01/2006"), targetMonday.Format("02/01/2006"))
	_ = s.userRepo.LogAktivitas(ctx, &actorID, "SALIN_JADWAL", "jadwal_shift", nil, detail)

	return copiedCount, nil
}

// GetNextMonthlyPeriodStart menghitung tanggal mulai periode bulanan berikutnya (default tanggal 16)
func GetNextMonthlyPeriodStart(now time.Time, startDay int) time.Time {
	if startDay <= 0 || startDay > 28 {
		startDay = 16
	}
	if now.Day() < startDay {
		return time.Date(now.Year(), now.Month(), startDay, 0, 0, 0, 0, now.Location())
	}
	nextMonth := now.AddDate(0, 1, 0)
	return time.Date(nextMonth.Year(), nextMonth.Month(), startDay, 0, 0, 0, 0, now.Location())
}

// ChangeWorkerShift menerapkan aturan pergantian shift:
// - Pekerja Harian: diterapkan mulai minggu depan (Senin depan)
// - Pekerja Bulanan: diterapkan mulai periode bulan depan
func (s *ScheduleService) ChangeWorkerShift(ctx context.Context, actorID int, pekerjaID int, newShiftID int) (string, error) {
	p, err := s.workerRepo.GetByID(ctx, pekerjaID)
	if err != nil || p == nil {
		return "", fmt.Errorf("pekerja tidak ditemukan: %w", err)
	}

	shifts, err := s.settingRepo.GetAllShifts(ctx)
	if err != nil {
		return "", err
	}
	var targetShift *domain.Shift
	for _, sh := range shifts {
		if sh.ID == newShiftID {
			targetShift = &sh
			break
		}
	}
	if targetShift == nil {
		return "", fmt.Errorf("shift yang dipilih (ID %d) tidak valid", newShiftID)
	}

	now := time.Now()
	var pemberitahuan string
	var schedules []domain.JadwalShift

	if p.Jenis == domain.JenisHarian {
		// Harian: Diterapkan minggu depan (mulai Senin berikutnya)
		nextMonday := GetMondayOfWeek(now).AddDate(0, 0, 7)
		for i := 0; i < 6; i++ {
			tgl := nextMonday.AddDate(0, 0, i)
			schedules = append(schedules, domain.JadwalShift{
				PekerjaID: p.ID,
				Tanggal:   tgl,
				ShiftID:   newShiftID,
			})
		}
		pemberitahuan = fmt.Sprintf("Pemberitahuan: Shift untuk pekerja harian %s (%s) telah diubah ke %s, dan akan diterapkan mulai minggu depan (Senin, %s).",
			p.Nama, p.Kode, targetShift.Nama, nextMonday.Format("02/01/2006"))
	} else {
		// Bulanan: Diterapkan pada periode bulan depan
		startDay := 16
		startDayStr, err := s.settingRepo.GetSetting(ctx, "periode_bulanan_mulai")
		if err == nil && startDayStr != "" {
			var val int
			if n, err := fmt.Sscanf(startDayStr, "%d", &val); err == nil && n == 1 && val > 0 && val <= 28 {
				startDay = val
			}
		}

		nextPeriodStart := GetNextMonthlyPeriodStart(now, startDay)
		// Alokasikan jadwal untuk 1 bulan penuh mulai nextPeriodStart (Senin s/d Sabtu)
		for i := 0; i < 31; i++ {
			tgl := nextPeriodStart.AddDate(0, 0, i)
			// Hanya hari kerja Senin s/d Sabtu
			if tgl.Weekday() != time.Sunday {
				schedules = append(schedules, domain.JadwalShift{
					PekerjaID: p.ID,
					Tanggal:   tgl,
					ShiftID:   newShiftID,
				})
			}
		}
		pemberitahuan = fmt.Sprintf("Pemberitahuan: Shift untuk pekerja bulanan %s (%s) telah diubah ke %s, dan akan diterapkan pada periode bulan depan (mulai tanggal %s).",
			p.Nama, p.Kode, targetShift.Nama, nextPeriodStart.Format("02/01/2006"))
	}

	if err := s.scheduleRepo.SaveSchedules(ctx, schedules); err != nil {
		return "", fmt.Errorf("gagal menyimpan perubahan jadwal shift: %w", err)
	}

	detail := fmt.Sprintf("Ubah shift pekerja %s (%s) ke %s", p.Nama, p.Kode, targetShift.Nama)
	_ = s.userRepo.LogAktivitas(ctx, &actorID, "UBAH_SHIFT", "jadwal_shift", nil, detail)

	return pemberitahuan, nil
}
