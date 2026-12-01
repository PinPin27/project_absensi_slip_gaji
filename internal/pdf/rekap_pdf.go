package pdf

import (
	"bytes"
	"fmt"
	"time"

	"github.com/go-pdf/fpdf"
	"project_absensi_slip_gaji/internal/domain"
	"project_absensi_slip_gaji/internal/format"
)

// GenerateRekapPDF menghasilkan file PDF rekapitulasi biaya penggajian satu periode dalam orientasi Landscape
func GenerateRekapPDF(data *domain.RekapPeriodeData) ([]byte, error) {
	pdf := fpdf.New("L", "mm", "A4", "") // Landscape A4: width 297mm, height 210mm
	pdf.SetMargins(15, 12, 15)
	pdf.AddPage()

	// Header
	pdf.SetFont("Arial", "B", 15)
	pdf.CellFormat(0, 6, "KONVEKSI MITRA JAYA", "", 1, "C", false, 0, "")

	pdf.SetFont("Arial", "", 10)
	pdf.CellFormat(0, 5, "REKAPITULASI BIAYA GAJI & LEMBUR KARYAWAN", "", 1, "C", false, 0, "")

	pdf.SetFont("Arial", "I", 9)
	pdf.CellFormat(0, 5, fmt.Sprintf("Periode: %s (%s s/d %s) | Status: %s | Dicetak: %s",
		data.Periode.Jenis,
		format.TanggalID(data.Periode.TglMulai),
		format.TanggalID(data.Periode.TglSelesai),
		data.Periode.Status,
		time.Now().Format("02/01/2006 15:04"),
	), "", 1, "C", false, 0, "")

	// Garis Pemisah Aksen Coklat
	pdf.SetDrawColor(107, 74, 58) // --coklat-700
	pdf.SetLineWidth(0.5)
	pdf.Line(15, pdf.GetY()+2, 282, pdf.GetY()+2)
	pdf.Ln(4)

	// Ringkasan Biaya per Kelompok
	pdf.SetDrawColor(217, 199, 184)
	pdf.SetFillColor(241, 232, 223)
	pdf.SetFont("Arial", "B", 8)

	pdf.CellFormat(40, 5, "Kategori Pekerja", "1", 0, "L", true, 0, "")
	pdf.CellFormat(20, 5, "Jumlah", "1", 0, "C", true, 0, "")
	pdf.CellFormat(35, 5, "Gaji Pokok", "1", 0, "R", true, 0, "")
	pdf.CellFormat(32, 5, "Lembur", "1", 0, "R", true, 0, "")
	pdf.CellFormat(32, 5, "Pot. Terlambat", "1", 0, "R", true, 0, "")
	pdf.CellFormat(32, 5, "Pot. Alpa", "1", 0, "R", true, 0, "")
	pdf.CellFormat(32, 5, "Pot. Kasbon", "1", 0, "R", true, 0, "")
	pdf.CellFormat(22, 5, "Koreksi", "1", 0, "R", true, 0, "")
	pdf.CellFormat(35, 5, "Total Dibayarkan", "1", 1, "R", true, 0, "")

	pdf.SetFont("Arial", "", 8)
	// Baris Harian
	pdf.CellFormat(40, 5, "Pekerja Harian", "1", 0, "L", false, 0, "")
	pdf.CellFormat(20, 5, fmt.Sprintf("%d org", data.SummaryHarian.JumlahPekerja), "1", 0, "C", false, 0, "")
	pdf.CellFormat(35, 5, format.Rupiah(data.SummaryHarian.TotalGajiPokok), "1", 0, "R", false, 0, "")
	pdf.CellFormat(32, 5, format.Rupiah(data.SummaryHarian.TotalLembur), "1", 0, "R", false, 0, "")
	pdf.CellFormat(32, 5, format.Rupiah(data.SummaryHarian.TotalPotTerlambat), "1", 0, "R", false, 0, "")
	pdf.CellFormat(32, 5, format.Rupiah(data.SummaryHarian.TotalPotAlpa), "1", 0, "R", false, 0, "")
	pdf.CellFormat(32, 5, format.Rupiah(data.SummaryHarian.TotalPotKasbon), "1", 0, "R", false, 0, "")
	pdf.CellFormat(22, 5, format.Rupiah(data.SummaryHarian.TotalKoreksi), "1", 0, "R", false, 0, "")
	pdf.CellFormat(35, 5, format.Rupiah(data.SummaryHarian.TotalBersih), "1", 1, "R", false, 0, "")

	// Baris Bulanan
	pdf.CellFormat(40, 5, "Pekerja Bulanan", "1", 0, "L", false, 0, "")
	pdf.CellFormat(20, 5, fmt.Sprintf("%d org", data.SummaryBulanan.JumlahPekerja), "1", 0, "C", false, 0, "")
	pdf.CellFormat(35, 5, format.Rupiah(data.SummaryBulanan.TotalGajiPokok), "1", 0, "R", false, 0, "")
	pdf.CellFormat(32, 5, format.Rupiah(data.SummaryBulanan.TotalLembur), "1", 0, "R", false, 0, "")
	pdf.CellFormat(32, 5, format.Rupiah(data.SummaryBulanan.TotalPotTerlambat), "1", 0, "R", false, 0, "")
	pdf.CellFormat(32, 5, format.Rupiah(data.SummaryBulanan.TotalPotAlpa), "1", 0, "R", false, 0, "")
	pdf.CellFormat(32, 5, format.Rupiah(data.SummaryBulanan.TotalPotKasbon), "1", 0, "R", false, 0, "")
	pdf.CellFormat(22, 5, format.Rupiah(data.SummaryBulanan.TotalKoreksi), "1", 0, "R", false, 0, "")
	pdf.CellFormat(35, 5, format.Rupiah(data.SummaryBulanan.TotalBersih), "1", 1, "R", false, 0, "")

	// Total Keseluruhan Ringkasan
	pdf.SetFont("Arial", "B", 8)
	pdf.SetFillColor(241, 232, 223)
	pdf.CellFormat(40, 5, "TOTAL BIAYA", "1", 0, "L", true, 0, "")
	pdf.CellFormat(20, 5, fmt.Sprintf("%d org", data.SummaryTotal.JumlahPekerja), "1", 0, "C", true, 0, "")
	pdf.CellFormat(35, 5, format.Rupiah(data.SummaryTotal.TotalGajiPokok), "1", 0, "R", true, 0, "")
	pdf.CellFormat(32, 5, format.Rupiah(data.SummaryTotal.TotalLembur), "1", 0, "R", true, 0, "")
	pdf.CellFormat(32, 5, format.Rupiah(data.SummaryTotal.TotalPotTerlambat), "1", 0, "R", true, 0, "")
	pdf.CellFormat(32, 5, format.Rupiah(data.SummaryTotal.TotalPotAlpa), "1", 0, "R", true, 0, "")
	pdf.CellFormat(32, 5, format.Rupiah(data.SummaryTotal.TotalPotKasbon), "1", 0, "R", true, 0, "")
	pdf.CellFormat(22, 5, format.Rupiah(data.SummaryTotal.TotalKoreksi), "1", 0, "R", true, 0, "")
	pdf.CellFormat(35, 5, format.Rupiah(data.SummaryTotal.TotalBersih), "1", 1, "R", true, 0, "")

	pdf.Ln(4)

	// Tabel Daftar Lengkap Karyawan
	pdf.SetFont("Arial", "B", 8)
	pdf.CellFormat(8, 5, "#", "1", 0, "C", true, 0, "")
	pdf.CellFormat(16, 5, "Kode", "1", 0, "C", true, 0, "")
	pdf.CellFormat(45, 5, "Nama Pekerja", "1", 0, "L", true, 0, "")
	pdf.CellFormat(18, 5, "Jenis", "1", 0, "C", true, 0, "")
	pdf.CellFormat(14, 5, "Hadir", "1", 0, "R", true, 0, "")
	pdf.CellFormat(16, 5, "Lembur", "1", 0, "R", true, 0, "")
	pdf.CellFormat(32, 5, "Gaji Pokok", "1", 0, "R", true, 0, "")
	pdf.CellFormat(30, 5, "Lembur", "1", 0, "R", true, 0, "")
	pdf.CellFormat(30, 5, "Total Potongan", "1", 0, "R", true, 0, "")
	pdf.CellFormat(23, 5, "Koreksi", "1", 0, "R", true, 0, "")
	pdf.CellFormat(35, 5, "Total Bersih", "1", 1, "R", true, 0, "")

	pdf.SetFont("Arial", "", 8)
	for i, hg := range data.DaftarPekerja {
		totPot := hg.PotTerlambat.Add(hg.PotAlpa).Add(hg.PotKasbon)
		potStr := "-"
		if totPot.IsPositive() {
			potStr = format.Rupiah(totPot)
		}
		korStr := "-"
		if !hg.Koreksi.IsZero() {
			korStr = format.Rupiah(hg.Koreksi)
		}

		pdf.CellFormat(8, 5, fmt.Sprintf("%d", i+1), "1", 0, "C", false, 0, "")
		pdf.CellFormat(16, 5, hg.PekerjaKode, "1", 0, "C", false, 0, "")
		pdf.CellFormat(45, 5, hg.PekerjaNama, "1", 0, "L", false, 0, "")
		pdf.CellFormat(18, 5, hg.PekerjaJenis, "1", 0, "C", false, 0, "")
		pdf.CellFormat(14, 5, fmt.Sprintf("%d", hg.HariHadir), "1", 0, "R", false, 0, "")
		pdf.CellFormat(16, 5, fmt.Sprintf("%d j", hg.JamLembur), "1", 0, "R", false, 0, "")
		pdf.CellFormat(32, 5, format.Rupiah(hg.GajiPokok), "1", 0, "R", false, 0, "")
		pdf.CellFormat(30, 5, format.Rupiah(hg.Lembur), "1", 0, "R", false, 0, "")
		pdf.CellFormat(30, 5, potStr, "1", 0, "R", false, 0, "")
		pdf.CellFormat(23, 5, korStr, "1", 0, "R", false, 0, "")
		pdf.CellFormat(35, 5, format.Rupiah(hg.Total), "1", 1, "R", false, 0, "")
	}

	var buf bytes.Buffer
	err := pdf.Output(&buf)
	if err != nil {
		return nil, fmt.Errorf("gagal merender rekap pdf: %w", err)
	}
	return buf.Bytes(), nil
}

