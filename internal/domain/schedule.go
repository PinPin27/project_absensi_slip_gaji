package domain

import (
	"time"
)

type JadwalShift struct {
	ID        int
	PekerjaID int
	Tanggal   time.Time
	ShiftID   int
	ShiftNama string
}

type HariKolom struct {
	Tanggal      time.Time
	TanggalStr   string // YYYY-MM-DD
	NamaHari     string // Senin, Selasa, dll
	IsHariLibur  bool
	Keterangan   string
}

type PekerjaJadwalRow struct {
	Pekerja Pekerja
	// Map key: YYYY-MM-DD -> ShiftID (0 jika tidak ada shift / libur)
	Shifts map[string]int
}

type JadwalMingguan struct {
	TglSenin time.Time
	TglSabtu time.Time
	HariList []HariKolom
	Rows     []PekerjaJadwalRow
	Shifts   []Shift
	IsClosed bool // True jika salah satu hari dalam minggu ini berada di periode CLOSED
}
