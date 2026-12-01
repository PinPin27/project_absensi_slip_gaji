package domain

import (
	"time"
)

type Peran string

const (
	PeranAdmin   Peran = "ADMIN"
	PeranPemilik Peran = "PEMILIK"
)

type Pengguna struct {
	ID           int
	Username     string
	PasswordHash string
	Peran        Peran
	Aktif        bool
}

type AuditLog struct {
	ID         int64
	PenggunaID *int
	Username   string // Join pengguna.username for display
	Aksi       string
	Entitas    string
	EntitasID  *int64
	Detail     string
	Waktu      time.Time
}
