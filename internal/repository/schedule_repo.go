package repository

import (
	"context"
	"database/sql"
	"fmt"
	"time"

	"project_absensi_slip_gaji/internal/domain"
)

type ScheduleRepository struct {
	db *sql.DB
}

func NewScheduleRepository(db *sql.DB) *ScheduleRepository {
	return &ScheduleRepository{db: db}
}

func (r *ScheduleRepository) GetSchedulesBetween(ctx context.Context, start, end time.Time) ([]domain.JadwalShift, error) {
	query := `
		SELECT j.id, j.pekerja_id, j.tanggal, j.shift_id, s.nama
		FROM jadwal_shift j
		JOIN shift s ON j.shift_id = s.id
		WHERE j.tanggal BETWEEN ? AND ?
		ORDER BY j.tanggal ASC, j.pekerja_id ASC
	`
	rows, err := r.db.QueryContext(ctx, query, start.Format("2006-01-02"), end.Format("2006-01-02"))
	if err != nil {
		return nil, fmt.Errorf("gagal query jadwal shift: %w", err)
	}
	defer rows.Close()

	var schedules []domain.JadwalShift
	for rows.Next() {
		var j domain.JadwalShift
		if err := rows.Scan(&j.ID, &j.PekerjaID, &j.Tanggal, &j.ShiftID, &j.ShiftNama); err != nil {
			return nil, fmt.Errorf("gagal scan jadwal: %w", err)
		}
		schedules = append(schedules, j)
	}
	return schedules, nil
}

func (r *ScheduleRepository) SaveSchedules(ctx context.Context, schedules []domain.JadwalShift) error {
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("gagal memulai transaksi: %w", err)
	}
	defer tx.Rollback()

	insertStmt, err := tx.PrepareContext(ctx, `
		INSERT INTO jadwal_shift (pekerja_id, tanggal, shift_id)
		VALUES (?, ?, ?)
		ON DUPLICATE KEY UPDATE shift_id = VALUES(shift_id)
	`)
	if err != nil {
		return fmt.Errorf("gagal siapkan statement insert jadwal: %w", err)
	}
	defer insertStmt.Close()

	deleteStmt, err := tx.PrepareContext(ctx, `
		DELETE FROM jadwal_shift WHERE pekerja_id = ? AND tanggal = ?
	`)
	if err != nil {
		return fmt.Errorf("gagal siapkan statement delete jadwal: %w", err)
	}
	defer deleteStmt.Close()

	for _, item := range schedules {
		tglStr := item.Tanggal.Format("2006-01-02")
		if item.ShiftID > 0 {
			if _, err := insertStmt.ExecContext(ctx, item.PekerjaID, tglStr, item.ShiftID); err != nil {
				return err
			}
		} else {
			if _, err := deleteStmt.ExecContext(ctx, item.PekerjaID, tglStr); err != nil {
				return err
			}
		}
	}

	return tx.Commit()
}

func (r *ScheduleRepository) CopyWeekSchedule(ctx context.Context, fromMonday, toMonday time.Time) (int, error) {
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return 0, fmt.Errorf("gagal memulai transaksi: %w", err)
	}
	defer tx.Rollback()

	insertStmt, err := tx.PrepareContext(ctx, `
		INSERT INTO jadwal_shift (pekerja_id, tanggal, shift_id)
		VALUES (?, ?, ?)
		ON DUPLICATE KEY UPDATE shift_id = VALUES(shift_id)
	`)
	if err != nil {
		return 0, fmt.Errorf("gagal prepare statement insert salin: %w", err)
	}
	defer insertStmt.Close()

	totalCopied := 0

	// Salin untuk hari Senin s/d Sabtu (6 hari)
	for d := 0; d < 6; d++ {
		srcDate := fromMonday.AddDate(0, 0, d)
		targetDate := toMonday.AddDate(0, 0, d)
		targetDateStr := targetDate.Format("2006-01-02")

		// Cek apakah targetDate adalah tanggal merah
		var isHoliday int
		_ = tx.QueryRowContext(ctx, `SELECT COUNT(*) FROM hari_libur WHERE tanggal = ?`, targetDateStr).Scan(&isHoliday)
		if isHoliday > 0 {
			continue // Lewati hari libur nasional
		}

		// Ambil semua jadwal dari minggu lalu untuk pekerja yang masih aktif pada targetDate
		rows, err := tx.QueryContext(ctx, `
			SELECT j.pekerja_id, j.shift_id 
			FROM jadwal_shift j
			JOIN pekerja p ON j.pekerja_id = p.id
			WHERE j.tanggal = ?
			  AND p.aktif = 1
			  AND p.tgl_mulai <= ?
			  AND (p.tgl_berhenti IS NULL OR p.tgl_berhenti >= ?)
		`, srcDate.Format("2006-01-02"), targetDateStr, targetDateStr)
		if err != nil {
			return 0, fmt.Errorf("gagal mengambil jadwal sumber: %w", err)
		}

		type schedItem struct {
			pekerjaID int
			shiftID   int
		}
		var items []schedItem
		for rows.Next() {
			var it schedItem
			if err := rows.Scan(&it.pekerjaID, &it.shiftID); err == nil {
				items = append(items, it)
			}
		}
		rows.Close()

		for _, it := range items {
			_, err := insertStmt.ExecContext(ctx, it.pekerjaID, targetDateStr, it.shiftID)
			if err != nil {
				return 0, err
			}
			totalCopied++
		}
	}

	if err := tx.Commit(); err != nil {
		return 0, fmt.Errorf("gagal komit salin jadwal: %w", err)
	}

	return totalCopied, nil
}
