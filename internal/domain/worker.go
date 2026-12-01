package domain

import (
	"time"

	"github.com/shopspring/decimal"
)

type JenisPekerja string

const (
	JenisHarian  JenisPekerja = "HARIAN"
	JenisBulanan JenisPekerja = "BULANAN"
)

type Pekerja struct {
	ID           int
	Kode         string
	Nama         string
	Jenis        JenisPekerja
	TglMulai     time.Time
	TglBerhenti  *time.Time
	Aktif        bool

	// Field tambahan untuk kemudahan tampilan di UI
	UpahHarianSaatIni  decimal.Decimal
	GajiBulananSaatIni *decimal.Decimal
}

type RiwayatUpah struct {
	ID           int
	PekerjaID    int
	BerlakuMulai time.Time
	UpahHarian   decimal.Decimal
	GajiBulanan  *decimal.Decimal
	Alasan       string
}
