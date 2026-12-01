package pdf

import (
	"bytes"
	"fmt"
	"time"

	"github.com/go-pdf/fpdf"
	"project_absensi_slip_gaji/internal/domain"
	"project_absensi_slip_gaji/internal/format"
)

// GenerateSlipPDF menghasilkan file PDF untuk satu slip gaji pekerja
func GenerateSlipPDF(data *domain.SlipGajiData) ([]byte, error) {
	pdf := fpdf.New("P", "mm", "A4", "")
	pdf.SetMargins(15, 15, 15)
	pdf.AddPage()

	// Header Perusahaan
	pdf.SetFont("Arial", "B", 16)
	pdf.CellFormat(0, 7, "KONVEKSI MITRA JAYA", "", 1, "C", false, 0, "")

	pdf.SetFont("Arial", "", 10)
	pdf.CellFormat(0, 5, "Sistem Penggajian Pekerja Harian & Shift", "", 1, "C", false, 0, "")
	pdf.SetFont("Arial", "B", 12)
	pdf.CellFormat(0, 6, "SLIP GAJI KARYAWAN", "", 1, "C", false, 0, "")

	// Garis Pemisah (Aksen Coklat Tipis bila perlu, atau abu-abu/hitam)
	pdf.SetDrawColor(107, 74, 58) // --coklat-700
	pdf.SetLineWidth(0.6)
	pdf.Line(15, pdf.GetY()+2, 195, pdf.GetY()+2)
	pdf.Ln(4)

	// Informasi Pekerja & Periode
	pdf.SetFont("Arial", "", 9)
	yStart := pdf.GetY()

	// Kolom Kiri
	pdf.SetXY(15, yStart)
	pdf.CellFormat(25, 5, "Nama", "", 0, "L", false, 0, "")
	pdf.CellFormat(3, 5, ":", "", 0, "L", false, 0, "")
	pdf.SetFont("Arial", "B", 9)
	pdf.CellFormat(60, 5, data.Pekerja.Nama, "", 1, "L", false, 0, "")

	pdf.SetFont("Arial", "", 9)
	pdf.SetX(15)
	pdf.CellFormat(25, 5, "Kode Pekerja", "", 0, "L", false, 0, "")
	pdf.CellFormat(3, 5, ":", "", 0, "L", false, 0, "")
	pdf.CellFormat(60, 5, data.Pekerja.Kode, "", 1, "L", false, 0, "")

	pdf.SetX(15)
	pdf.CellFormat(25, 5, "Jenis Pekerja", "", 0, "L", false, 0, "")
	pdf.CellFormat(3, 5, ":", "", 0, "L", false, 0, "")
	pdf.CellFormat(60, 5, string(data.Pekerja.Jenis), "", 1, "L", false, 0, "")

	// Kolom Kanan
	pdf.SetXY(110, yStart)
	pdf.CellFormat(28, 5, "Periode Gaji", "", 0, "L", false, 0, "")
	pdf.CellFormat(3, 5, ":", "", 0, "L", false, 0, "")
	pdf.CellFormat(50, 5, fmt.Sprintf("%s (%s s/d %s)", data.Periode.Jenis,
		format.TanggalID(data.Periode.TglMulai), format.TanggalID(data.Periode.TglSelesai)), "", 1, "L", false, 0, "")

	pdf.SetXY(110, pdf.GetY())
	pdf.CellFormat(28, 5, "Status Periode", "", 0, "L", false, 0, "")
	pdf.CellFormat(3, 5, ":", "", 0, "L", false, 0, "")
	pdf.CellFormat(50, 5, data.Periode.Status, "", 1, "L", false, 0, "")

	pdf.SetXY(110, pdf.GetY())
	pdf.CellFormat(28, 5, "Kehadiran", "", 0, "L", false, 0, "")
	pdf.CellFormat(3, 5, ":", "", 0, "L", false, 0, "")
	pdf.CellFormat(50, 5, fmt.Sprintf("%d Hari Hadir, %d Jam Lembur", data.HasilGaji.HariHadir, data.HasilGaji.JamLembur), "", 1, "L", false, 0, "")

	pdf.Ln(4)

	// Ringkasan Komponen
	pdf.SetDrawColor(217, 199, 184) // --coklat-300
	pdf.SetFillColor(241, 232, 223) // --coklat-100
	pdf.SetFont("Arial", "B", 9)

	// Header Tabel Komponen
	pdf.CellFormat(45, 6, "Komponen", "1", 0, "L", true, 0, "")
	pdf.CellFormat(65, 6, "Keterangan / Tanggal", "1", 0, "L", true, 0, "")
	pdf.CellFormat(20, 6, "Qty", "1", 0, "R", true, 0, "")
	pdf.CellFormat(25, 6, "Tarif", "1", 0, "R", true, 0, "")
	pdf.CellFormat(25, 6, "Jumlah", "1", 1, "R", true, 0, "")

	pdf.SetFont("Arial", "", 8)
	pdf.SetFillColor(255, 255, 255)

	if len(data.Rincian) > 0 {
		for _, r := range data.Rincian {
			ket := r.Keterangan
			if r.Tanggal != nil {
				ket = fmt.Sprintf("[%s] %s", format.TanggalID(*r.Tanggal), ket)
			}
			qtyStr := "-"
			if r.Qty != nil {
				qtyStr = r.Qty.StringFixed(0)
			}
			tarifStr := "-"
			if r.Tarif != nil {
				tarifStr = format.Rupiah(*r.Tarif)
			}

			pdf.CellFormat(45, 5, string(r.Komponen), "1", 0, "L", false, 0, "")
			pdf.CellFormat(65, 5, ket, "1", 0, "L", false, 0, "")
			pdf.CellFormat(20, 5, qtyStr, "1", 0, "R", false, 0, "")
			pdf.CellFormat(25, 5, tarifStr, "1", 0, "R", false, 0, "")
			pdf.CellFormat(25, 5, format.Rupiah(r.Jumlah), "1", 1, "R", false, 0, "")
		}
	} else {
		// Jika rincian belum terurai, tampilkan ringkasan hasil gaji
		pdf.CellFormat(155, 5, "Gaji Pokok", "1", 0, "L", false, 0, "")
		pdf.CellFormat(25, 5, format.Rupiah(data.HasilGaji.GajiPokok), "1", 1, "R", false, 0, "")

		if data.HasilGaji.Lembur.IsPositive() {
			pdf.CellFormat(155, 5, "Upah Lembur", "1", 0, "L", false, 0, "")
			pdf.CellFormat(25, 5, format.Rupiah(data.HasilGaji.Lembur), "1", 1, "R", false, 0, "")
		}
		if data.HasilGaji.PotTerlambat.IsPositive() {
			pdf.CellFormat(155, 5, "Potongan Terlambat", "1", 0, "L", false, 0, "")
			pdf.CellFormat(25, 5, format.Rupiah(data.HasilGaji.PotTerlambat.Neg()), "1", 1, "R", false, 0, "")
		}
		if data.HasilGaji.PotAlpa.IsPositive() {
			pdf.CellFormat(155, 5, "Potongan Alpa", "1", 0, "L", false, 0, "")
			pdf.CellFormat(25, 5, format.Rupiah(data.HasilGaji.PotAlpa.Neg()), "1", 1, "R", false, 0, "")
		}
		if data.HasilGaji.PotKasbon.IsPositive() {
			pdf.CellFormat(155, 5, "Potongan Kasbon", "1", 0, "L", false, 0, "")
			pdf.CellFormat(25, 5, format.Rupiah(data.HasilGaji.PotKasbon.Neg()), "1", 1, "R", false, 0, "")
		}
		if !data.HasilGaji.Koreksi.IsZero() {
			pdf.CellFormat(155, 5, "Koreksi Gaji", "1", 0, "L", false, 0, "")
			pdf.CellFormat(25, 5, format.Rupiah(data.HasilGaji.Koreksi), "1", 1, "R", false, 0, "")
		}
	}

	// Baris Total
	pdf.SetFont("Arial", "B", 10)
	pdf.SetFillColor(241, 232, 223)
	pdf.CellFormat(155, 7, "TOTAL GAJI DITERIMA", "1", 0, "R", true, 0, "")
	pdf.CellFormat(25, 7, format.Rupiah(data.HasilGaji.Total), "1", 1, "R", true, 0, "")

	pdf.Ln(10)

	// Tanda Tangan
	pdf.SetFont("Arial", "", 9)
	ySign := pdf.GetY()

	pdf.SetXY(25, ySign)
	pdf.CellFormat(50, 5, "Penerima / Karyawan,", "", 1, "C", false, 0, "")
	pdf.SetXY(25, ySign+20)
	pdf.SetFont("Arial", "B", 9)
	pdf.CellFormat(50, 5, fmt.Sprintf("( %s )", data.Pekerja.Nama), "", 1, "C", false, 0, "")

	pdf.SetFont("Arial", "", 9)
	pdf.SetXY(120, ySign)
	pdf.CellFormat(60, 5, fmt.Sprintf("Dicetak: %s", time.Now().Format("02/01/2006")), "", 1, "C", false, 0, "")
	pdf.SetXY(120, ySign+5)
	pdf.CellFormat(60, 5, "Konveksi Mitra Jaya,", "", 1, "C", false, 0, "")
	pdf.SetXY(120, ySign+20)
	pdf.SetFont("Arial", "B", 9)
	pdf.CellFormat(60, 5, "( Manajemen / Pemilik )", "", 1, "C", false, 0, "")

	var buf bytes.Buffer
	err := pdf.Output(&buf)
	if err != nil {
		return nil, fmt.Errorf("gagal merender slip pdf: %w", err)
	}
	return buf.Bytes(), nil
}

