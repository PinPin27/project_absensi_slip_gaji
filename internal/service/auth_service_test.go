package service

import (
	"context"
	"testing"

	"golang.org/x/crypto/bcrypt"
	"project_absensi_slip_gaji/internal/config"
	"project_absensi_slip_gaji/internal/domain"
	"project_absensi_slip_gaji/internal/repository"
)

func TestAuthService_PasswordComparison(t *testing.T) {
	rawPassword := "admin123"
	hash, err := bcrypt.GenerateFromPassword([]byte(rawPassword), bcrypt.DefaultCost)
	if err != nil {
		t.Fatalf("Gagal generate bcrypt hash: %v", err)
	}

	err = bcrypt.CompareHashAndPassword(hash, []byte(rawPassword))
	if err != nil {
		t.Errorf("Password harus cocok: %v", err)
	}

	err = bcrypt.CompareHashAndPassword(hash, []byte("wrongpassword"))
	if err == nil {
		t.Errorf("Password salah harus ditolak")
	}
}

func TestAuthService_WithDatabase(t *testing.T) {
	cfg := config.Load()
	db, err := repository.NewDB(cfg.DBDSN)
	if err != nil {
		t.Skip("Database tidak tersedia untuk integration test:", err)
		return
	}
	defer db.Close()

	userRepo := repository.NewUserRepository(db)
	authSvc := NewAuthService(userRepo)
	ctx := context.Background()

	// Tes Login Admin Berhasil
	admin, err := authSvc.Authenticate(ctx, "admin", "admin123")
	if err != nil {
		t.Fatalf("Login admin gagal: %v", err)
	}
	if admin.Username != "admin" || admin.Peran != domain.PeranAdmin {
		t.Errorf("Data admin tidak sesuai: %+v", admin)
	}

	// Tes Login Pemilik Berhasil
	pemilik, err := authSvc.Authenticate(ctx, "pemilik", "owner123")
	if err != nil {
		t.Fatalf("Login pemilik gagal: %v", err)
	}
	if pemilik.Username != "pemilik" || pemilik.Peran != domain.PeranPemilik {
		t.Errorf("Data pemilik tidak sesuai: %+v", pemilik)
	}

	// Tes Login Password Salah
	_, err = authSvc.Authenticate(ctx, "admin", "wrongpass")
	if err != ErrInvalidCredentials {
		t.Errorf("Harus mengembalikan ErrInvalidCredentials, tapi dapat: %v", err)
	}

	// Tes Login Username Tidak Ada
	_, err = authSvc.Authenticate(ctx, "nonexistent", "secret")
	if err != ErrInvalidCredentials {
		t.Errorf("Harus mengembalikan ErrInvalidCredentials, tapi dapat: %v", err)
	}
}
