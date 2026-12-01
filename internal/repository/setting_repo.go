package repository

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"

	"project_absensi_slip_gaji/internal/domain"
)

type SettingRepository struct {
	db *sql.DB
}

func NewSettingRepository(db *sql.DB) *SettingRepository {
	return &SettingRepository{db: db}
}

// === SHIFT ===

func (r *SettingRepository) GetAllShifts(ctx context.Context) ([]domain.Shift, error) {
	rows, err := r.db.QueryContext(ctx, `SELECT id, nama, jam_mulai, jam_selesai FROM shift ORDER BY id ASC`)
	if err != nil {
		return nil, fmt.Errorf("gagal query shift: %w", err)
	}
	defer rows.Close()

	var shifts []domain.Shift
	for rows.Next() {
		var s domain.Shift
		if err := rows.Scan(&s.ID, &s.Nama, &s.JamMulai, &s.JamSelesai); err != nil {
			return nil, fmt.Errorf("gagal scan shift: %w", err)
		}
		shifts = append(shifts, s)
	}
	return shifts, nil
}

func (r *SettingRepository) GetShiftByID(ctx context.Context, id int) (*domain.Shift, error) {
	row := r.db.QueryRowContext(ctx, `SELECT id, nama, jam_mulai, jam_selesai FROM shift WHERE id = ?`, id)
	var s domain.Shift
	if err := row.Scan(&s.ID, &s.Nama, &s.JamMulai, &s.JamSelesai); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, nil
		}
		return nil, fmt.Errorf("gagal query shift by id: %w", err)
	}
	return &s, nil
}

func (r *SettingRepository) UpdateShift(ctx context.Context, s *domain.Shift) error {
	_, err := r.db.ExecContext(ctx, `UPDATE shift SET jam_mulai = ?, jam_selesai = ? WHERE id = ?`, s.JamMulai, s.JamSelesai, s.ID)
	if err != nil {
		return fmt.Errorf("gagal update shift: %w", err)
	}
	return nil
}

// === HARI LIBUR ===

func (r *SettingRepository) GetAllHolidays(ctx context.Context, tahun int) ([]domain.HariLibur, error) {
	query := `SELECT id, tanggal, COALESCE(keterangan, '') FROM hari_libur`
	var args []any
	if tahun > 0 {
		query += ` WHERE YEAR(tanggal) = ?`
		args = append(args, tahun)
	}
	query += ` ORDER BY tanggal ASC`

	rows, err := r.db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, fmt.Errorf("gagal query hari libur: %w", err)
	}
	defer rows.Close()

	var holidays []domain.HariLibur
	for rows.Next() {
		var h domain.HariLibur
		if err := rows.Scan(&h.ID, &h.Tanggal, &h.Keterangan); err != nil {
			return nil, fmt.Errorf("gagal scan hari libur: %w", err)
		}
		holidays = append(holidays, h)
	}
	return holidays, nil
}

func (r *SettingRepository) CreateHoliday(ctx context.Context, h *domain.HariLibur) error {
	_, err := r.db.ExecContext(ctx, `INSERT INTO hari_libur (tanggal, keterangan) VALUES (?, ?)`, h.Tanggal.Format("2006-01-02"), h.Keterangan)
	if err != nil {
		return fmt.Errorf("gagal menambah hari libur: %w", err)
	}
	return nil
}

func (r *SettingRepository) DeleteHoliday(ctx context.Context, id int) error {
	_, err := r.db.ExecContext(ctx, `DELETE FROM hari_libur WHERE id = ?`, id)
	if err != nil {
		return fmt.Errorf("gagal menghapus hari libur: %w", err)
	}
	return nil
}

func (r *SettingRepository) IsHoliday(ctx context.Context, date time.Time) (bool, string, error) {
	var ket string
	err := r.db.QueryRowContext(ctx, `SELECT COALESCE(keterangan, '') FROM hari_libur WHERE tanggal = ?`, date.Format("2006-01-02")).Scan(&ket)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return false, "", nil
		}
		return false, "", err
	}
	return true, ket, nil
}

// === PENGATURAN ===

func (r *SettingRepository) GetAllSettings(ctx context.Context) ([]domain.Pengaturan, error) {
	rows, err := r.db.QueryContext(ctx, `SELECT kunci, nilai, COALESCE(keterangan, '') FROM pengaturan ORDER BY kunci ASC`)
	if err != nil {
		return nil, fmt.Errorf("gagal query pengaturan: %w", err)
	}
	defer rows.Close()

	var settings []domain.Pengaturan
	for rows.Next() {
		var p domain.Pengaturan
		if err := rows.Scan(&p.Kunci, &p.Nilai, &p.Keterangan); err != nil {
			return nil, fmt.Errorf("gagal scan pengaturan: %w", err)
		}
		settings = append(settings, p)
	}
	return settings, nil
}

func (r *SettingRepository) GetSetting(ctx context.Context, key string) (string, error) {
	var val string
	err := r.db.QueryRowContext(ctx, `SELECT nilai FROM pengaturan WHERE kunci = ?`, key).Scan(&val)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return "", nil
		}
		return "", err
	}
	return val, nil
}

func (r *SettingRepository) UpdateSetting(ctx context.Context, key, val string) error {
	_, err := r.db.ExecContext(ctx, `UPDATE pengaturan SET nilai = ? WHERE kunci = ?`, val, key)
	if err != nil {
		return fmt.Errorf("gagal update pengaturan %s: %w", key, err)
	}
	return nil
}
