package repository

import (
	"context"
	"database/sql"
	"errors"
	"fmt"

	"github.com/shopspring/decimal"
	"project_absensi_slip_gaji/internal/domain"
)

type CorrectionRepository struct {
	db *sql.DB
}

func NewCorrectionRepository(db *sql.DB) *CorrectionRepository {
	return &CorrectionRepository{db: db}
}

// Create menyimpan data koreksi baru ke database
func (r *CorrectionRepository) Create(ctx context.Context, k *domain.Koreksi) error {
	query := `
		INSERT INTO koreksi (
			jenis, pekerja_id, tanggal, absensi_id,
			periode_asal_id, periode_terapan_id,
			status_lama, jam_masuk_lama, jam_keluar_lama,
			status_baru, jam_masuk_baru, jam_keluar_baru,
			nilai_lama, nilai_baru, selisih, alasan,
			dibuat_oleh, dibuat_pada
		) VALUES (
			?, ?, ?, ?,
			?, ?,
			?, ?, ?,
			?, ?, ?,
			?, ?, ?, ?,
			?, NOW()
		)
	`
	var tglVal any
	if k.Tanggal != nil {
		tglVal = k.Tanggal.Format("2006-01-02")
	}
	var jmLamaVal, jkLamaVal, jmBaruVal, jkBaruVal any
	if k.JamMasukLama != nil {
		jmLamaVal = k.JamMasukLama.Format("2006-01-02 15:04:05")
	}
	if k.JamKeluarLama != nil {
		jkLamaVal = k.JamKeluarLama.Format("2006-01-02 15:04:05")
	}
	if k.JamMasukBaru != nil {
		jmBaruVal = k.JamMasukBaru.Format("2006-01-02 15:04:05")
	}
	if k.JamKeluarBaru != nil {
		jkBaruVal = k.JamKeluarBaru.Format("2006-01-02 15:04:05")
	}
	var nLamaVal, nBaruVal any
	if k.NilaiLama != nil {
		nLamaVal = k.NilaiLama.String()
	}
	if k.NilaiBaru != nil {
		nBaruVal = k.NilaiBaru.String()
	}

	res, err := r.db.ExecContext(ctx, query,
		k.Jenis, k.PekerjaID, tglVal, k.AbsensiID,
		k.PeriodeAsalID, k.PeriodeTerapanID,
		k.StatusLama, jmLamaVal, jkLamaVal,
		k.StatusBaru, jmBaruVal, jkBaruVal,
		nLamaVal, nBaruVal, k.Selisih.String(), k.Alasan,
		k.DibuatOleh,
	)
	if err != nil {
		return fmt.Errorf("gagal insert koreksi: %w", err)
	}
	id, err := res.LastInsertId()
	if err == nil {
		k.ID = int(id)
	}
	return nil
}

// GetAll mengambil semua riwayat koreksi beserta relasi pekerja, periode asal, dan periode terapan
func (r *CorrectionRepository) GetAll(ctx context.Context) ([]domain.Koreksi, error) {
	query := `
		SELECT 
			k.id, k.jenis, k.pekerja_id, p.kode, p.nama,
			k.tanggal, k.absensi_id,
			k.periode_asal_id,
			CONCAT(pa.jenis, ' (', DATE_FORMAT(pa.tgl_mulai, '%d/%m/%Y'), ' - ', DATE_FORMAT(pa.tgl_selesai, '%d/%m/%Y'), ')') AS asal_label,
			k.periode_terapan_id,
			CONCAT(pt.jenis, ' (', DATE_FORMAT(pt.tgl_mulai, '%d/%m/%Y'), ' - ', DATE_FORMAT(pt.tgl_selesai, '%d/%m/%Y'), ')') AS terapan_label,
			k.status_lama, k.jam_masuk_lama, k.jam_keluar_lama,
			k.status_baru, k.jam_masuk_baru, k.jam_keluar_baru,
			k.nilai_lama, k.nilai_baru, k.selisih, k.alasan,
			k.dibuat_oleh, COALESCE(u.username, '') as dibuat_nama,
			k.dibuat_pada
		FROM koreksi k
		JOIN pekerja p ON k.pekerja_id = p.id
		JOIN periode pa ON k.periode_asal_id = pa.id
		JOIN periode pt ON k.periode_terapan_id = pt.id
		LEFT JOIN pengguna u ON k.dibuat_oleh = u.id
		ORDER BY k.id DESC
	`
	rows, err := r.db.QueryContext(ctx, query)
	if err != nil {
		return nil, fmt.Errorf("gagal query koreksi: %w", err)
	}
	defer rows.Close()

	var list []domain.Koreksi
	for rows.Next() {
		var k domain.Koreksi
		var tgl sql.NullTime
		var absID sql.NullInt64
		var sLama, sBaru sql.NullString
		var jmLama, jkLama, jmBaru, jkBaru sql.NullTime
		var nLama, nBaru sql.NullString
		var selisihStr string

		err := rows.Scan(
			&k.ID, &k.Jenis, &k.PekerjaID, &k.PekerjaKode, &k.PekerjaNama,
			&tgl, &absID,
			&k.PeriodeAsalID, &k.PeriodeAsalLabel,
			&k.PeriodeTerapanID, &k.PeriodeTerapanLabel,
			&sLama, &jmLama, &jkLama,
			&sBaru, &jmBaru, &jkBaru,
			&nLama, &nBaru, &selisihStr, &k.Alasan,
			&k.DibuatOleh, &k.DibuatOlehNama,
			&k.DibuatPada,
		)
		if err != nil {
			return nil, err
		}
		if tgl.Valid {
			k.Tanggal = &tgl.Time
		}
		if absID.Valid {
			val := int(absID.Int64)
			k.AbsensiID = &val
		}
		if sLama.Valid {
			k.StatusLama = &sLama.String
		}
		if sBaru.Valid {
			k.StatusBaru = &sBaru.String
		}
		if jmLama.Valid {
			k.JamMasukLama = &jmLama.Time
		}
		if jkLama.Valid {
			k.JamKeluarLama = &jkLama.Time
		}
		if jmBaru.Valid {
			k.JamMasukBaru = &jmBaru.Time
		}
		if jkBaru.Valid {
			k.JamKeluarBaru = &jkBaru.Time
		}
		if nLama.Valid {
			v, _ := decimal.NewFromString(nLama.String)
			k.NilaiLama = &v
		}
		if nBaru.Valid {
			v, _ := decimal.NewFromString(nBaru.String)
			k.NilaiBaru = &v
		}
		k.Selisih, _ = decimal.NewFromString(selisihStr)
		list = append(list, k)
	}
	return list, nil
}

// GetEarliestOpenPeriod mencari periode terbuka non-CLOSED paling awal untuk jenis pekerja tertentu (Section 5.10)
func (r *CorrectionRepository) GetEarliestOpenPeriod(ctx context.Context, targetJenis string) (*domain.Periode, error) {
	query := `
		SELECT id, jenis, tgl_mulai, tgl_selesai, status
		FROM periode
		WHERE status != 'CLOSED' AND jenis = ?
		ORDER BY tgl_mulai ASC, id ASC
		LIMIT 1
	`
	row := r.db.QueryRowContext(ctx, query, targetJenis)
	var p domain.Periode
	err := row.Scan(&p.ID, &p.Jenis, &p.TglMulai, &p.TglSelesai, &p.Status)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, nil
		}
		return nil, fmt.Errorf("gagal query periode terbuka: %w", err)
	}
	return &p, nil
}

// GetClosedPeriods mengambil daftar periode berstatus CLOSED sebagai pilihan periode asal
func (r *CorrectionRepository) GetClosedPeriods(ctx context.Context, filterJenis string) ([]domain.Periode, error) {
	query := `
		SELECT id, jenis, tgl_mulai, tgl_selesai, status
		FROM periode
		WHERE status = 'CLOSED'
	`
	var args []any
	if filterJenis != "" {
		query += " AND jenis = ?"
		args = append(args, filterJenis)
	}
	query += " ORDER BY tgl_selesai DESC, id DESC"

	rows, err := r.db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, fmt.Errorf("gagal query periode tertutup: %w", err)
	}
	defer rows.Close()

	var list []domain.Periode
	for rows.Next() {
		var p domain.Periode
		if err := rows.Scan(&p.ID, &p.Jenis, &p.TglMulai, &p.TglSelesai, &p.Status); err == nil {
			list = append(list, p)
		}
	}
	return list, nil
}
