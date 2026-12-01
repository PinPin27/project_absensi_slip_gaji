package domain

import (
	"time"
)

type StatusAbsensi string

const (
	StatusHadir StatusAbsensi = "HADIR"
	StatusAlpa  StatusAbsensi = "ALPA"
	StatusSakit StatusAbsensi = "SAKIT"
	StatusIzin  StatusAbsensi = "IZIN"
	StatusCuti  StatusAbsensi = "CUTI"
)

type Periode struct {
	ID               int
	Jenis            string // MINGGUAN / BULANAN
	TglMulai         time.Time
	TglSelesai       time.Time
	Status           string // OPEN / CALCULATED / CLOSED
	DiajukanOleh     *int
	DiajukanOlehNama string
	DiajukanPada     *time.Time
	DitutupOleh      *int
	DitutupOlehNama  string
	DitutupPada      *time.Time
}

type Absensi struct {
	ID             int
	PekerjaID      int
	PekerjaKode    string
	PekerjaNama    string
	PekerjaJenis   string
	Tanggal        time.Time
	ShiftID        int
	ShiftNama      string
	PeriodeID      int
	Status         StatusAbsensi
	JamMasuk       *time.Time
	JamKeluar      *time.Time
	MenitTerlambat int
	MenitLembur    int
	Catatan        string
}

type AbsensiRowItem struct {
	Pekerja          Pekerja
	HasJadwal        bool
	ScheduledShiftID int
	Absensi          *Absensi
	IsJanggal        bool
	JanggalAlasan    string
	IsTerlambat      bool
}

type HalamanAbsensi struct {
	Tanggal           time.Time
	TanggalStr        string
	NamaHari          string
	IsSunday          bool
	IsHoliday         bool
	HolidayKeterangan string
	IsClosed          bool
	ClosedPeriodText  string
	PeriodeHarian     *Periode
	PeriodeBulanan    *Periode
	Rows              []AbsensiRowItem
	Shifts            []Shift
}
