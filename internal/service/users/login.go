package users_service

import (
	"context"
	"errors"
	"fmt"

	"github.com/nikitavaulin/gophermart/internal/apperrors"
	"github.com/nikitavaulin/gophermart/internal/auth"
)

// Login verifies a user's credentials and returns an authentication token.
func (s *UsersService) Login(ctx context.Context, login, password string) (string, error) {
	if !validCredentials(login, password) {
		return "", apperrors.ErrInvalidCredentials
	}

	id, hash, err := s.repo.FindByLogin(ctx, login)
	if errors.Is(err, apperrors.ErrUserNotFound) {
		return "", apperrors.ErrAuthenticationFailed
	}
	if err != nil {
		return "", fmt.Errorf("look up user for login: %w", err)
	}

	if err := auth.VerifyPassword(hash, password); err != nil {
		return "", fmt.Errorf("verify login password: %w", err)
	}

	token, err := s.jwtManager.Issue(id)
	if err != nil {
		return "", fmt.Errorf("issue login token: %w", err)
	}
	return token, nil
}
