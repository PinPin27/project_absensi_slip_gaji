package repository

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"

	"project_absensi_slip_gaji/internal/domain"
)

type AttendanceRepository struct {
	db *sql.DB
}

func NewAttendanceRepository(db *sql.DB) *AttendanceRepository {
	return &AttendanceRepository{db: db}
}

func (r *AttendanceRepository) GetAttendanceByDate(ctx context.Context, date time.Time) ([]domain.Absensi, error) {
	query := `
		SELECT 
			a.id, a.pekerja_id, p.kode, p.nama, p.jenis, a.tanggal,
			a.shift_id, s.nama, a.periode_id, a.status,
			a.jam_masuk, a.jam_keluar, a.menit_terlambat, a.menit_lembur,
			COALESCE(a.catatan, '')
		FROM absensi a
		JOIN pekerja p ON a.pekerja_id = p.id
		JOIN shift s ON a.shift_id = s.id
		WHERE a.tanggal = ?
		ORDER BY p.kode ASC
	`
	rows, err := r.db.QueryContext(ctx, query, date.Format("2006-01-02"))
	if err != nil {
		return nil, fmt.Errorf("gagal query absensi per tanggal: %w", err)
	}
	defer rows.Close()

	var result []domain.Absensi
	for rows.Next() {
		var a domain.Absensi
		var jm, jk sql.NullTime
		err := rows.Scan(
			&a.ID, &a.PekerjaID, &a.PekerjaKode, &a.PekerjaNama, &a.PekerjaJenis, &a.Tanggal,
			&a.ShiftID, &a.ShiftNama, &a.PeriodeID, &a.Status,
			&jm, &jk, &a.MenitTerlambat, &a.MenitLembur,
			&a.Catatan,
		)
		if err != nil {
			return nil, fmt.Errorf("gagal scan absensi: %w", err)
		}
		if jm.Valid {
			a.JamMasuk = &jm.Time
		}
		if jk.Valid {
			a.JamKeluar = &jk.Time
		}
		result = append(result, a)
	}
	return result, nil
}

func (r *AttendanceRepository) GetPeriodForWorker(ctx context.Context, jenisPekerja string, date time.Time) (*domain.Periode, error) {
	jenisPeriode := "MINGGUAN"
	if jenisPekerja == "BULANAN" {
		jenisPeriode = "BULANAN"
	}

	query := `
		SELECT id, jenis, tgl_mulai, tgl_selesai, status, diajukan_oleh, diajukan_pada, ditutup_oleh, ditutup_pada
		FROM periode
		WHERE jenis = ? AND ? BETWEEN tgl_mulai AND tgl_selesai
		LIMIT 1
	`
	row := r.db.QueryRowContext(ctx, query, jenisPeriode, date.Format("2006-01-02"))

	var p domain.Periode
	var diajukanPada, ditutupPada sql.NullTime
	var diajukanOleh, ditutupOleh sql.NullInt64

	err := row.Scan(&p.ID, &p.Jenis, &p.TglMulai, &p.TglSelesai, &p.Status, &diajukanOleh, &diajukanPada, &ditutupOleh, &ditutupPada)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, nil
		}
		return nil, fmt.Errorf("gagal query periode untuk tanggal %s: %w", date.Format("2006-01-02"), err)
	}

	if diajukanOleh.Valid {
		val := int(diajukanOleh.Int64)
		p.DiajukanOleh = &val
	}
	if diajukanPada.Valid {
		p.DiajukanPada = &diajukanPada.Time
	}
	if ditutupOleh.Valid {
		val := int(ditutupOleh.Int64)
		p.DitutupOleh = &val
	}
	if ditutupPada.Valid {
		p.DitutupPada = &ditutupPada.Time
	}

	return &p, nil
}

func (r *AttendanceRepository) GetSchedulesByDate(ctx context.Context, date time.Time) (map[int]int, error) {
	query := `SELECT pekerja_id, shift_id FROM jadwal_shift WHERE tanggal = ?`
	rows, err := r.db.QueryContext(ctx, query, date.Format("2006-01-02"))
	if err != nil {
		return nil, fmt.Errorf("gagal query jadwal shift: %w", err)
	}
	defer rows.Close()

	result := make(map[int]int)
	for rows.Next() {
		var pID, sID int
		if err := rows.Scan(&pID, &sID); err == nil {
			result[pID] = sID
		}
	}
	return result, nil
}

func (r *AttendanceRepository) SaveBatch(ctx context.Context, records []domain.Absensi) error {
	if len(records) == 0 {
		return nil
	}

	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("gagal memulai transaksi: %w", err)
	}
	defer tx.Rollback()

	stmt, err := tx.PrepareContext(ctx, `
		INSERT INTO absensi (
			pekerja_id, tanggal, shift_id, periode_id, status,
			jam_masuk, jam_keluar, menit_terlambat, menit_lembur, catatan
		) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
		ON DUPLICATE KEY UPDATE
			shift_id = VALUES(shift_id),
			periode_id = VALUES(periode_id),
			status = VALUES(status),
			jam_masuk = VALUES(jam_masuk),
			jam_keluar = VALUES(jam_keluar),
			menit_terlambat = VALUES(menit_terlambat),
			menit_lembur = VALUES(menit_lembur),
			catatan = VALUES(catatan)
	`)
	if err != nil {
		return fmt.Errorf("gagal prepare statement absensi: %w", err)
	}
	defer stmt.Close()

	affectedPeriods := make(map[int]bool)

	for _, a := range records {
		var jmVal, jkVal any
		if a.JamMasuk != nil {
			jmVal = a.JamMasuk.Format("2006-01-02 15:04:05")
		}
		if a.JamKeluar != nil {
			jkVal = a.JamKeluar.Format("2006-01-02 15:04:05")
		}

		_, err := stmt.ExecContext(
			ctx,
			a.PekerjaID,
			a.Tanggal.Format("2006-01-02"),
			a.ShiftID,
			a.PeriodeID,
			string(a.Status),
			jmVal,
			jkVal,
			a.MenitTerlambat,
			a.MenitLembur,
			a.Catatan,
		)
		if err != nil {
			return err
		}
		affectedPeriods[a.PeriodeID] = true
	}

	// Aturan 5.9: Jika periode berstatus CALCULATED, kembalikan ke OPEN dan batalkan pengajuan
	for periodID := range affectedPeriods {
		_, err := tx.ExecContext(ctx, `
			UPDATE periode 
			SET status = 'OPEN', diajukan_oleh = NULL, diajukan_pada = NULL
			WHERE id = ? AND status = 'CALCULATED'
		`, periodID)
		if err != nil {
			return fmt.Errorf("gagal mereset status periode CALCULATED: %w", err)
		}
	}

	return tx.Commit()
}
