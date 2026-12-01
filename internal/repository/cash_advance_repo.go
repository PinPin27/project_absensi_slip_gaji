package repository

import (
	"context"
	"database/sql"
	"fmt"
	"time"

	"github.com/shopspring/decimal"
	"project_absensi_slip_gaji/internal/domain"
	"project_absensi_slip_gaji/internal/payroll"
)

type CashAdvanceRepository struct {
	db *sql.DB
}

func NewCashAdvanceRepository(db *sql.DB) *CashAdvanceRepository {
	return &CashAdvanceRepository{db: db}
}

func (r *CashAdvanceRepository) Create(ctx context.Context, k *domain.Kasbon) error {
	query := `INSERT INTO kasbon (pekerja_id, tanggal, jumlah, keterangan) VALUES (?, ?, ?, ?)`
	res, err := r.db.ExecContext(ctx, query, k.PekerjaID, k.Tanggal.Format("2006-01-02"), k.Jumlah.String(), k.Keterangan)
	if err != nil {
		return fmt.Errorf("gagal mencatat kasbon: %w", err)
	}
	id, err := res.LastInsertId()
	if err == nil {
		k.ID = int(id)
	}
	return nil
}

// GetAllWorkersSummary mengambil daftar saldo kasbon untuk seluruh pekerja
// Saldo = total kasbon (tanggal <= sekarang) - total potongan dari periode CLOSED
func (r *CashAdvanceRepository) GetAllWorkersSummary(ctx context.Context) ([]domain.Kasbon, error) {
	query := `
		SELECT 
			k.id, k.pekerja_id, p.kode, p.nama, k.tanggal, k.jumlah, COALESCE(k.keterangan, ''),
			COALESCE((
				SELECT SUM(pk.jumlah) 
				FROM potongan_kasbon pk
				JOIN hasil_gaji hg ON pk.hasil_gaji_id = hg.id
				JOIN periode per ON hg.periode_id = per.id
				WHERE pk.kasbon_id = k.id AND per.status = 'CLOSED'
			), 0) as total_potongan
		FROM kasbon k
		JOIN pekerja p ON k.pekerja_id = p.id
		ORDER BY k.tanggal DESC, k.id DESC
	`
	rows, err := r.db.QueryContext(ctx, query)
	if err != nil {
		return nil, fmt.Errorf("gagal query daftar kasbon: %w", err)
	}
	defer rows.Close()

	var result []domain.Kasbon
	for rows.Next() {
		var item domain.Kasbon
		var jStr, pStr string
		err := rows.Scan(
			&item.ID, &item.PekerjaID, &item.PekerjaKode, &item.PekerjaNama,
			&item.Tanggal, &jStr, &item.Keterangan, &pStr,
		)
		if err != nil {
			return nil, fmt.Errorf("gagal scan kasbon: %w", err)
		}
		item.Jumlah, _ = decimal.NewFromString(jStr)
		item.TotalPotongan, _ = decimal.NewFromString(pStr)
		item.SisaSaldo = item.Jumlah.Sub(item.TotalPotongan)
		result = append(result, item)
	}
	return result, nil
}

// GetWorkerHistory mengambil riwayat kasbon pekerja tertentu
func (r *CashAdvanceRepository) GetWorkerHistory(ctx context.Context, workerID int) ([]domain.Kasbon, error) {
	query := `
		SELECT 
			k.id, k.pekerja_id, p.kode, p.nama, k.tanggal, k.jumlah, COALESCE(k.keterangan, ''),
			COALESCE((
				SELECT SUM(pk.jumlah) 
				FROM potongan_kasbon pk
				JOIN hasil_gaji hg ON pk.hasil_gaji_id = hg.id
				JOIN periode per ON hg.periode_id = per.id
				WHERE pk.kasbon_id = k.id AND per.status = 'CLOSED'
			), 0) as total_potongan
		FROM kasbon k
		JOIN pekerja p ON k.pekerja_id = p.id
		WHERE k.pekerja_id = ?
		ORDER BY k.tanggal DESC, k.id DESC
	`
	rows, err := r.db.QueryContext(ctx, query, workerID)
	if err != nil {
		return nil, fmt.Errorf("gagal query riwayat kasbon: %w", err)
	}
	defer rows.Close()

	var result []domain.Kasbon
	for rows.Next() {
		var item domain.Kasbon
		var jStr, pStr string
		err := rows.Scan(
			&item.ID, &item.PekerjaID, &item.PekerjaKode, &item.PekerjaNama,
			&item.Tanggal, &jStr, &item.Keterangan, &pStr,
		)
		if err != nil {
			return nil, fmt.Errorf("gagal scan kasbon: %w", err)
		}
		item.Jumlah, _ = decimal.NewFromString(jStr)
		item.TotalPotongan, _ = decimal.NewFromString(pStr)
		item.SisaSaldo = item.Jumlah.Sub(item.TotalPotongan)
		result = append(result, item)
	}
	return result, nil
}

// GetUnpaidKasbonForPeriod mengambil kasbon aktif (sisa saldo > 0) per tanggal selesai periode (Section 5.7):
// Saldo = kasbon (tanggal <= tgl_selesai) - potongan dari periode CLOSED
func (r *CashAdvanceRepository) GetUnpaidKasbonForPeriod(ctx context.Context, workerID int, tglSelesai time.Time) ([]payroll.KasbonItem, error) {
	query := `
		SELECT 
			k.id, k.tanggal, k.jumlah,
			COALESCE((
				SELECT SUM(pk.jumlah) 
				FROM potongan_kasbon pk
				JOIN hasil_gaji hg ON pk.hasil_gaji_id = hg.id
				JOIN periode per ON hg.periode_id = per.id
				WHERE pk.kasbon_id = k.id AND per.status = 'CLOSED'
			), 0) as total_potongan_closed
		FROM kasbon k
		WHERE k.pekerja_id = ? AND k.tanggal <= ?
		ORDER BY k.tanggal ASC, k.id ASC
	`
	rows, err := r.db.QueryContext(ctx, query, workerID, tglSelesai.Format("2006-01-02"))
	if err != nil {
		return nil, fmt.Errorf("gagal query kasbon belum lunas: %w", err)
	}
	defer rows.Close()

	var items []payroll.KasbonItem
	for rows.Next() {
		var id int
		var tgl time.Time
		var jStr, pStr string
		if err := rows.Scan(&id, &tgl, &jStr, &pStr); err != nil {
			return nil, err
		}
		jumlah, _ := decimal.NewFromString(jStr)
		potonganClosed, _ := decimal.NewFromString(pStr)
		sisa := jumlah.Sub(potonganClosed)
		if sisa.GreaterThan(decimal.Zero) {
			items = append(items, payroll.KasbonItem{
				ID:         id,
				Tanggal:    tgl,
				SisaJumlah: sisa,
			})
		}
	}
	return items, nil
}
