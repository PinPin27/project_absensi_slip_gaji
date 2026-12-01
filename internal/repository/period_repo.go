package repository

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"

	"github.com/shopspring/decimal"
	"project_absensi_slip_gaji/internal/domain"
	"project_absensi_slip_gaji/internal/payroll"
)

type PeriodRepository struct {
	db *sql.DB
}

func NewPeriodRepository(db *sql.DB) *PeriodRepository {
	return &PeriodRepository{db: db}
}

func (r *PeriodRepository) GetAll(ctx context.Context, filterStatus string) ([]domain.Periode, error) {
	query := `
		SELECT 
			p.id, p.jenis, p.tgl_mulai, p.tgl_selesai, p.status,
			p.diajukan_oleh, p.diajukan_pada, p.ditutup_oleh, p.ditutup_pada,
			COALESCE(u1.username, ''), COALESCE(u2.username, '')
		FROM periode p
		LEFT JOIN pengguna u1 ON p.diajukan_oleh = u1.id
		LEFT JOIN pengguna u2 ON p.ditutup_oleh = u2.id
		WHERE 1=1
	`
	var args []any
	if filterStatus != "" {
		query += " AND p.status = ?"
		args = append(args, filterStatus)
	}
	query += " ORDER BY p.tgl_mulai DESC, p.id DESC"

	rows, err := r.db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, fmt.Errorf("gagal query periode: %w", err)
	}
	defer rows.Close()

	var result []domain.Periode
	for rows.Next() {
		var p domain.Periode
		var dOleh, tOleh sql.NullInt64
		var dPada, tPada sql.NullTime
		var dNama, tNama string
		err := rows.Scan(
			&p.ID, &p.Jenis, &p.TglMulai, &p.TglSelesai, &p.Status,
			&dOleh, &dPada, &tOleh, &tPada,
			&dNama, &tNama,
		)
		if err != nil {
			return nil, fmt.Errorf("gagal scan periode: %w", err)
		}
		if dOleh.Valid {
			val := int(dOleh.Int64)
			p.DiajukanOleh = &val
		}
		if dPada.Valid {
			p.DiajukanPada = &dPada.Time
		}
		if tOleh.Valid {
			val := int(tOleh.Int64)
			p.DitutupOleh = &val
		}
		if tPada.Valid {
			p.DitutupPada = &tPada.Time
		}
		p.DiajukanOlehNama = dNama
		p.DitutupOlehNama = tNama
		result = append(result, p)
	}
	return result, nil
}

func (r *PeriodRepository) GetByID(ctx context.Context, id int) (*domain.Periode, error) {
	query := `
		SELECT 
			p.id, p.jenis, p.tgl_mulai, p.tgl_selesai, p.status,
			p.diajukan_oleh, p.diajukan_pada, p.ditutup_oleh, p.ditutup_pada,
			COALESCE(u1.username, ''), COALESCE(u2.username, '')
		FROM periode p
		LEFT JOIN pengguna u1 ON p.diajukan_oleh = u1.id
		LEFT JOIN pengguna u2 ON p.ditutup_oleh = u2.id
		WHERE p.id = ?
	`
	row := r.db.QueryRowContext(ctx, query, id)

	var p domain.Periode
	var dOleh, tOleh sql.NullInt64
	var dPada, tPada sql.NullTime
	var dNama, tNama string

	err := row.Scan(
		&p.ID, &p.Jenis, &p.TglMulai, &p.TglSelesai, &p.Status,
		&dOleh, &dPada, &tOleh, &tPada,
		&dNama, &tNama,
	)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, nil
		}
		return nil, fmt.Errorf("gagal query periode by id: %w", err)
	}

	if dOleh.Valid {
		val := int(dOleh.Int64)
		p.DiajukanOleh = &val
	}
	if dPada.Valid {
		p.DiajukanPada = &dPada.Time
	}
	if tOleh.Valid {
		val := int(tOleh.Int64)
		p.DitutupOleh = &val
	}
	if tPada.Valid {
		p.DitutupPada = &tPada.Time
	}
	p.DiajukanOlehNama = dNama
	p.DitutupOlehNama = tNama

	return &p, nil
}

func (r *PeriodRepository) Create(ctx context.Context, p *domain.Periode) error {
	query := `INSERT INTO periode (jenis, tgl_mulai, tgl_selesai, status) VALUES (?, ?, ?, 'OPEN')`
	res, err := r.db.ExecContext(ctx, query, p.Jenis, p.TglMulai.Format("2006-01-02"), p.TglSelesai.Format("2006-01-02"))
	if err != nil {
		return fmt.Errorf("gagal membuat periode: %w", err)
	}
	id, err := res.LastInsertId()
	if err == nil {
		p.ID = int(id)
	}
	return nil
}

func (r *PeriodRepository) GetWorkersForPeriod(ctx context.Context, jenisPeriode string, start, end time.Time) ([]domain.Pekerja, error) {
	targetJenis := "HARIAN"
	if jenisPeriode == "BULANAN" {
		targetJenis = "BULANAN"
	}

	query := `
		SELECT id, kode, nama, jenis, tgl_mulai, tgl_berhenti, aktif
		FROM pekerja
		WHERE jenis = ?
		  AND tgl_mulai <= ?
		  AND (tgl_berhenti IS NULL OR tgl_berhenti >= ?)
		ORDER BY kode ASC
	`
	rows, err := r.db.QueryContext(ctx, query, targetJenis, end.Format("2006-01-02"), start.Format("2006-01-02"))
	if err != nil {
		return nil, fmt.Errorf("gagal query pekerja periode: %w", err)
	}
	defer rows.Close()

	var workers []domain.Pekerja
	for rows.Next() {
		var w domain.Pekerja
		var tb sql.NullTime
		var aktifInt int
		err := rows.Scan(&w.ID, &w.Kode, &w.Nama, &w.Jenis, &w.TglMulai, &tb, &aktifInt)
		if err != nil {
			return nil, err
		}
		w.Aktif = aktifInt == 1
		if tb.Valid {
			w.TglBerhenti = &tb.Time
		}
		workers = append(workers, w)
	}
	return workers, nil
}

func (r *PeriodRepository) GetAttendancesForPeriod(ctx context.Context, periodID int) ([]domain.Absensi, error) {
	query := `
		SELECT 
			a.id, a.pekerja_id, p.kode, p.nama, p.jenis, a.tanggal,
			a.shift_id, s.nama, a.periode_id, a.status,
			a.jam_masuk, a.jam_keluar, a.menit_terlambat, a.menit_lembur,
			COALESCE(a.catatan, '')
		FROM absensi a
		JOIN pekerja p ON a.pekerja_id = p.id
		JOIN shift s ON a.shift_id = s.id
		WHERE a.periode_id = ?
		ORDER BY a.tanggal ASC, a.pekerja_id ASC
	`
	rows, err := r.db.QueryContext(ctx, query, periodID)
	if err != nil {
		return nil, fmt.Errorf("gagal query absensi periode: %w", err)
	}
	defer rows.Close()

	var list []domain.Absensi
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
			return nil, err
		}
		if jm.Valid {
			a.JamMasuk = &jm.Time
		}
		if jk.Valid {
			a.JamKeluar = &jk.Time
		}
		list = append(list, a)
	}
	return list, nil
}

func (r *PeriodRepository) GetCorrectionsForPeriod(ctx context.Context, targetPeriodID int) ([]domain.Koreksi, error) {
	query := `
		SELECT 
			k.id, k.jenis, k.pekerja_id, p.kode, p.nama, k.tanggal, k.absensi_id,
			k.periode_asal_id, k.periode_terapan_id,
			k.status_lama, k.jam_masuk_lama, k.jam_keluar_lama,
			k.status_baru, k.jam_masuk_baru, k.jam_keluar_baru,
			k.nilai_lama, k.nilai_baru, k.selisih, k.alasan,
			k.dibuat_oleh, k.dibuat_pada
		FROM koreksi k
		JOIN pekerja p ON k.pekerja_id = p.id
		WHERE k.periode_terapan_id = ?
		ORDER BY k.id ASC
	`
	rows, err := r.db.QueryContext(ctx, query, targetPeriodID)
	if err != nil {
		return nil, fmt.Errorf("gagal query koreksi periode: %w", err)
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
			&k.ID, &k.Jenis, &k.PekerjaID, &k.PekerjaKode, &k.PekerjaNama, &tgl, &absID,
			&k.PeriodeAsalID, &k.PeriodeTerapanID,
			&sLama, &jmLama, &jkLama,
			&sBaru, &jmBaru, &jkBaru,
			&nLama, &nBaru, &selisihStr, &k.Alasan,
			&k.DibuatOleh, &k.DibuatPada,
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
		k.Selisih, _ = decimal.NewFromString(selisihStr)
		list = append(list, k)
	}
	return list, nil
}

type PayrollWorkerOutput struct {
	HasilGaji       domain.HasilGaji
	Rincian         []domain.RincianGaji
	PotonganKasbon  []payroll.PotonganKasbonOutput
}

// SavePayrollResultsTransaction menyimpan seluruh hasil perhitungan gaji dalam SATU transaksi database (Section 5.9):
// Hapus hasil lama (potongan_kasbon, rincian_gaji, hasil_gaji) lalu tulis ulang, ubah status menjadi CALCULATED
func (r *PeriodRepository) SavePayrollResultsTransaction(ctx context.Context, periodID int, workerOutputs []PayrollWorkerOutput) error {
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("gagal memulai transaksi: %w", err)
	}
	defer tx.Rollback()

	// 1. Hapus potongan kasbon lama
	_, err = tx.ExecContext(ctx, `
		DELETE pk FROM potongan_kasbon pk
		JOIN hasil_gaji hg ON pk.hasil_gaji_id = hg.id
		WHERE hg.periode_id = ?
	`, periodID)
	if err != nil {
		return fmt.Errorf("gagal hapus potongan kasbon lama: %w", err)
	}

	// 2. Hapus rincian gaji lama
	_, err = tx.ExecContext(ctx, `
		DELETE rg FROM rincian_gaji rg
		JOIN hasil_gaji hg ON rg.hasil_gaji_id = hg.id
		WHERE hg.periode_id = ?
	`, periodID)
	if err != nil {
		return fmt.Errorf("gagal hapus rincian gaji lama: %w", err)
	}

	// 3. Hapus hasil gaji lama
	_, err = tx.ExecContext(ctx, `DELETE FROM hasil_gaji WHERE periode_id = ?`, periodID)
	if err != nil {
		return fmt.Errorf("gagal hapus hasil gaji lama: %w", err)
	}

	// 4. Masukkan hasil gaji baru
	stmtHasil, err := tx.PrepareContext(ctx, `
		INSERT INTO hasil_gaji (
			periode_id, pekerja_id, hari_hadir, jam_lembur,
			gaji_pokok, lembur, pot_terlambat, pot_alpa, pot_kasbon, koreksi, total, dihitung_pada
		) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, NOW())
	`)
	if err != nil {
		return fmt.Errorf("gagal siapkan statement hasil gaji: %w", err)
	}
	defer stmtHasil.Close()

	stmtRincian, err := tx.PrepareContext(ctx, `
		INSERT INTO rincian_gaji (
			hasil_gaji_id, komponen, tanggal, keterangan, qty, tarif, jumlah, absensi_id, koreksi_id
		) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)
	`)
	if err != nil {
		return fmt.Errorf("gagal siapkan statement rincian gaji: %w", err)
	}
	defer stmtRincian.Close()

	stmtPotKas, err := tx.PrepareContext(ctx, `
		INSERT INTO potongan_kasbon (kasbon_id, hasil_gaji_id, jumlah)
		VALUES (?, ?, ?)
	`)
	if err != nil {
		return fmt.Errorf("gagal siapkan statement potongan kasbon: %w", err)
	}
	defer stmtPotKas.Close()

	for _, wo := range workerOutputs {
		res, err := stmtHasil.ExecContext(
			ctx,
			periodID,
			wo.HasilGaji.PekerjaID,
			wo.HasilGaji.HariHadir,
			wo.HasilGaji.JamLembur,
			wo.HasilGaji.GajiPokok.String(),
			wo.HasilGaji.Lembur.String(),
			wo.HasilGaji.PotTerlambat.String(),
			wo.HasilGaji.PotAlpa.String(),
			wo.HasilGaji.PotKasbon.String(),
			wo.HasilGaji.Koreksi.String(),
			wo.HasilGaji.Total.String(),
		)
		if err != nil {
			return fmt.Errorf("gagal insert hasil gaji: %w", err)
		}

		hasilGajiID, err := res.LastInsertId()
		if err != nil {
			return err
		}

		// Masukkan rincian
		for _, rinc := range wo.Rincian {
			var tglVal any
			if rinc.Tanggal != nil {
				tglVal = rinc.Tanggal.Format("2006-01-02")
			}
			var qtyVal, tarifVal any
			if rinc.Qty != nil {
				qtyVal = rinc.Qty.String()
			}
			if rinc.Tarif != nil {
				tarifVal = rinc.Tarif.String()
			}

			_, err = stmtRincian.ExecContext(
				ctx,
				hasilGajiID,
				string(rinc.Komponen),
				tglVal,
				rinc.Keterangan,
				qtyVal,
				tarifVal,
				rinc.Jumlah.String(),
				rinc.AbsensiID,
				rinc.KoreksiID,
			)
			if err != nil {
				return fmt.Errorf("gagal insert rincian gaji: %w", err)
			}
		}

		// Masukkan alokasi potongan kasbon
		for _, pk := range wo.PotonganKasbon {
			_, err = stmtPotKas.ExecContext(ctx, pk.KasbonID, hasilGajiID, pk.Jumlah.String())
			if err != nil {
				return fmt.Errorf("gagal insert potongan kasbon: %w", err)
			}
		}
	}

	// 5. Ubah status periode menjadi CALCULATED
	_, err = tx.ExecContext(ctx, `UPDATE periode SET status = 'CALCULATED' WHERE id = ?`, periodID)
	if err != nil {
		return fmt.Errorf("gagal update status periode ke CALCULATED: %w", err)
	}

	return tx.Commit()
}

func (r *PeriodRepository) GetPayrollResults(ctx context.Context, periodID int) ([]domain.HasilGaji, error) {
	query := `
		SELECT 
			hg.id, hg.periode_id, hg.pekerja_id, p.kode, p.nama, p.jenis,
			hg.hari_hadir, hg.jam_lembur,
			hg.gaji_pokok, hg.lembur, hg.pot_terlambat, hg.pot_alpa, hg.pot_kasbon, hg.koreksi, hg.total,
			hg.dihitung_pada
		FROM hasil_gaji hg
		JOIN pekerja p ON hg.pekerja_id = p.id
		WHERE hg.periode_id = ?
		ORDER BY p.kode ASC
	`
	rows, err := r.db.QueryContext(ctx, query, periodID)
	if err != nil {
		return nil, fmt.Errorf("gagal query hasil gaji: %w", err)
	}
	defer rows.Close()

	var list []domain.HasilGaji
	for rows.Next() {
		var hg domain.HasilGaji
		var gp, lembur, pt, pa, pk, kor, tot string
		err := rows.Scan(
			&hg.ID, &hg.PeriodeID, &hg.PekerjaID, &hg.PekerjaKode, &hg.PekerjaNama, &hg.PekerjaJenis,
			&hg.HariHadir, &hg.JamLembur,
			&gp, &lembur, &pt, &pa, &pk, &kor, &tot,
			&hg.DihitungPada,
		)
		if err != nil {
			return nil, err
		}
		hg.GajiPokok, _ = decimal.NewFromString(gp)
		hg.Lembur, _ = decimal.NewFromString(lembur)
		hg.PotTerlambat, _ = decimal.NewFromString(pt)
		hg.PotAlpa, _ = decimal.NewFromString(pa)
		hg.PotKasbon, _ = decimal.NewFromString(pk)
		hg.Koreksi, _ = decimal.NewFromString(kor)
		hg.Total, _ = decimal.NewFromString(tot)
		list = append(list, hg)
	}
	return list, nil
}

func (r *PeriodRepository) GetPeriodAnomalies(ctx context.Context, periodID int) ([]string, error) {
	query := `
		SELECT p.kode, p.nama, a.tanggal, a.jam_masuk, a.jam_keluar
		FROM absensi a
		JOIN pekerja p ON a.pekerja_id = p.id
		WHERE a.periode_id = ?
		  AND a.status = 'HADIR'
		  AND (
			  a.jam_masuk IS NULL 
			  OR a.jam_keluar IS NULL 
			  OR TIMESTAMPDIFF(MINUTE, a.jam_masuk, a.jam_keluar) > 960
		  )
		ORDER BY a.tanggal ASC, p.kode ASC
	`
	rows, err := r.db.QueryContext(ctx, query, periodID)
	if err != nil {
		return nil, fmt.Errorf("gagal cek data janggal: %w", err)
	}
	defer rows.Close()

	var warnings []string
	for rows.Next() {
		var kode, nama string
		var tgl time.Time
		var jm, jk sql.NullTime
		if err := rows.Scan(&kode, &nama, &tgl, &jm, &jk); err == nil {
			desc := fmt.Sprintf("[%s - %s pada %s]: ", kode, nama, tgl.Format("02/01/2006"))
			if !jm.Valid && !jk.Valid {
				desc += "Status HADIR tanpa jam masuk dan jam keluar"
			} else if !jm.Valid {
				desc += "Status HADIR tanpa jam masuk"
			} else if !jk.Valid {
				desc += "Status HADIR tanpa jam keluar (lembur dihitung 0)"
			} else {
				dur := jk.Time.Sub(jm.Time).Hours()
				desc += fmt.Sprintf("Durasi kerja janggal: %.1f jam (>16 jam)", dur)
			}
			warnings = append(warnings, desc)
		}
	}
	return warnings, nil
}

// AjukanTutup mengajukan penutupan periode dari status CALCULATED
func (r *PeriodRepository) AjukanTutup(ctx context.Context, periodID, actorID int) error {
	res, err := r.db.ExecContext(ctx,
		`UPDATE periode 
		 SET diajukan_oleh = ?, diajukan_pada = NOW() 
		 WHERE id = ? AND status = 'CALCULATED'`,
		actorID, periodID,
	)
	if err != nil {
		return fmt.Errorf("gagal mengajukan penutupan periode: %w", err)
	}
	rows, err := res.RowsAffected()
	if err != nil {
		return err
	}
	if rows == 0 {
		return errors.New("periode tidak ditemukan atau status bukan CALCULATED")
	}
	return nil
}

// SetujuiDanTutup menutup periode permanen (status CLOSED) oleh pemilik
func (r *PeriodRepository) SetujuiDanTutup(ctx context.Context, periodID, actorID int) error {
	res, err := r.db.ExecContext(ctx,
		`UPDATE periode 
		 SET status = 'CLOSED', ditutup_oleh = ?, ditutup_pada = NOW() 
		 WHERE id = ? AND status = 'CALCULATED'`,
		actorID, periodID,
	)
	if err != nil {
		return fmt.Errorf("gagal menutup periode: %w", err)
	}
	rows, err := res.RowsAffected()
	if err != nil {
		return err
	}
	if rows == 0 {
		return errors.New("periode tidak ditemukan atau status bukan CALCULATED")
	}
	return nil
}

// ResetCalculatedPeriod mengembalikan status periode dari CALCULATED ke OPEN, membatalkan pengajuan, dan menghapus hasil lama (Section 5.9)
func (r *PeriodRepository) ResetCalculatedPeriod(ctx context.Context, periodID int) error {
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()

	res, err := tx.ExecContext(ctx, `
		UPDATE periode 
		SET status = 'OPEN', diajukan_oleh = NULL, diajukan_pada = NULL 
		WHERE id = ? AND status = 'CALCULATED'
	`, periodID)
	if err != nil {
		return err
	}
	rows, err := res.RowsAffected()
	if err != nil {
		return err
	}
	if rows == 0 {
		return nil
	}

	_, _ = tx.ExecContext(ctx, `
		DELETE pk FROM potongan_kasbon pk
		JOIN hasil_gaji hg ON pk.hasil_gaji_id = hg.id
		WHERE hg.periode_id = ?
	`, periodID)

	_, _ = tx.ExecContext(ctx, `
		DELETE rg FROM rincian_gaji rg
		JOIN hasil_gaji hg ON rg.hasil_gaji_id = hg.id
		WHERE hg.periode_id = ?
	`, periodID)

	_, _ = tx.ExecContext(ctx, `DELETE FROM hasil_gaji WHERE periode_id = ?`, periodID)

	return tx.Commit()
}

// ResetCalculatedPeriodForWorkerDate mereset periode CALCULATED yang mencakup pekerja dan tanggal tertentu
func (r *PeriodRepository) ResetCalculatedPeriodForWorkerDate(ctx context.Context, workerID int, date time.Time) error {
	var periodID int
	query := `
		SELECT p.id 
		FROM periode p
		JOIN pekerja k ON k.id = ?
		WHERE p.status = 'CALCULATED'
		  AND ? BETWEEN p.tgl_mulai AND p.tgl_selesai
		  AND p.jenis = CASE k.jenis WHEN 'HARIAN' THEN 'MINGGUAN' ELSE 'BULANAN' END
		LIMIT 1
	`
	err := r.db.QueryRowContext(ctx, query, workerID, date.Format("2006-01-02")).Scan(&periodID)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil
		}
		return err
	}
	return r.ResetCalculatedPeriod(ctx, periodID)
}

// ResetCalculatedPeriodsForWorker mereset seluruh periode CALCULATED untuk jenis pekerja tertentu (misal saat tambah kasbon / upah)
func (r *PeriodRepository) ResetCalculatedPeriodsForWorker(ctx context.Context, workerID int) error {
	query := `
		SELECT p.id 
		FROM periode p
		JOIN pekerja k ON k.id = ?
		WHERE p.status = 'CALCULATED'
		  AND p.jenis = CASE k.jenis WHEN 'HARIAN' THEN 'MINGGUAN' ELSE 'BULANAN' END
	`
	rows, err := r.db.QueryContext(ctx, query, workerID)
	if err != nil {
		return err
	}
	defer rows.Close()

	var pids []int
	for rows.Next() {
		var pid int
		if err := rows.Scan(&pid); err == nil {
			pids = append(pids, pid)
		}
	}
	for _, pid := range pids {
		_ = r.ResetCalculatedPeriod(ctx, pid)
	}
	return nil
}

// IsClosedForWorkerDate mengecek apakah tanggal untuk pekerja tersebut berada dalam periode CLOSED
func (r *PeriodRepository) IsClosedForWorkerDate(ctx context.Context, workerID int, date time.Time) (bool, error) {
	var count int
	query := `
		SELECT COUNT(*) 
		FROM periode p
		JOIN pekerja k ON k.id = ?
		WHERE p.status = 'CLOSED'
		  AND ? BETWEEN p.tgl_mulai AND p.tgl_selesai
		  AND p.jenis = CASE k.jenis WHEN 'HARIAN' THEN 'MINGGUAN' ELSE 'BULANAN' END
	`
	err := r.db.QueryRowContext(ctx, query, workerID, date.Format("2006-01-02")).Scan(&count)
	if err != nil {
		return false, err
	}
	return count > 0, nil
}

// UpdateStatus memperbarui status periode (misal: CALCULATED → CLOSED)
func (r *PeriodRepository) UpdateStatus(ctx context.Context, periodID int, status string) error {
	_, err := r.db.ExecContext(ctx,
		`UPDATE periode SET status = ?, ditutup_pada = NOW() WHERE id = ?`,
		status, periodID,
	)
	if err != nil {
		return fmt.Errorf("gagal update status periode: %w", err)
	}
	return nil
}
