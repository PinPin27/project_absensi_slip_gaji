package service

import (
	"context"
	"database/sql"
	"strings"
	"testing"
	"time"

	"project_absensi_slip_gaji/internal/config"
	"project_absensi_slip_gaji/internal/domain"
	"project_absensi_slip_gaji/internal/repository"
)

func TestPeriodService_AjukanDanSetujuiTutup_Integration(t *testing.T) {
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
	attendanceRepo := repository.NewAttendanceRepository(db)

	periodSvc := NewPeriodService(periodRepo, workerRepo, settingRepo, cashRepo, userRepo)
	attendanceSvc := NewAttendanceService(attendanceRepo, workerRepo, settingRepo, userRepo, periodRepo)

	// Buat periode dummy khusus pengujian agar tidak merusak data utama
	// Gunakan tanggal yang selalu lebih besar dari periode yang sudah ada di database
	var maxTgl sql.NullTime
	_ = db.QueryRowContext(ctx, "SELECT MAX(tgl_selesai) FROM periode").Scan(&maxTgl)
	baseDate := time.Date(2035, 1, 1, 0, 0, 0, 0, time.UTC)
	if maxTgl.Valid && maxTgl.Time.After(baseDate) {
		baseDate = maxTgl.Time.AddDate(0, 0, 7)
	}
	tglMulai := baseDate
	tglSelesai := tglMulai.AddDate(0, 0, 5)

	err = periodSvc.CreatePeriod(ctx, 1, "MINGGUAN", tglMulai, tglSelesai)
	if err != nil {
		t.Fatalf("Gagal membuat periode uji coba: %v", err)
	}

	// Ambil ID periode yang baru dibuat
	var testPeriodID int
	err = db.QueryRowContext(ctx, "SELECT id FROM periode WHERE jenis = 'MINGGUAN' AND tgl_mulai = ?", tglMulai.Format("2006-01-02")).Scan(&testPeriodID)
	if err != nil {
		t.Fatalf("Gagal mengambil ID periode uji coba: %v", err)
	}

	defer func() {
		// Bersihkan setelah tes
		_, _ = db.ExecContext(ctx, "DELETE FROM hasil_gaji WHERE periode_id = ?", testPeriodID)
		_, _ = db.ExecContext(ctx, "UPDATE periode SET status = 'OPEN' WHERE id = ?", testPeriodID)
		_, _ = db.ExecContext(ctx, "DELETE FROM absensi WHERE periode_id = ?", testPeriodID)
		_, _ = db.ExecContext(ctx, "DELETE FROM periode WHERE id = ?", testPeriodID)
	}()

	// 1. Status awal harus OPEN: AjukanTutup harus ditolak
	err = periodSvc.AjukanTutup(ctx, 1, testPeriodID)
	if err == nil {
		t.Errorf("AjukanTutup pada status OPEN seharusnya ditolak")
	}

	// 2. Ubah status ke CALCULATED
	_, err = db.ExecContext(ctx, "UPDATE periode SET status = 'CALCULATED' WHERE id = ?", testPeriodID)
	if err != nil {
		t.Fatalf("Gagal set status CALCULATED: %v", err)
	}

	// 3. AjukanTutup oleh ADMIN (user ID 1) -> harus berhasil
	err = periodSvc.AjukanTutup(ctx, 1, testPeriodID)
	if err != nil {
		t.Fatalf("AjukanTutup gagal: %v", err)
	}

	pAfterAjukan, err := periodSvc.GetPeriodByID(ctx, testPeriodID)
	if err != nil {
		t.Fatalf("Gagal ambil periode: %v", err)
	}
	if pAfterAjukan.DiajukanOleh == nil || *pAfterAjukan.DiajukanOleh != 1 {
		t.Errorf("diajukan_oleh tidak tersimpan dengan benar")
	}
	if pAfterAjukan.DiajukanPada == nil {
		t.Errorf("diajukan_pada tidak boleh nil")
	}

	// 4. SetujuiDanTutup oleh PEMILIK (user ID 2) -> harus berhasil dan status jadi CLOSED
	err = periodSvc.SetujuiDanTutup(ctx, 2, testPeriodID)
	if err != nil {
		t.Fatalf("SetujuiDanTutup gagal: %v", err)
	}

	pClosed, err := periodSvc.GetPeriodByID(ctx, testPeriodID)
	if err != nil {
		t.Fatalf("Gagal ambil periode: %v", err)
	}
	if pClosed.Status != "CLOSED" {
		t.Errorf("Status periode harus CLOSED, dapat: %s", pClosed.Status)
	}
	if pClosed.DitutupOleh == nil || *pClosed.DitutupOleh != 2 {
		t.Errorf("ditutup_oleh tidak tersimpan dengan benar")
	}
	if pClosed.DitutupPada == nil {
		t.Errorf("ditutup_pada tidak boleh nil")
	}

	// 5. Coba hitung ulang pada periode CLOSED -> harus ditolak oleh service
	err = periodSvc.CalculatePayroll(ctx, 1, testPeriodID, true)
	if err != ErrPeriodClosed {
		t.Errorf("CalculatePayroll pada periode CLOSED harus mengembalikan ErrPeriodClosed, dapat: %v", err)
	}

	// =====================================================================
	// TEST INTEGRASI (Bagian 6 Spesifikasi):
	// "setelah periode CLOSED, perubahan absensi ditolak (oleh service dan oleh trigger database)"
	// =====================================================================

	// A. Penolakan oleh SERVICE
	err = attendanceSvc.SaveBatchAttendance(ctx, 1, tglMulai, []AttendanceInputItem{
		{
			PekerjaID: 1,
			ShiftID:   1,
			Status:    domain.StatusHadir,
		},
	})
	if err != ErrPeriodClosed {
		t.Errorf("Service attendance harus menolak penyimpanan absensi pada periode CLOSED dengan ErrPeriodClosed, tapi dapat: %v", err)
	}

	// B. Penolakan langsung oleh DATABASE TRIGGER
	// Bypass service dan lakukan query SQL INSERT langsung ke tabel absensi
	_, errTriggerInsert := db.ExecContext(ctx, `
		INSERT INTO absensi (pekerja_id, tanggal, shift_id, periode_id, status)
		VALUES (1, ?, 1, ?, 'HADIR')
	`, tglMulai.Format("2006-01-02"), testPeriodID)

	if errTriggerInsert == nil {
		t.Errorf("Trigger database trg_absensi_insert harus menolak INSERT absensi pada periode CLOSED!")
	} else {
		isTrg := repository.IsTriggerError(errTriggerInsert) || strings.Contains(errTriggerInsert.Error(), "Periode sudah ditutup")
		if !isTrg {
			t.Errorf("Error insert harus berasal dari trigger penolakan periode tertutup: %v", errTriggerInsert)
		} else {
			t.Logf("✓ Trigger database berhasil menolak perubahan absensi: %s", repository.FormatDBError(errTriggerInsert))
		}
	}

	// Masukkan satu absensi saat periode masih CALCULATED/OPEN sebelum ditutup
	// Buat periode kedua untuk tes update pada periode CLOSED
	tglMulai2 := tglSelesai.AddDate(0, 0, 7)
	tglSelesai2 := tglMulai2.AddDate(0, 0, 5)

	resP2, err := db.ExecContext(ctx, "INSERT INTO periode (jenis, tgl_mulai, tgl_selesai, status) VALUES ('MINGGUAN', ?, ?, 'OPEN')",
		tglMulai2.Format("2006-01-02"), tglSelesai2.Format("2006-01-02"))
	if err != nil {
		t.Fatalf("Gagal buat periode 2: %v", err)
	}
	p2ID, _ := resP2.LastInsertId()

	// Masukkan absensi saat masih OPEN
	_, err = db.ExecContext(ctx, `
		INSERT INTO absensi (pekerja_id, tanggal, shift_id, periode_id, status)
		VALUES (1, ?, 1, ?, 'HADIR')
	`, tglMulai2.Format("2006-01-02"), p2ID)
	if err != nil {
		t.Fatalf("Gagal insert absensi periode 2: %v", err)
	}

	// Sekarang tutup periode 2 menjadi CLOSED
	_, err = db.ExecContext(ctx, "UPDATE periode SET status = 'CLOSED', ditutup_pada = NOW() WHERE id = ?", p2ID)
	if err != nil {
		t.Fatalf("Gagal tutup periode 2: %v", err)
	}

	defer func() {
		_, _ = db.ExecContext(ctx, "UPDATE periode SET status = 'OPEN' WHERE id = ?", p2ID)
		_, _ = db.ExecContext(ctx, "DELETE FROM absensi WHERE periode_id = ?", p2ID)
		_, _ = db.ExecContext(ctx, "DELETE FROM periode WHERE id = ?", p2ID)
	}()

	// C. Penolakan langsung oleh DATABASE TRIGGER pada UPDATE absensi saat periode CLOSED
	_, errTriggerUpdate := db.ExecContext(ctx, `
		UPDATE absensi SET catatan = 'perubahan dilarang' WHERE pekerja_id = 1 AND tanggal = ?
	`, tglMulai2.Format("2006-01-02"))

	if errTriggerUpdate == nil {
		t.Errorf("Trigger database trg_absensi_update harus menolak UPDATE absensi pada periode CLOSED!")
	} else {
		isTrg := repository.IsTriggerError(errTriggerUpdate) || strings.Contains(errTriggerUpdate.Error(), "Periode sudah ditutup")
		if !isTrg {
			t.Errorf("Error update harus berasal dari trigger penolakan periode tertutup: %v", errTriggerUpdate)
		} else {
			t.Logf("✓ Trigger database berhasil menolak update absensi: %s", repository.FormatDBError(errTriggerUpdate))
		}
	}
}
