package service

import (
	"context"
	"errors"
	"fmt"
	"sort"
	"strings"
	"time"

	"project_absensi_slip_gaji/internal/domain"
	"project_absensi_slip_gaji/internal/repository"
)

var (
	ErrSundayNotWorkingDay = errors.New("hari Minggu bukan hari kerja, absensi tidak dapat dicatat")
	ErrHolidayNotWorkingDay = errors.New("tanggal merah / hari libur nasional bukan hari kerja")
	ErrPeriodNotFound       = errors.New("periode penggajian belum dibuat untuk tanggal ini")
	ErrInvalidAttendanceTime = errors.New("jam keluar harus lebih besar dari jam masuk")
)

type AttendanceService struct {
	attendanceRepo *repository.AttendanceRepository
	workerRepo     *repository.WorkerRepository
	settingRepo    *repository.SettingRepository
	userRepo       *repository.UserRepository
	periodRepo     *repository.PeriodRepository
}

func NewAttendanceService(
	attendanceRepo *repository.AttendanceRepository,
	workerRepo *repository.WorkerRepository,
	settingRepo *repository.SettingRepository,
	userRepo *repository.UserRepository,
	periodRepo *repository.PeriodRepository,
) *AttendanceService {
	return &AttendanceService{
		attendanceRepo: attendanceRepo,
		workerRepo:     workerRepo,
		settingRepo:    settingRepo,
		userRepo:       userRepo,
		periodRepo:     periodRepo,
	}
}

type AttendanceInputItem struct {
	PekerjaID   int
	ShiftID     int
	Status      domain.StatusAbsensi
	JamMasuk    *time.Time
	JamKeluar   *time.Time
	IsTerlambat bool
	JamLembur   float64
	Catatan     string
}

func (s *AttendanceService) GetAttendanceSheet(ctx context.Context, date time.Time) (*domain.HalamanAbsensi, error) {
	dateOnly := time.Date(date.Year(), date.Month(), date.Day(), 0, 0, 0, 0, date.Location())
	namaHariID := [...]string{"Minggu", "Senin", "Selasa", "Rabu", "Kamis", "Jumat", "Sabtu"}

	sheet := &domain.HalamanAbsensi{
		Tanggal:    dateOnly,
		TanggalStr: dateOnly.Format("2006-01-02"),
		NamaHari:   namaHariID[dateOnly.Weekday()],
	}

	// 1. Cek Hari Minggu
	if dateOnly.Weekday() == time.Sunday {
		sheet.IsSunday = true
		return sheet, nil
	}

	// 2. Cek Tanggal Merah / Hari Libur
	isHoliday, ket, err := s.settingRepo.IsHoliday(ctx, dateOnly)
	if err != nil {
		return nil, fmt.Errorf("gagal cek hari libur: %w", err)
	}
	if isHoliday {
		sheet.IsHoliday = true
		sheet.HolidayKeterangan = ket
		return sheet, nil
	}

	// 3. Ambil Periode untuk Harian dan Bulanan
	periodeHarian, _ := s.attendanceRepo.GetPeriodForWorker(ctx, "HARIAN", dateOnly)
	periodeBulanan, _ := s.attendanceRepo.GetPeriodForWorker(ctx, "BULANAN", dateOnly)
	sheet.PeriodeHarian = periodeHarian
	sheet.PeriodeBulanan = periodeBulanan

	if (periodeHarian != nil && periodeHarian.Status == "CLOSED") &&
		(periodeBulanan != nil && periodeBulanan.Status == "CLOSED") {
		sheet.IsClosed = true
		sheet.ClosedPeriodText = "Periode pada tanggal ini sudah ditutup (CLOSED). Data absensi hanya dapat dilihat (read-only)."
	}

	// 4. Ambil Shift dan Jadwal Shift
	shifts, err := s.settingRepo.GetAllShifts(ctx)
	if err != nil {
		return nil, fmt.Errorf("gagal memuat daftar shift: %w", err)
	}
	sheet.Shifts = shifts

	schedMap, err := s.attendanceRepo.GetSchedulesByDate(ctx, dateOnly)
	if err != nil {
		return nil, fmt.Errorf("gagal memuat jadwal shift hari ini: %w", err)
	}

	// 5. Ambil Semua Pekerja Aktif
	workers, err := s.workerRepo.GetAll(ctx, "", nil)
	if err != nil {
		return nil, fmt.Errorf("gagal memuat pekerja: %w", err)
	}

	var activeWorkers []domain.Pekerja
	for _, w := range workers {
		if w.TglMulai.After(dateOnly) {
			continue
		}
		if w.TglBerhenti != nil && w.TglBerhenti.Before(dateOnly) {
			continue
		}
		activeWorkers = append(activeWorkers, w)
	}

	// 6. Urutkan pekerja: yang memiliki jadwal hari ini ditampilkan lebih dahulu
	sort.SliceStable(activeWorkers, func(i, j int) bool {
		_, hasSchedI := schedMap[activeWorkers[i].ID]
		_, hasSchedJ := schedMap[activeWorkers[j].ID]
		if hasSchedI && !hasSchedJ {
			return true
		}
		if !hasSchedI && hasSchedJ {
			return false
		}
		return activeWorkers[i].Kode < activeWorkers[j].Kode
	})

	// 7. Ambil Absensi yang Sudah Tercatat
	existingAbsensi, err := s.attendanceRepo.GetAttendanceByDate(ctx, dateOnly)
	if err != nil {
		return nil, fmt.Errorf("gagal memuat absensi: %w", err)
	}
	absMap := make(map[int]domain.Absensi)
	for _, a := range existingAbsensi {
		absMap[a.PekerjaID] = a
	}

	// 8. Bentuk Baris Input
	for _, w := range activeWorkers {
		row := domain.AbsensiRowItem{
			Pekerja: w,
		}
		if sID, has := schedMap[w.ID]; has {
			row.HasJadwal = true
			row.ScheduledShiftID = sID
		}

		if a, has := absMap[w.ID]; has {
			row.Absensi = &a
			row.IsTerlambat = a.MenitTerlambat > 15
			isJanggal, alasan := CheckAttendanceAnomaly(a.Status, a.JamMasuk, a.JamKeluar)
			row.IsJanggal = isJanggal
			row.JanggalAlasan = alasan
		}

		sheet.Rows = append(sheet.Rows, row)
	}

	return sheet, nil
}

// CheckAttendanceAnomaly mendeteksi data janggal (Section 5.3a):
// Status HADIR tanpa jam masuk, tanpa jam keluar, atau durasi lebih dari 16 jam (960 menit).
func CheckAttendanceAnomaly(status domain.StatusAbsensi, jamMasuk, jamKeluar *time.Time) (bool, string) {
	if status != domain.StatusHadir {
		return false, ""
	}
	if jamMasuk == nil && jamKeluar == nil {
		return true, "Status HADIR tanpa jam masuk dan jam keluar"
	}
	if jamMasuk == nil {
		return true, "Status HADIR tanpa jam masuk"
	}
	if jamKeluar == nil {
		return true, "Status HADIR tanpa jam keluar (lembur dihitung 0)"
	}
	durasiMenit := jamKeluar.Sub(*jamMasuk).Minutes()
	if durasiMenit > 960 {
		return true, fmt.Sprintf("Durasi kerja janggal: %.0f jam (>16 jam)", durasiMenit/60)
	}
	return false, ""
}

// CalculateLateness menghitung menit keterlambatan (Section 5.4):
// menit_terlambat = floor((jam_masuk - jam_mulai_shift) / 60s), minimum 0.
// Datang lebih awal tidak dihitung.
func CalculateLateness(shift domain.Shift, tanggal time.Time, jamMasuk *time.Time) int {
	if jamMasuk == nil {
		return 0
	}

	// Bentuk datetime shift start
	shiftStartTime, err := time.Parse("15:04:05", shift.JamMulai)
	if err != nil {
		shiftStartTime, _ = time.Parse("15:04", shift.JamMulai)
	}
	shiftStart := time.Date(
		tanggal.Year(), tanggal.Month(), tanggal.Day(),
		shiftStartTime.Hour(), shiftStartTime.Minute(), shiftStartTime.Second(),
		0, jamMasuk.Location(),
	)

	if jamMasuk.Before(shiftStart) {
		return 0
	}

	diffSeconds := int(jamMasuk.Sub(shiftStart).Seconds())
	if diffSeconds <= 0 {
		return 0
	}
	return diffSeconds / 60
}

// CalculateOvertime menghitung menit lembur (Section 5.5):
// menit_lembur = floor((jam_keluar - jam_akhir_shift) / 60s), hanya jika status HADIR.
func CalculateOvertime(shift domain.Shift, tanggal time.Time, jamKeluar *time.Time, status domain.StatusAbsensi) int {
	if status != domain.StatusHadir || jamKeluar == nil {
		return 0
	}

	shiftStartTime, _ := time.Parse("15:04:05", shift.JamMulai)
	if shiftStartTime.IsZero() {
		shiftStartTime, _ = time.Parse("15:04", shift.JamMulai)
	}
	shiftEndTime, _ := time.Parse("15:04:05", shift.JamSelesai)
	if shiftEndTime.IsZero() {
		shiftEndTime, _ = time.Parse("15:04", shift.JamSelesai)
	}

	// Jika jam selesai < jam mulai (misal shift malam), shift end ada di hari berikutnya
	shiftEndDay := tanggal.Day()
	if shiftEndTime.Before(shiftStartTime) {
		shiftEndDay++
	}

	shiftEnd := time.Date(
		tanggal.Year(), tanggal.Month(), shiftEndDay,
		shiftEndTime.Hour(), shiftEndTime.Minute(), shiftEndTime.Second(),
		0, jamKeluar.Location(),
	)

	if !jamKeluar.After(shiftEnd) {
		return 0
	}

	diffSeconds := int(jamKeluar.Sub(shiftEnd).Seconds())
	if diffSeconds <= 0 {
		return 0
	}
	return diffSeconds / 60
}

func (s *AttendanceService) SaveBatchAttendance(ctx context.Context, actorID int, date time.Time, items []AttendanceInputItem) error {
	dateOnly := time.Date(date.Year(), date.Month(), date.Day(), 0, 0, 0, 0, date.Location())

	// Validasi hari libur / minggu
	if dateOnly.Weekday() == time.Sunday {
		return ErrSundayNotWorkingDay
	}
	isHoliday, _, err := s.settingRepo.IsHoliday(ctx, dateOnly)
	if err != nil {
		return err
	}
	if isHoliday {
		return ErrHolidayNotWorkingDay
	}

	// Cache shift untuk perhitungan cepat
	shifts, err := s.settingRepo.GetAllShifts(ctx)
	if err != nil {
		return err
	}
	shiftMap := make(map[int]domain.Shift)
	for _, sh := range shifts {
		shiftMap[sh.ID] = sh
	}

	// Cache jadwal shift hari ini
	schedMap, _ := s.attendanceRepo.GetSchedulesByDate(ctx, dateOnly)

	// Cache periode harian & bulanan
	periodeHarian, err := s.attendanceRepo.GetPeriodForWorker(ctx, "HARIAN", dateOnly)
	if err != nil {
		return err
	}
	periodeBulanan, err := s.attendanceRepo.GetPeriodForWorker(ctx, "BULANAN", dateOnly)
	if err != nil {
		return err
	}

	var records []domain.Absensi
	for _, item := range items {
		// Abaikan baris yang statusnya kosong
		if strings.TrimSpace(string(item.Status)) == "" {
			continue
		}

		// Pekerja yang belum memiliki jadwal pada tanggal ini tidak dapat diabsen
		schedID, hasSched := schedMap[item.PekerjaID]
		if !hasSched {
			continue
		}

		// Selalu gunakan shift dari jadwal yang telah ditetapkan
		if schedID > 0 {
			item.ShiftID = schedID
		}

		p, err := s.workerRepo.GetByID(ctx, item.PekerjaID)
		if err != nil || p == nil {
			continue
		}

		shift, hasShift := shiftMap[item.ShiftID]
		if !hasShift && len(shifts) > 0 {
			shift = shifts[0]
			item.ShiftID = shift.ID
		}

		if item.Status == domain.StatusHadir {
			if item.JamMasuk == nil {
				jm, jk := GetShiftDefaultTimes(shift, dateOnly)
				if item.IsTerlambat {
					jm = jm.Add(16 * time.Minute)
				}
				item.JamMasuk = &jm

				if item.JamLembur > 0 {
					durasiLembur := time.Duration(item.JamLembur * float64(time.Hour))
					jk = jk.Add(durasiLembur)
				}
				item.JamKeluar = &jk
			}
		} else {
			item.JamMasuk = nil
			item.JamKeluar = nil
		}

		// Validasi jam keluar > jam masuk
		if item.JamMasuk != nil && item.JamKeluar != nil {
			if !item.JamKeluar.After(*item.JamMasuk) {
				return fmt.Errorf("%w pada pekerja %s (%s)", ErrInvalidAttendanceTime, p.Nama, p.Kode)
			}
		}

		// Cari periode_id
		var targetPeriod *domain.Periode
		if p.Jenis == domain.JenisHarian {
			targetPeriod = periodeHarian
		} else {
			targetPeriod = periodeBulanan
		}
		if targetPeriod == nil {
			return fmt.Errorf("periode penggajian untuk pekerja %s (%s) belum dibuka pada tanggal %s. Silakan buat periode terlebih dahulu.",
				p.Nama, p.Jenis, dateOnly.Format("02/01/2006"))
		}
		if targetPeriod.Status == "CLOSED" {
			return ErrPeriodClosed
		}
		if s.periodRepo != nil && targetPeriod.Status == "CALCULATED" {
			_ = s.periodRepo.ResetCalculatedPeriod(ctx, targetPeriod.ID)
		}

		menitTerlambat := 0
		menitLembur := 0
		if item.Status == domain.StatusHadir {
			menitTerlambat = CalculateLateness(shift, dateOnly, item.JamMasuk)
			menitLembur = CalculateOvertime(shift, dateOnly, item.JamKeluar, item.Status)
		}

		records = append(records, domain.Absensi{
			PekerjaID:      item.PekerjaID,
			Tanggal:        dateOnly,
			ShiftID:        item.ShiftID,
			PeriodeID:      targetPeriod.ID,
			Status:         item.Status,
			JamMasuk:       item.JamMasuk,
			JamKeluar:      item.JamKeluar,
			MenitTerlambat: menitTerlambat,
			MenitLembur:    menitLembur,
			Catatan:        item.Catatan,
		})
	}

	if len(records) == 0 {
		return nil
	}

	err = s.attendanceRepo.SaveBatch(ctx, records)
	if err != nil {
		return fmt.Errorf("gagal menyimpan absensi: %s", repository.FormatDBError(err))
	}

	detail := fmt.Sprintf("Input absensi massal tanggal %s: %d baris disimpan", dateOnly.Format("02/01/2006"), len(records))
	_ = s.userRepo.LogAktivitas(ctx, &actorID, "ABSEN_MANUAL", "absensi", nil, detail)

	return nil
}

// GetShiftDefaultTimes menghasilkan jam masuk dan keluar standar shift pada tanggal tertentu
func GetShiftDefaultTimes(shift domain.Shift, tanggal time.Time) (time.Time, time.Time) {
	shiftStartTime, _ := time.Parse("15:04:05", shift.JamMulai)
	if shiftStartTime.IsZero() {
		shiftStartTime, _ = time.Parse("15:04", shift.JamMulai)
	}
	shiftEndTime, _ := time.Parse("15:04:05", shift.JamSelesai)
	if shiftEndTime.IsZero() {
		shiftEndTime, _ = time.Parse("15:04", shift.JamSelesai)
	}

	shiftEndDay := tanggal.Day()
	if shiftEndTime.Before(shiftStartTime) {
		shiftEndDay++
	}

	masuk := time.Date(
		tanggal.Year(), tanggal.Month(), tanggal.Day(),
		shiftStartTime.Hour(), shiftStartTime.Minute(), shiftStartTime.Second(),
		0, tanggal.Location(),
	)
	keluar := time.Date(
		tanggal.Year(), tanggal.Month(), shiftEndDay,
		shiftEndTime.Hour(), shiftEndTime.Minute(), shiftEndTime.Second(),
		0, tanggal.Location(),
	)
	return masuk, keluar
}

func (s *AttendanceService) ApplyStatusToSelected(
	ctx context.Context, actorID int, date time.Time, workerIDs []int, status domain.StatusAbsensi,
) error {
	if len(workerIDs) == 0 {
		return errors.New("tidak ada pekerja yang dipilih")
	}

	dateOnly := time.Date(date.Year(), date.Month(), date.Day(), 0, 0, 0, 0, date.Location())
	schedMap, _ := s.attendanceRepo.GetSchedulesByDate(ctx, dateOnly)
	shifts, _ := s.settingRepo.GetAllShifts(ctx)
	shiftMap := make(map[int]domain.Shift)
	for _, sh := range shifts {
		shiftMap[sh.ID] = sh
	}

	var items []AttendanceInputItem
	for _, id := range workerIDs {
		sID, ok := schedMap[id]
		if !ok {
			// Lewati pekerja yang belum memiliki jadwal shift hari ini
			continue
		}
		shiftID := sID

		var jamMasuk, jamKeluar *time.Time
		if status == domain.StatusHadir {
			sh, ok := shiftMap[shiftID]
			if !ok && len(shifts) > 0 {
				sh = shifts[0]
			}
			jm, jk := GetShiftDefaultTimes(sh, dateOnly)
			jamMasuk = &jm
			jamKeluar = &jk
		}

		items = append(items, AttendanceInputItem{
			PekerjaID: id,
			ShiftID:   shiftID,
			Status:    status,
			JamMasuk:  jamMasuk,
			JamKeluar: jamKeluar,
		})
	}

	return s.SaveBatchAttendance(ctx, actorID, date, items)
}
