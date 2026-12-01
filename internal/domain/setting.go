package domain

import (
	"time"
)

type Shift struct {
	ID         int
	Nama       string
	JamMulai   string // HH:MM:SS
	JamSelesai string // HH:MM:SS
}

type HariLibur struct {
	ID         int
	Tanggal    time.Time
	Keterangan string
}

type Pengaturan struct {
	Kunci      string
	Nilai      string
	Keterangan string
}
