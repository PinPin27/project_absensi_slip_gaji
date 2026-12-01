package repository

import (
	"context"
	"database/sql"
	"errors"
	"fmt"

	"github.com/shopspring/decimal"
	"project_absensi_slip_gaji/internal/domain"
)

type ReportRepository struct {
	db *sql.DB
}

func NewReportRepository(db *sql.DB) *ReportRepository {
	return &ReportRepository{db: db}
}

// GetPeriodsWithPayroll mengambil daftar periode yang sudah memiliki data hasil_gaji
func (r *ReportRepository) GetPeriodsWithPayroll(ctx context.Context) ([]domain.Periode, error) {
	query := `
		SELECT 
			p.id, p.jenis, p.tgl_mulai, p.tgl_selesai, p.status,
			p.diajukan_oleh, p.diajukan_pada, p.ditutup_oleh, p.ditutup_pada,
			COALESCE(u1.username, ''), COALESCE(u2.username, '')
		FROM periode p
		LEFT JOIN pengguna u1 ON p.diajukan_oleh = u1.id
		LEFT JOIN pengguna u2 ON p.ditutup_oleh = u2.id
		WHERE EXISTS (SELECT 1 FROM hasil_gaji hg WHERE hg.periode_id = p.id)
		ORDER BY p.tgl_selesai DESC, p.id DESC
	`
	rows, err := r.db.QueryContext(ctx, query)
	if err != nil {
		return nil, fmt.Errorf("gagal query periode report: %w", err)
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
			return nil, err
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

// GetSlipByID mengambil data lengkap satu slip gaji berdasarkan hasil_gaji_id
func (r *ReportRepository) GetSlipByID(ctx context.Context, hasilGajiID int) (*domain.SlipGajiData, error) {
	query := `
		SELECT 
			hg.id, hg.periode_id, hg.pekerja_id, p.kode, p.nama, p.jenis,
			hg.hari_hadir, hg.jam_lembur,
			hg.gaji_pokok, hg.lembur, hg.pot_terlambat, hg.pot_alpa, hg.pot_kasbon, hg.koreksi, hg.total,
			hg.dihitung_pada,
			per.jenis, per.tgl_mulai, per.tgl_selesai, per.status,
			p.tgl_mulai, p.tgl_berhenti, p.aktif
		FROM hasil_gaji hg
		JOIN pekerja p ON hg.pekerja_id = p.id
		JOIN periode per ON hg.periode_id = per.id
		WHERE hg.id = ?
	`
	row := r.db.QueryRowContext(ctx, query, hasilGajiID)

	var hg domain.HasilGaji
	var per domain.Periode
	var pek domain.Pekerja
	var gp, lembur, pt, pa, pk, kor, tot string
	var tglBerhenti sql.NullTime
	var aktifInt int

	err := row.Scan(
		&hg.ID, &hg.PeriodeID, &hg.PekerjaID, &hg.PekerjaKode, &hg.PekerjaNama, &hg.PekerjaJenis,
		&hg.HariHadir, &hg.JamLembur,
		&gp, &lembur, &pt, &pa, &pk, &kor, &tot,
		&hg.DihitungPada,
		&per.Jenis, &per.TglMulai, &per.TglSelesai, &per.Status,
		&pek.TglMulai, &tglBerhenti, &aktifInt,
	)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, nil
		}
		return nil, fmt.Errorf("gagal query slip gaji: %w", err)
	}

	hg.GajiPokok, _ = decimal.NewFromString(gp)
	hg.Lembur, _ = decimal.NewFromString(lembur)
	hg.PotTerlambat, _ = decimal.NewFromString(pt)
	hg.PotAlpa, _ = decimal.NewFromString(pa)
	hg.PotKasbon, _ = decimal.NewFromString(pk)
	hg.Koreksi, _ = decimal.NewFromString(kor)
	hg.Total, _ = decimal.NewFromString(tot)

	per.ID = hg.PeriodeID
	pek.ID = hg.PekerjaID
	pek.Kode = hg.PekerjaKode
	pek.Nama = hg.PekerjaNama
	pek.Jenis = domain.JenisPekerja(hg.PekerjaJenis)
	pek.Aktif = aktifInt == 1
	if tglBerhenti.Valid {
		pek.TglBerhenti = &tglBerhenti.Time
	}

	// Ambil rincian_gaji
	rincian, err := r.GetRincianGaji(ctx, hg.ID)
	if err != nil {
		return nil, err
	}

	return &domain.SlipGajiData{
		HasilGaji: hg,
		Periode:   per,
		Pekerja:   pek,
		Rincian:   rincian,
	}, nil
}

// GetRincianGaji mengambil semua rincian komponen gaji untuk satu hasil_gaji_id
func (r *ReportRepository) GetRincianGaji(ctx context.Context, hasilGajiID int) ([]domain.RincianGaji, error) {
	query := `
		SELECT 
			id, hasil_gaji_id, komponen, tanggal, COALESCE(keterangan, ''),
			qty, tarif, jumlah, absensi_id, koreksi_id
		FROM rincian_gaji
		WHERE hasil_gaji_id = ?
		ORDER BY id ASC
	`
	rows, err := r.db.QueryContext(ctx, query, hasilGajiID)
	if err != nil {
		return nil, fmt.Errorf("gagal query rincian gaji: %w", err)
	}
	defer rows.Close()

	var list []domain.RincianGaji
	for rows.Next() {
		var rg domain.RincianGaji
		var tgl sql.NullTime
		var qtyStr, tarifStr sql.NullString
		var jlhStr string
		var absID, korID sql.NullInt64

		err := rows.Scan(
			&rg.ID, &rg.HasilGajiID, &rg.Komponen, &tgl, &rg.Keterangan,
			&qtyStr, &tarifStr, &jlhStr, &absID, &korID,
		)
		if err != nil {
			return nil, err
		}
		if tgl.Valid {
			rg.Tanggal = &tgl.Time
		}
		if qtyStr.Valid {
			v, _ := decimal.NewFromString(qtyStr.String)
			rg.Qty = &v
		}
		if tarifStr.Valid {
			v, _ := decimal.NewFromString(tarifStr.String)
			rg.Tarif = &v
		}
		rg.Jumlah, _ = decimal.NewFromString(jlhStr)
		if absID.Valid {
			v := int(absID.Int64)
			rg.AbsensiID = &v
		}
		if korID.Valid {
			v := int(korID.Int64)
			rg.KoreksiID = &v
		}
		list = append(list, rg)
	}
	return list, nil
}

// GetAllSlipsForPeriod mengambil semua slip gaji dalam satu periode
func (r *ReportRepository) GetAllSlipsForPeriod(ctx context.Context, periodID int) ([]domain.SlipGajiData, error) {
	// Ambil semua hasil_gaji untuk periode
	query := `SELECT id FROM hasil_gaji WHERE periode_id = ? ORDER BY id ASC`
	rows, err := r.db.QueryContext(ctx, query, periodID)
	if err != nil {
		return nil, fmt.Errorf("gagal query daftar hasil gaji periode: %w", err)
	}
	defer rows.Close()

	var ids []int
	for rows.Next() {
		var id int
		if err := rows.Scan(&id); err == nil {
			ids = append(ids, id)
		}
	}

	var slips []domain.SlipGajiData
	for _, id := range ids {
		slip, err := r.GetSlipByID(ctx, id)
		if err != nil {
			return nil, err
		}
		if slip != nil {
			slips = append(slips, *slip)
		}
	}
	return slips, nil
}

// GetRekapPeriode mengambil rekapitulasi biaya gaji dan lembur untuk satu periode
func (r *ReportRepository) GetRekapPeriode(ctx context.Context, periodID int) (*domain.RekapPeriodeData, error) {
	// 1. Ambil Periode
	pQuery := `
		SELECT 
			p.id, p.jenis, p.tgl_mulai, p.tgl_selesai, p.status,
			p.diajukan_oleh, p.diajukan_pada, p.ditutup_oleh, p.ditutup_pada,
			COALESCE(u1.username, ''), COALESCE(u2.username, '')
		FROM periode p
		LEFT JOIN pengguna u1 ON p.diajukan_oleh = u1.id
		LEFT JOIN pengguna u2 ON p.ditutup_oleh = u2.id
		WHERE p.id = ?
	`
	var p domain.Periode
	var dOleh, tOleh sql.NullInt64
	var dPada, tPada sql.NullTime
	var dNama, tNama string
	err := r.db.QueryRowContext(ctx, pQuery, periodID).Scan(
		&p.ID, &p.Jenis, &p.TglMulai, &p.TglSelesai, &p.Status,
		&dOleh, &dPada, &tOleh, &tPada,
		&dNama, &tNama,
	)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, nil
		}
		return nil, fmt.Errorf("gagal query periode rekap: %w", err)
	}
	if dOleh.Valid {
		v := int(dOleh.Int64)
		p.DiajukanOleh = &v
	}
	if dPada.Valid {
		p.DiajukanPada = &dPada.Time
	}
	if tOleh.Valid {
		v := int(tOleh.Int64)
		p.DitutupOleh = &v
	}
	if tPada.Valid {
		p.DitutupPada = &tPada.Time
	}
	p.DiajukanOlehNama = dNama
	p.DitutupOlehNama = tNama

	// 2. Ambil Daftar Pekerja Hasil Gaji
	hgQuery := `
		SELECT 
			hg.id, hg.periode_id, hg.pekerja_id, pek.kode, pek.nama, pek.jenis,
			hg.hari_hadir, hg.jam_lembur,
			hg.gaji_pokok, hg.lembur, hg.pot_terlambat, hg.pot_alpa, hg.pot_kasbon, hg.koreksi, hg.total,
			hg.dihitung_pada
		FROM hasil_gaji hg
		JOIN pekerja pek ON hg.pekerja_id = pek.id
		WHERE hg.periode_id = ?
		ORDER BY pek.kode ASC
	`
	rows, err := r.db.QueryContext(ctx, hgQuery, periodID)
	if err != nil {
		return nil, fmt.Errorf("gagal query hasil gaji rekap: %w", err)
	}
	defer rows.Close()

	var daftar []domain.HasilGaji
	rekap := &domain.RekapPeriodeData{
		Periode: p,
		SummaryTotal: domain.RekapJenisSummary{
			Jenis: "TOTAL_KESELURUHAN",
		},
		SummaryHarian: domain.RekapJenisSummary{
			Jenis: "HARIAN",
		},
		SummaryBulanan: domain.RekapJenisSummary{
			Jenis: "BULANAN",
		},
	}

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

		daftar = append(daftar, hg)

		// Akumulasi Total Keseluruhan
		rekap.SummaryTotal.JumlahPekerja++
		rekap.SummaryTotal.TotalGajiPokok = rekap.SummaryTotal.TotalGajiPokok.Add(hg.GajiPokok)
		rekap.SummaryTotal.TotalLembur = rekap.SummaryTotal.TotalLembur.Add(hg.Lembur)
		rekap.SummaryTotal.TotalPotTerlambat = rekap.SummaryTotal.TotalPotTerlambat.Add(hg.PotTerlambat)
		rekap.SummaryTotal.TotalPotAlpa = rekap.SummaryTotal.TotalPotAlpa.Add(hg.PotAlpa)
		rekap.SummaryTotal.TotalPotKasbon = rekap.SummaryTotal.TotalPotKasbon.Add(hg.PotKasbon)
		rekap.SummaryTotal.TotalKoreksi = rekap.SummaryTotal.TotalKoreksi.Add(hg.Koreksi)
		rekap.SummaryTotal.TotalBersih = rekap.SummaryTotal.TotalBersih.Add(hg.Total)

		// Akumulasi Per Jenis
		if hg.PekerjaJenis == string(domain.JenisHarian) {
			rekap.SummaryHarian.JumlahPekerja++
			rekap.SummaryHarian.TotalGajiPokok = rekap.SummaryHarian.TotalGajiPokok.Add(hg.GajiPokok)
			rekap.SummaryHarian.TotalLembur = rekap.SummaryHarian.TotalLembur.Add(hg.Lembur)
			rekap.SummaryHarian.TotalPotTerlambat = rekap.SummaryHarian.TotalPotTerlambat.Add(hg.PotTerlambat)
			rekap.SummaryHarian.TotalPotAlpa = rekap.SummaryHarian.TotalPotAlpa.Add(hg.PotAlpa)
			rekap.SummaryHarian.TotalPotKasbon = rekap.SummaryHarian.TotalPotKasbon.Add(hg.PotKasbon)
			rekap.SummaryHarian.TotalKoreksi = rekap.SummaryHarian.TotalKoreksi.Add(hg.Koreksi)
			rekap.SummaryHarian.TotalBersih = rekap.SummaryHarian.TotalBersih.Add(hg.Total)
		} else {
			rekap.SummaryBulanan.JumlahPekerja++
			rekap.SummaryBulanan.TotalGajiPokok = rekap.SummaryBulanan.TotalGajiPokok.Add(hg.GajiPokok)
			rekap.SummaryBulanan.TotalLembur = rekap.SummaryBulanan.TotalLembur.Add(hg.Lembur)
			rekap.SummaryBulanan.TotalPotTerlambat = rekap.SummaryBulanan.TotalPotTerlambat.Add(hg.PotTerlambat)
			rekap.SummaryBulanan.TotalPotAlpa = rekap.SummaryBulanan.TotalPotAlpa.Add(hg.PotAlpa)
			rekap.SummaryBulanan.TotalPotKasbon = rekap.SummaryBulanan.TotalPotKasbon.Add(hg.PotKasbon)
			rekap.SummaryBulanan.TotalKoreksi = rekap.SummaryBulanan.TotalKoreksi.Add(hg.Koreksi)
			rekap.SummaryBulanan.TotalBersih = rekap.SummaryBulanan.TotalBersih.Add(hg.Total)
		}
	}

	rekap.DaftarPekerja = daftar
	return rekap, nil
}

