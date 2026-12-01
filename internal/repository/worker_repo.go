package repository

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/shopspring/decimal"
	"project_absensi_slip_gaji/internal/domain"
)

type WorkerRepository struct {
	db *sql.DB
}

func NewWorkerRepository(db *sql.DB) *WorkerRepository {
	return &WorkerRepository{db: db}
}

func (r *WorkerRepository) GetAll(ctx context.Context, filterJenis string, filterAktif *bool) ([]domain.Pekerja, error) {
	query := `
		SELECT 
			p.id, p.kode, p.nama, p.jenis, p.tgl_mulai, p.tgl_berhenti, p.aktif,
			COALESCE(u.upah_harian, 0) as upah_harian,
			u.gaji_bulanan
		FROM pekerja p
		LEFT JOIN riwayat_upah u ON u.id = (
			SELECT r2.id FROM riwayat_upah r2 
			WHERE r2.pekerja_id = p.id AND r2.berlaku_mulai <= CURRENT_DATE()
			ORDER BY r2.berlaku_mulai DESC, r2.id DESC LIMIT 1
		)
		WHERE 1=1
	`
	var args []any
	if filterJenis != "" {
		query += " AND p.jenis = ?"
		args = append(args, filterJenis)
	}
	if filterAktif != nil {
		aktifVal := 0
		if *filterAktif {
			aktifVal = 1
		}
		query += " AND p.aktif = ?"
		args = append(args, aktifVal)
	}
	query += " ORDER BY p.aktif DESC, p.kode ASC"

	rows, err := r.db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, fmt.Errorf("gagal query daftar pekerja: %w", err)
	}
	defer rows.Close()

	var result []domain.Pekerja
	for rows.Next() {
		var p domain.Pekerja
		var tglBerhenti sql.NullTime
		var aktifInt int
		var upahHarianStr string
		var gajiBulananStr sql.NullString

		err := rows.Scan(
			&p.ID, &p.Kode, &p.Nama, &p.Jenis, &p.TglMulai, &tglBerhenti, &aktifInt,
			&upahHarianStr, &gajiBulananStr,
		)
		if err != nil {
			return nil, fmt.Errorf("gagal scan data pekerja: %w", err)
		}

		p.Aktif = aktifInt == 1
		if tglBerhenti.Valid {
			p.TglBerhenti = &tglBerhenti.Time
		}
		p.UpahHarianSaatIni, _ = decimal.NewFromString(upahHarianStr)
		if gajiBulananStr.Valid {
			gaji, _ := decimal.NewFromString(gajiBulananStr.String)
			p.GajiBulananSaatIni = &gaji
		}

		result = append(result, p)
	}

	return result, nil
}

func (r *WorkerRepository) GetByID(ctx context.Context, id int) (*domain.Pekerja, error) {
	query := `
		SELECT 
			p.id, p.kode, p.nama, p.jenis, p.tgl_mulai, p.tgl_berhenti, p.aktif,
			COALESCE(u.upah_harian, 0) as upah_harian,
			u.gaji_bulanan
		FROM pekerja p
		LEFT JOIN riwayat_upah u ON u.id = (
			SELECT r2.id FROM riwayat_upah r2 
			WHERE r2.pekerja_id = p.id AND r2.berlaku_mulai <= CURRENT_DATE()
			ORDER BY r2.berlaku_mulai DESC, r2.id DESC LIMIT 1
		)
		WHERE p.id = ?
	`
	row := r.db.QueryRowContext(ctx, query, id)

	var p domain.Pekerja
	var tglBerhenti sql.NullTime
	var aktifInt int
	var upahHarianStr string
	var gajiBulananStr sql.NullString

	err := row.Scan(
		&p.ID, &p.Kode, &p.Nama, &p.Jenis, &p.TglMulai, &tglBerhenti, &aktifInt,
		&upahHarianStr, &gajiBulananStr,
	)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, nil
		}
		return nil, fmt.Errorf("gagal query pekerja by id: %w", err)
	}

	p.Aktif = aktifInt == 1
	if tglBerhenti.Valid {
		p.TglBerhenti = &tglBerhenti.Time
	}
	p.UpahHarianSaatIni, _ = decimal.NewFromString(upahHarianStr)
	if gajiBulananStr.Valid {
		gaji, _ := decimal.NewFromString(gajiBulananStr.String)
		p.GajiBulananSaatIni = &gaji
	}

	return &p, nil
}

// GenerateNextCode menghasilkan kode urut berikutnya berdasarkan jenis pekerja (H001... atau B001...)
func (r *WorkerRepository) GenerateNextCode(ctx context.Context, jenis domain.JenisPekerja) (string, error) {
	prefix := "H"
	if jenis == domain.JenisBulanan {
		prefix = "B"
	}

	rows, err := r.db.QueryContext(ctx, "SELECT kode FROM pekerja WHERE kode LIKE ?", prefix+"%")
	if err != nil {
		return "", fmt.Errorf("gagal query kode pekerja: %w", err)
	}
	defer rows.Close()

	maxNum := 0
	for rows.Next() {
		var k string
		if err := rows.Scan(&k); err == nil {
			k = strings.TrimSpace(k)
			if strings.HasPrefix(k, prefix) {
				numStr := strings.TrimPrefix(k, prefix)
				var num int
				if n, err := fmt.Sscanf(numStr, "%d", &num); err == nil && n == 1 {
					if num > maxNum {
						maxNum = num
					}
				}
			}
		}
	}

	nextNum := maxNum + 1
	return fmt.Sprintf("%s%03d", prefix, nextNum), nil
}

func (r *WorkerRepository) Create(ctx context.Context, p *domain.Pekerja, upahAwal *domain.RiwayatUpah) error {
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("gagal memulai transaksi: %w", err)
	}
	defer tx.Rollback()

	aktifVal := 0
	if p.Aktif {
		aktifVal = 1
	}

	res, err := tx.ExecContext(ctx, `
		INSERT INTO pekerja (kode, nama, jenis, tgl_mulai, tgl_berhenti, aktif)
		VALUES (?, ?, ?, ?, ?, ?)
	`, p.Kode, p.Nama, p.Jenis, p.TglMulai, p.TglBerhenti, aktifVal)
	if err != nil {
		return fmt.Errorf("gagal insert data pekerja: %w", err)
	}

	id, err := res.LastInsertId()
	if err != nil {
		return fmt.Errorf("gagal mengambil ID pekerja baru: %w", err)
	}
	p.ID = int(id)

	// Masukkan riwayat upah awal
	var gajiBulananVal any
	if upahAwal.GajiBulanan != nil {
		gajiBulananVal = upahAwal.GajiBulanan.String()
	}

	_, err = tx.ExecContext(ctx, `
		INSERT INTO riwayat_upah (pekerja_id, berlaku_mulai, upah_harian, gaji_bulanan, alasan)
		VALUES (?, ?, ?, ?, ?)
	`, p.ID, upahAwal.BerlakuMulai, upahAwal.UpahHarian.String(), gajiBulananVal, upahAwal.Alasan)
	if err != nil {
		return fmt.Errorf("gagal insert riwayat upah awal: %w", err)
	}

	return tx.Commit()
}

func (r *WorkerRepository) Update(ctx context.Context, p *domain.Pekerja) error {
	aktifVal := 0
	if p.Aktif {
		aktifVal = 1
	}

	_, err := r.db.ExecContext(ctx, `
		UPDATE pekerja 
		SET nama = ?, jenis = ?, tgl_mulai = ?, tgl_berhenti = ?, aktif = ?
		WHERE id = ?
	`, p.Nama, p.Jenis, p.TglMulai, p.TglBerhenti, aktifVal, p.ID)
	if err != nil {
		return fmt.Errorf("gagal update data pekerja: %w", err)
	}
	return nil
}

func (r *WorkerRepository) GetWageHistory(ctx context.Context, pekerjaID int) ([]domain.RiwayatUpah, error) {
	rows, err := r.db.QueryContext(ctx, `
		SELECT id, pekerja_id, berlaku_mulai, upah_harian, gaji_bulanan, COALESCE(alasan, '')
		FROM riwayat_upah
		WHERE pekerja_id = ?
		ORDER BY berlaku_mulai DESC, id DESC
	`, pekerjaID)
	if err != nil {
		return nil, fmt.Errorf("gagal query riwayat upah: %w", err)
	}
	defer rows.Close()

	var result []domain.RiwayatUpah
	for rows.Next() {
		var ru domain.RiwayatUpah
		var upahHarianStr string
		var gajiBulananStr sql.NullString

		err := rows.Scan(&ru.ID, &ru.PekerjaID, &ru.BerlakuMulai, &upahHarianStr, &gajiBulananStr, &ru.Alasan)
		if err != nil {
			return nil, fmt.Errorf("gagal scan riwayat upah: %w", err)
		}

		ru.UpahHarian, _ = decimal.NewFromString(upahHarianStr)
		if gajiBulananStr.Valid {
			gaji, _ := decimal.NewFromString(gajiBulananStr.String)
			ru.GajiBulanan = &gaji
		}

		result = append(result, ru)
	}
	return result, nil
}

func (r *WorkerRepository) AddWageHistory(ctx context.Context, ru *domain.RiwayatUpah) error {
	var gajiBulananVal any
	if ru.GajiBulanan != nil {
		gajiBulananVal = ru.GajiBulanan.String()
	}

	_, err := r.db.ExecContext(ctx, `
		INSERT INTO riwayat_upah (pekerja_id, berlaku_mulai, upah_harian, gaji_bulanan, alasan)
		VALUES (?, ?, ?, ?, ?)
	`, ru.PekerjaID, ru.BerlakuMulai, ru.UpahHarian.String(), gajiBulananVal, ru.Alasan)
	if err != nil {
		return fmt.Errorf("gagal menambah riwayat upah: %w", err)
	}
	return nil
}

func (r *WorkerRepository) GetWageAtDate(ctx context.Context, pekerjaID int, date time.Time) (*domain.RiwayatUpah, error) {
	query := `
		SELECT id, pekerja_id, berlaku_mulai, upah_harian, gaji_bulanan, COALESCE(alasan, '')
		FROM riwayat_upah
		WHERE pekerja_id = ? AND berlaku_mulai <= ?
		ORDER BY berlaku_mulai DESC, id DESC
		LIMIT 1
	`
	row := r.db.QueryRowContext(ctx, query, pekerjaID, date.Format("2006-01-02"))

	var ru domain.RiwayatUpah
	var upahHarianStr string
	var gajiBulananStr sql.NullString

	err := row.Scan(&ru.ID, &ru.PekerjaID, &ru.BerlakuMulai, &upahHarianStr, &gajiBulananStr, &ru.Alasan)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, nil
		}
		return nil, fmt.Errorf("gagal mengambil upah pada tanggal: %w", err)
	}

	ru.UpahHarian, _ = decimal.NewFromString(upahHarianStr)
	if gajiBulananStr.Valid {
		gaji, _ := decimal.NewFromString(gajiBulananStr.String)
		ru.GajiBulanan = &gaji
	}

	return &ru, nil
}
