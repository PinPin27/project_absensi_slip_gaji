package domain

import (
	"time"

	"github.com/shopspring/decimal"
)

// LABEL JENIS BARIS DI SLIP.
type KomponenGaji string

const (
	KomponenGajiPokok    KomponenGaji = "GAJI_POKOK"
	KomponenLembur       KomponenGaji = "LEMBUR"
	KomponenPotTerlambat KomponenGaji = "POT_TERLAMBAT"
	KomponenPotAlpa      KomponenGaji = "POT_ALPA"
	KomponenPotKasbon    KomponenGaji = "POT_KASBON"
	KomponenKoreksi      KomponenGaji = "KOREKSI"
)

// HASIL: RINGKASAN GAJI 1 PEKERJA.
type HasilGaji struct {
	ID           int
	PeriodeID    int
	PekerjaID    int
	PekerjaKode  string
	PekerjaNama  string
	PekerjaJenis string
	HariHadir    int
	JamLembur    int
	GajiPokok    decimal.Decimal
	Lembur       decimal.Decimal
	PotTerlambat decimal.Decimal
	PotAlpa      decimal.Decimal
	PotKasbon    decimal.Decimal
	Koreksi      decimal.Decimal
	Total        decimal.Decimal
	DihitungPada time.Time
}

// HASIL: 1 BARIS RINCIAN DI SLIP.
type RincianGaji struct {
	ID          int
	HasilGajiID int
	Komponen    KomponenGaji
	Tanggal     *time.Time
	Keterangan  string
	Qty         *decimal.Decimal
	Tarif       *decimal.Decimal
	Jumlah      decimal.Decimal // Bertanda (potongan negatif)
	AbsensiID   *int
	KoreksiID   *int
}

// DATA KASBON UNTUK HALAMAN WEB.
type Kasbon struct {
	ID            int
	PekerjaID     int
	PekerjaKode   string
	PekerjaNama   string
	Tanggal       time.Time
	Jumlah        decimal.Decimal
	Keterangan    string
	TotalPotongan decimal.Decimal
	SisaSaldo     decimal.Decimal
}

// CATATAN POTONGAN KASBON.
type PotonganKasbon struct {
	ID          int
	KasbonID    int
	HasilGajiID int
	Jumlah      decimal.Decimal
}

// DATA KOREKSI: DIPAKAI BAGIAN KOREKSI.
type Koreksi struct {
	ID                  int
	Jenis               string // ABSENSI / MANUAL
	PekerjaID           int
	PekerjaKode         string
	PekerjaNama         string
	Tanggal             *time.Time
	AbsensiID           *int
	PeriodeAsalID       int
	PeriodeAsalLabel    string
	PeriodeTerapanID    int
	PeriodeTerapanLabel string
	StatusLama          *string
	JamMasukLama        *time.Time
	JamKeluarLama       *time.Time
	StatusBaru          *string
	JamMasukBaru        *time.Time
	JamKeluarBaru       *time.Time
	NilaiLama           *decimal.Decimal
	NilaiBaru           *decimal.Decimal
	Selisih             decimal.Decimal // (+) kurang bayar, (-) lebih bayar
	Alasan              string
	DibuatOleh          int
	DibuatOlehNama      string
	DibuatPada          time.Time
}
