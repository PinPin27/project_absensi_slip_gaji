package repository

import (
	"context"
	"database/sql"
	"errors"
	"fmt"

	"project_absensi_slip_gaji/internal/domain"
)

type UserRepository struct {
	db *sql.DB
}

func NewUserRepository(db *sql.DB) *UserRepository {
	return &UserRepository{db: db}
}

func (r *UserRepository) GetByUsername(ctx context.Context, username string) (*domain.Pengguna, error) {
	query := `SELECT id, username, password_hash, peran, aktif FROM pengguna WHERE username = ?`
	row := r.db.QueryRowContext(ctx, query, username)

	var u domain.Pengguna
	var aktifInt int
	err := row.Scan(&u.ID, &u.Username, &u.PasswordHash, &u.Peran, &aktifInt)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, nil
		}
		return nil, fmt.Errorf("gagal query pengguna by username: %w", err)
	}
	u.Aktif = aktifInt == 1
	return &u, nil
}

func (r *UserRepository) GetByID(ctx context.Context, id int) (*domain.Pengguna, error) {
	query := `SELECT id, username, password_hash, peran, aktif FROM pengguna WHERE id = ?`
	row := r.db.QueryRowContext(ctx, query, id)

	var u domain.Pengguna
	var aktifInt int
	err := row.Scan(&u.ID, &u.Username, &u.PasswordHash, &u.Peran, &aktifInt)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, nil
		}
		return nil, fmt.Errorf("gagal query pengguna by id: %w", err)
	}
	u.Aktif = aktifInt == 1
	return &u, nil
}

func (r *UserRepository) LogAktivitas(ctx context.Context, penggunaID *int, aksi, entitas string, entitasID *int64, detail string) error {
	query := `INSERT INTO audit_log (pengguna_id, aksi, entitas, entitas_id, detail, waktu) VALUES (?, ?, ?, ?, ?, NOW())`
	_, err := r.db.ExecContext(ctx, query, penggunaID, aksi, entitas, entitasID, detail)
	if err != nil {
		return fmt.Errorf("gagal mencatat audit log: %w", err)
	}
	return nil
}

func (r *UserRepository) GetAuditLogs(ctx context.Context, limit int, filterAksi string) ([]domain.AuditLog, error) {
	var query string
	var args []any
	if filterAksi != "" {
		query = `SELECT a.id, a.pengguna_id, COALESCE(p.username, 'SISTEM') as username, a.aksi, a.entitas, a.entitas_id, a.detail, a.waktu
				 FROM audit_log a
				 LEFT JOIN pengguna p ON a.pengguna_id = p.id
				 WHERE a.aksi = ?
				 ORDER BY a.id DESC LIMIT ?`
		args = append(args, filterAksi, limit)
	} else {
		query = `SELECT a.id, a.pengguna_id, COALESCE(p.username, 'SISTEM') as username, a.aksi, a.entitas, a.entitas_id, a.detail, a.waktu
				 FROM audit_log a
				 LEFT JOIN pengguna p ON a.pengguna_id = p.id
				 ORDER BY a.id DESC LIMIT ?`
		args = append(args, limit)
	}

	rows, err := r.db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, fmt.Errorf("gagal query audit log: %w", err)
	}
	defer rows.Close()

	var logs []domain.AuditLog
	for rows.Next() {
		var l domain.AuditLog
		err := rows.Scan(&l.ID, &l.PenggunaID, &l.Username, &l.Aksi, &l.Entitas, &l.EntitasID, &l.Detail, &l.Waktu)
		if err != nil {
			return nil, fmt.Errorf("gagal scan audit log: %w", err)
		}
		logs = append(logs, l)
	}
	return logs, nil
}
