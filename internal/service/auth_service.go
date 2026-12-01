package service

import (
	"context"
	"errors"
	"fmt"

	"golang.org/x/crypto/bcrypt"
	"project_absensi_slip_gaji/internal/domain"
	"project_absensi_slip_gaji/internal/repository"
)

var (
	ErrInvalidCredentials = errors.New("nama pengguna atau kata sandi salah")
	ErrUserInactive       = errors.New("akun pengguna telah dinonaktifkan")
)

type AuthService struct {
	userRepo *repository.UserRepository
}

func NewAuthService(userRepo *repository.UserRepository) *AuthService {
	return &AuthService{userRepo: userRepo}
}

func (s *AuthService) Authenticate(ctx context.Context, username, password string) (*domain.Pengguna, error) {
	u, err := s.userRepo.GetByUsername(ctx, username)
	if err != nil {
		return nil, fmt.Errorf("autentikasi gagal: %w", err)
	}
	if u == nil {
		return nil, ErrInvalidCredentials
	}

	if !u.Aktif {
		return nil, ErrUserInactive
	}

	err = bcrypt.CompareHashAndPassword([]byte(u.PasswordHash), []byte(password))
	if err != nil {
		return nil, ErrInvalidCredentials
	}

	return u, nil
}

func (s *AuthService) GetUserByID(ctx context.Context, id int) (*domain.Pengguna, error) {
	return s.userRepo.GetByID(ctx, id)
}

func (s *AuthService) HashPassword(password string) (string, error) {
	bytes, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.DefaultCost)
	return string(bytes), err
}
