package service

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"time"

	"github.com/shopspring/decimal"
	"project_absensi_slip_gaji/internal/domain"
	"project_absensi_slip_gaji/internal/payroll"
	"project_absensi_slip_gaji/internal/repository"
)

var (
	ErrPeriodClosed             = errors.New("periode sudah ditutup (CLOSED), data tidak dapat diubah")
	ErrCalculateBeforeShiftEnd  = errors.New("shift siang hari ini belum selesai (belum lewat pukul 23:00)")
	ErrInvalidPeriodDate        = errors.New("tanggal selesai periode tidak boleh sebelum tanggal mulai")
)

type PeriodService struct {
	periodRepo  *repository.PeriodRepository
	workerRepo  *repository.WorkerRepository
	settingRepo *repository.SettingRepository
	cashRepo    *repository.CashAdvanceRepository
	userRepo    *repository.UserRepository
}

func NewPeriodService(
	periodRepo *repository.PeriodRepository,
	workerRepo *repository.WorkerRepository,
	settingRepo *repository.SettingRepository,
	cashRepo *repository.CashAdvanceRepository,
	userRepo *repository.UserRepository,
) *PeriodService {
	return &PeriodService{
		periodRepo:  periodRepo,
		workerRepo:  workerRepo,
		settingRepo: settingRepo,
		cashRepo:    cashRepo,
		userRepo:    userRepo,
	}
}

func (s *PeriodService) GetAllPeriods(ctx context.Context, filterStatus string) ([]domain.Periode, error) {
	return s.periodRepo.GetAll(ctx, filterStatus)
}

func (s *PeriodService) GetPeriodByID(ctx context.Context, id int) (*domain.Periode, error) {
	p, err := s.periodRepo.GetByID(ctx, id)
	if err != nil {
		return nil, err
	}
	if p == nil {
		return nil, errors.New("periode tidak ditemukan")
	}
	return p, nil
}

func (s *PeriodService) CreatePeriod(ctx context.Context, actorID int, jenis string, tglMulai, tglSelesai time.Time) error {
	if tglSelesai.Before(tglMulai) {
		return ErrInvalidPeriodDate
	}
	if jenis != "MINGGUAN" && jenis != "BULANAN" {
		return errors.New("jenis periode harus MINGGUAN atau BULANAN")
	}

	p := &domain.Periode{
		Jenis:      jenis,
		TglMulai:   tglMulai,
		TglSelesai: tglSelesai,
		Status:     "OPEN",
	}

	if err := s.periodRepo.Create(ctx, p); err != nil {
		return fmt.Errorf("gagal membuat periode: %s", repository.FormatDBError(err))
	}

	detail := fmt.Sprintf("Buat periode baru %s (%s s/d %s)", jenis, tglMulai.Format("02/01/2006"), tglSelesai.Format("02/01/2006"))
	entitasID := int64(p.ID)
	_ = s.userRepo.LogAktivitas(ctx, &actorID, "BUAT_PERIODE", "periode", &entitasID, detail)

	return nil
}

type PeriodPreview struct {
	Periode       domain.Periode
	Results       []domain.HasilGaji
	TotalPekerja  int
	TotalGajiPokok decimal.Decimal
	TotalLembur    decimal.Decimal
	TotalPotTerlambat decimal.Decimal
	TotalPotAlpa   decimal.Decimal
	TotalPotKasbon decimal.Decimal
	TotalKoreksi   decimal.Decimal
	TotalBersih    decimal.Decimal
	Anomalies     []string
}

func (s *PeriodService) GetPeriodPreview(ctx context.Context, periodID int) (*PeriodPreview, error) {
	p, err := s.GetPeriodByID(ctx, periodID)
	if err != nil {
		return nil, err
	}

	results, err := s.periodRepo.GetPayrollResults(ctx, periodID)
	if err != nil {
		return nil, err
	}

	anomalies, err := s.periodRepo.GetPeriodAnomalies(ctx, periodID)
	if err != nil {
		return nil, err
	}

	preview := &PeriodPreview{
		Periode:           *p,
		Results:           results,
		TotalPekerja:      len(results),
		TotalGajiPokok:    decimal.Zero,
		TotalLembur:       decimal.Zero,
		TotalPotTerlambat: decimal.Zero,
		TotalPotAlpa:      decimal.Zero,
		TotalPotKasbon:    decimal.Zero,
		TotalKoreksi:      decimal.Zero,
		TotalBersih:       decimal.Zero,
		Anomalies:         anomalies,
	}

	for _, r := range results {
		preview.TotalGajiPokok = preview.TotalGajiPokok.Add(r.GajiPokok)
		preview.TotalLembur = preview.TotalLembur.Add(r.Lembur)
		preview.TotalPotTerlambat = preview.TotalPotTerlambat.Add(r.PotTerlambat)
		preview.TotalPotAlpa = preview.TotalPotAlpa.Add(r.PotAlpa)
		preview.TotalPotKasbon = preview.TotalPotKasbon.Add(r.PotKasbon)
		preview.TotalKoreksi = preview.TotalKoreksi.Add(r.Koreksi)
		preview.TotalBersih = preview.TotalBersih.Add(r.Total)
	}

	return preview, nil
}

func (s *PeriodService) CalculatePayroll(ctx context.Context, actorID, periodID int, forceConfirm bool) error {
	p, err := s.GetPeriodByID(ctx, periodID)
	if err != nil {
		return err
	}
	if p.Status == "CLOSED" {
		return ErrPeriodClosed
	}

	// Aturan Section 5.1:
	// Jika tgl_selesai adalah hari ini dan jam server belum lewat 23.00, tampilkan peringatan kecuali dikonfirmasi
	now := time.Now()
	todayStr := now.Format("2006-01-02")
	if p.TglSelesai.Format("2006-01-02") == todayStr && now.Hour() < 23 && !forceConfirm {
		return ErrCalculateBeforeShiftEnd
	}

	// 1. Muat Pengaturan Sistem
	st := payroll.DefaultSettings()
	if v, _ := s.settingRepo.GetSetting(ctx, "toleransi_terlambat_mnt"); v != "" {
		if val, err := strconv.Atoi(v); err == nil {
			st.ToleransiTerlambatMnt = val
		}
	}
	if v, _ := s.settingRepo.GetSetting(ctx, "potongan_terlambat_jam"); v != "" {
		if val, err := decimal.NewFromString(v); err == nil {
			st.PotonganTerlambatJam = val
		}
	}
	if v, _ := s.settingRepo.GetSetting(ctx, "lembur_pembulatan_mnt"); v != "" {
		if val, err := strconv.Atoi(v); err == nil {
			st.LemburPembulatanMnt = val
		}
	}
	if v, _ := s.settingRepo.GetSetting(ctx, "lembur_faktor_jam_1"); v != "" {
		if val, err := decimal.NewFromString(v); err == nil {
			st.LemburFaktorJam1 = val
		}
	}
	if v, _ := s.settingRepo.GetSetting(ctx, "lembur_faktor_berikut"); v != "" {
		if val, err := decimal.NewFromString(v); err == nil {
			st.LemburFaktorBerikut = val
		}
	}
	if v, _ := s.settingRepo.GetSetting(ctx, "jam_per_hari"); v != "" {
		if val, err := decimal.NewFromString(v); err == nil {
			st.JamPerHari = val
		}
	}
	if v, _ := s.settingRepo.GetSetting(ctx, "jam_per_bulan"); v != "" {
		if val, err := decimal.NewFromString(v); err == nil {
			st.JamPerBulan = val
		}
	}
	if v, _ := s.settingRepo.GetSetting(ctx, "kasbon_maks_persen"); v != "" {
		if val, err := decimal.NewFromString(v); err == nil {
			st.KasbonMaksPersen = val
		}
	}
	if v, _ := s.settingRepo.GetSetting(ctx, "kasbon_basis_harian"); v != "" {
		st.KasbonBasisHarian = v
	}

	// 2. Muat Hari Libur
	holidays, err := s.settingRepo.GetAllHolidays(ctx, 0)
	if err != nil {
		return err
	}
	holidayMap := make(map[string]bool)
	for _, h := range holidays {
		holidayMap[h.Tanggal.Format("2006-01-02")] = true
	}

	// 3. Muat Shift
	shifts, err := s.settingRepo.GetAllShifts(ctx)
	if err != nil {
		return err
	}
	shiftMap := make(map[int]domain.Shift)
	for _, sh := range shifts {
		shiftMap[sh.ID] = sh
	}

	// 4. Muat Pekerja untuk Periode Ini
	workers, err := s.periodRepo.GetWorkersForPeriod(ctx, p.Jenis, p.TglMulai, p.TglSelesai)
	if err != nil {
		return err
	}

	// 5. Muat Seluruh Absensi pada Periode Ini
	attendances, err := s.periodRepo.GetAttendancesForPeriod(ctx, periodID)
	if err != nil {
		return err
	}
	attendancesByWorker := make(map[int][]domain.Absensi)
	for _, a := range attendances {
		attendancesByWorker[a.PekerjaID] = append(attendancesByWorker[a.PekerjaID], a)
	}

	// 6. Muat Koreksi yang Diterapkan pada Periode Ini
	corrections, err := s.periodRepo.GetCorrectionsForPeriod(ctx, periodID)
	if err != nil {
		return err
	}
	correctionsByWorker := make(map[int][]payroll.KoreksiItem)
	for _, c := range corrections {
		correctionsByWorker[c.PekerjaID] = append(correctionsByWorker[c.PekerjaID], payroll.KoreksiItem{
			ID:        c.ID,
			AbsensiID: c.AbsensiID,
			Selisih:   c.Selisih,
			Alasan:    c.Alasan,
		})
	}

	// 7. Jalankan Mesin Perhitungan untuk Setiap Pekerja
	var workerOutputs []repository.PayrollWorkerOutput

	for _, w := range workers {
		riwayat, err := s.workerRepo.GetWageHistory(ctx, w.ID)
		if err != nil {
			return err
		}

		// Ambil kasbon aktif belum lunas per tgl_selesai periode
		kasbonItems, err := s.cashRepo.GetUnpaidKasbonForPeriod(ctx, w.ID, p.TglSelesai)
		if err != nil {
			return err
		}

		input := payroll.HitungInput{
			Pekerja:     w,
			RiwayatUpah: riwayat,
			Periode:     *p,
			Absensi:     attendancesByWorker[w.ID],
			HariLibur:   holidayMap,
			Shifts:      shiftMap,
			KasbonList:  kasbonItems,
			KoreksiList: correctionsByWorker[w.ID],
			Settings:    st,
		}

		out := payroll.HitungGajiPekerja(input)

		workerOutputs = append(workerOutputs, repository.PayrollWorkerOutput{
			HasilGaji:      out.HasilGaji,
			Rincian:        out.Rincian,
			PotonganKasbon: out.PotonganKasbon,
		})
	}

	// 8. Simpan ke Database dalam SATU Transaksi (Section 5.9)
	err = s.periodRepo.SavePayrollResultsTransaction(ctx, periodID, workerOutputs)
	if err != nil {
		return fmt.Errorf("gagal menyimpan hasil hitung: %s", repository.FormatDBError(err))
	}

	// 9. Catat Audit Log
	detail := fmt.Sprintf("Hitung gaji periode %s (%s s/d %s): %d pekerja dihitung",
		p.Jenis, p.TglMulai.Format("02/01/2006"), p.TglSelesai.Format("02/01/2006"), len(workers))
	entitasID := int64(periodID)
	_ = s.userRepo.LogAktivitas(ctx, &actorID, "HITUNG", "periode", &entitasID, detail)

	return nil
}

// AjukanTutup mengajukan penutupan periode penggajian (dilakukan oleh ADMIN pada status CALCULATED)
func (s *PeriodService) AjukanTutup(ctx context.Context, actorID, periodID int) error {
	p, err := s.GetPeriodByID(ctx, periodID)
	if err != nil {
		return err
	}
	if p.Status == "CLOSED" {
		return ErrPeriodClosed
	}
	if p.Status != "CALCULATED" {
		return errors.New("hanya periode berstatus CALCULATED yang dapat diajukan untuk ditutup")
	}

	if err := s.periodRepo.AjukanTutup(ctx, periodID, actorID); err != nil {
		return fmt.Errorf("gagal mengajukan penutupan periode: %s", repository.FormatDBError(err))
	}

	detail := fmt.Sprintf("Ajukan penutupan periode #%d (%s %s s/d %s)",
		periodID, p.Jenis, p.TglMulai.Format("02/01/2006"), p.TglSelesai.Format("02/01/2006"))
	entitasID := int64(periodID)
	_ = s.userRepo.LogAktivitas(ctx, &actorID, "AJUKAN_TUTUP", "periode", &entitasID, detail)

	return nil
}

// SetujuiDanTutup menyetujui dan menutup periode penggajian secara permanen (dilakukan oleh PEMILIK pada status CALCULATED)
func (s *PeriodService) SetujuiDanTutup(ctx context.Context, actorID, periodID int) error {
	p, err := s.GetPeriodByID(ctx, periodID)
	if err != nil {
		return err
	}
	if p.Status == "CLOSED" {
		return ErrPeriodClosed
	}
	if p.Status != "CALCULATED" {
		return errors.New("hanya periode berstatus CALCULATED yang dapat disetujui dan ditutup")
	}

	if err := s.periodRepo.SetujuiDanTutup(ctx, periodID, actorID); err != nil {
		return fmt.Errorf("gagal menutup periode: %s", repository.FormatDBError(err))
	}

	detail := fmt.Sprintf("Setujui dan tutup periode #%d (%s %s s/d %s)",
		periodID, p.Jenis, p.TglMulai.Format("02/01/2006"), p.TglSelesai.Format("02/01/2006"))
	entitasID := int64(periodID)
	_ = s.userRepo.LogAktivitas(ctx, &actorID, "TUTUP_PERIODE", "periode", &entitasID, detail)

	return nil
}

// ClosePeriod mempertahankan kompatibilitas pemanggilan sebelumnya
func (s *PeriodService) ClosePeriod(ctx context.Context, actorID, periodID int) error {
	return s.SetujuiDanTutup(ctx, actorID, periodID)
}
