package repository

import (
	"context"
	"database/sql"
	"fmt"
	"time"

	"github.com/shopspring/decimal"
)

type DashboardPeriodSummary struct {
	ID              int
	Jenis           string
	TglMulai        time.Time
	TglSelesai      time.Time
	Status          string
	DiajukanOlehNama string
	DiajukanPada    *time.Time
}

type DashboardStats struct {
	ActivePeriods           []DashboardPeriodSummary
	ActivePeriodName        string
	ActivePeriodStatus      string
	TotalActiveWorkers      int
	MissingAttendanceCount  int
	AnomalousAttendanceCount int
	PendingPeriods          []DashboardPeriodSummary
	PendingApprovalCount    int
	LastClosedTotal         decimal.Decimal
	LastClosedOvertime      decimal.Decimal
}

type DashboardRepository struct {
	db *sql.DB
}

func NewDashboardRepository(db *sql.DB) *DashboardRepository {
	return &DashboardRepository{db: db}
}

func (r *DashboardRepository) GetStats(ctx context.Context) (*DashboardStats, error) {
	stats := &DashboardStats{
		LastClosedTotal:    decimal.Zero,
		LastClosedOvertime: decimal.Zero,
	}

	today := time.Now().Format("2006-01-02")

	// 1. Total pekerja aktif
	err := r.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM pekerja WHERE aktif = 1 AND tgl_mulai <= ? AND (tgl_berhenti IS NULL OR tgl_berhenti >= ?)`, today, today).Scan(&stats.TotalActiveWorkers)
	if err != nil && err != sql.ErrNoRows {
		return nil, fmt.Errorf("gagal hitung pekerja aktif: %w", err)
	}

	// 2. Pekerja aktif belum absen hari ini (jika hari kerja: Senin-Sabtu dan bukan libur nasional)
	var isHoliday int
	_ = r.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM hari_libur WHERE tanggal = ?`, today).Scan(&isHoliday)
	isSunday := time.Now().Weekday() == time.Sunday

	if !isSunday && isHoliday == 0 {
		queryMissing := `
			SELECT COUNT(*) FROM pekerja p
			WHERE p.aktif = 1 
			  AND p.tgl_mulai <= ? 
			  AND (p.tgl_berhenti IS NULL OR p.tgl_berhenti >= ?)
			  AND NOT EXISTS (
				  SELECT 1 FROM absensi a WHERE a.pekerja_id = p.id AND a.tanggal = ?
			  )
		`
		_ = r.db.QueryRowContext(ctx, queryMissing, today, today, today).Scan(&stats.MissingAttendanceCount)
	}

	// 3. Absensi janggal: HADIR tanpa jam_masuk/jam_keluar atau durasi > 16 jam pada periode yang belum CLOSED
	queryJanggal := `
		SELECT COUNT(*) FROM absensi a
		JOIN periode p ON a.periode_id = p.id
		WHERE p.status != 'CLOSED'
		  AND a.status = 'HADIR'
		  AND (
			  a.jam_masuk IS NULL 
			  OR a.jam_keluar IS NULL 
			  OR TIMESTAMPDIFF(MINUTE, a.jam_masuk, a.jam_keluar) > 960
		  )
	`
	_ = r.db.QueryRowContext(ctx, queryJanggal).Scan(&stats.AnomalousAttendanceCount)

	// 4. Periode aktif (OPEN / CALCULATED)
	rows, err := r.db.QueryContext(ctx, `
		SELECT p.id, p.jenis, p.tgl_mulai, p.tgl_selesai, p.status, 
		       COALESCE(u.username, '') as diajukan_nama, p.diajukan_pada
		FROM periode p
		LEFT JOIN pengguna u ON p.diajukan_oleh = u.id
		WHERE p.status != 'CLOSED'
		ORDER BY p.tgl_mulai ASC
	`)
	if err != nil {
		return nil, fmt.Errorf("gagal query periode aktif: %w", err)
	}
	defer rows.Close()
	for rows.Next() {
		var p DashboardPeriodSummary
		var ajukanNama string
		var ajukanPada sql.NullTime
		if err := rows.Scan(&p.ID, &p.Jenis, &p.TglMulai, &p.TglSelesai, &p.Status, &ajukanNama, &ajukanPada); err != nil {
			return nil, fmt.Errorf("gagal scan periode aktif: %w", err)
		}
		p.DiajukanOlehNama = ajukanNama
		if ajukanPada.Valid {
			p.DiajukanPada = &ajukanPada.Time
		}
		stats.ActivePeriods = append(stats.ActivePeriods, p)
		if p.Status == "CALCULATED" && p.DiajukanPada != nil {
			stats.PendingPeriods = append(stats.PendingPeriods, p)
		}
	}

	if len(stats.ActivePeriods) > 0 {
		stats.ActivePeriodName = fmt.Sprintf("%s (%s s/d %s)", 
			stats.ActivePeriods[0].Jenis, 
			stats.ActivePeriods[0].TglMulai.Format("02/01"), 
			stats.ActivePeriods[0].TglSelesai.Format("02/01/2006"))
		stats.ActivePeriodStatus = stats.ActivePeriods[0].Status
	} else {
		stats.ActivePeriodName = "Tidak Ada Periode Aktif"
		stats.ActivePeriodStatus = "OPEN"
	}
	stats.PendingApprovalCount = len(stats.PendingPeriods)

	// 5. Biaya periode terakhir yang ditutup (untuk pemilik)
	var lastClosedID int
	err = r.db.QueryRowContext(ctx, `SELECT id FROM periode WHERE status = 'CLOSED' ORDER BY ditutup_pada DESC, id DESC LIMIT 1`).Scan(&lastClosedID)
	if err == nil {
		var tot, lembur string
		err = r.db.QueryRowContext(ctx, `
			SELECT COALESCE(SUM(total), 0), COALESCE(SUM(lembur), 0)
			FROM hasil_gaji WHERE periode_id = ?
		`, lastClosedID).Scan(&tot, &lembur)
		if err == nil {
			stats.LastClosedTotal, _ = decimal.NewFromString(tot)
			stats.LastClosedOvertime, _ = decimal.NewFromString(lembur)
		}
	}

	return stats, nil
}
