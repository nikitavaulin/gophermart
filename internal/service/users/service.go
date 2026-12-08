// Package users_service implements user account operations.
package users_service

import (
	"context"

	"github.com/nikitavaulin/gophermart/internal/auth"
)

// UsersRepository creates a user with a zero balance and returns their ID.
type UsersRepository interface {
	CreateUser(ctx context.Context, login, passwordHash string) (int64, error)
}

// UsersService manages user accounts.
type UsersService struct {
	repo       UsersRepository
	jwtManager *auth.JWTManager
}

// New creates a service with its user store and token issuer.
func New(repo UsersRepository, jwtManager *auth.JWTManager) *UsersService {
	return &UsersService{repo: repo, jwtManager: jwtManager}
}
