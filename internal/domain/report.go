package domain

import (
	"github.com/shopspring/decimal"
)

type SlipGajiData struct {
	HasilGaji HasilGaji
	Periode   Periode
	Pekerja   Pekerja
	Rincian   []RincianGaji
}

type RekapJenisSummary struct {
	Jenis             string
	JumlahPekerja     int
	TotalGajiPokok    decimal.Decimal
	TotalLembur       decimal.Decimal
	TotalPotTerlambat decimal.Decimal
	TotalPotAlpa      decimal.Decimal
	TotalPotKasbon    decimal.Decimal
	TotalKoreksi      decimal.Decimal
	TotalBersih       decimal.Decimal
}

type RekapPeriodeData struct {
	Periode        Periode
	SummaryTotal   RekapJenisSummary
	SummaryHarian  RekapJenisSummary
	SummaryBulanan RekapJenisSummary
	DaftarPekerja  []HasilGaji
}

