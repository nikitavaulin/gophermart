package users_service

import (
	"context"
	"fmt"

	"github.com/nikitavaulin/gophermart/internal/apperrors"
	"github.com/nikitavaulin/gophermart/internal/auth"
)

// Register creates a user and returns an authentication token.
func (s *UsersService) Register(ctx context.Context, login, password string) (string, error) {
	if !validCredentials(login, password) {
		return "", apperrors.ErrInvalidCredentials
	}

	hash, err := auth.HashPassword(password)
	if err != nil {
		return "", fmt.Errorf("hash registration password: %w", err)
	}

	id, err := s.repo.CreateUser(ctx, login, hash)
	if err != nil {
		return "", fmt.Errorf("store registration: %w", err)
	}

	token, err := s.jwtManager.Issue(id)
	if err != nil {
		return "", fmt.Errorf("issue registration token: %w", err)
	}
	return token, nil
}
