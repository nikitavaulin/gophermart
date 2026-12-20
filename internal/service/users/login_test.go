package users_service_test

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/nikitavaulin/gophermart/internal/apperrors"
	"github.com/nikitavaulin/gophermart/internal/auth"
	"github.com/nikitavaulin/gophermart/internal/service/users"
)

func TestLoginIssuesTokenForExistingUser(t *testing.T) {
	const userID int64 = 42
	ctx := t.Context()
	hash, err := auth.HashPassword("my password")
	require.NoError(t, err)
	store := userLookupFunc(func(gotCtx context.Context, login string) (int64, string, error) {
		require.Equal(t, ctx, gotCtx)
		require.Equal(t, "gopher", login)
		return userID, hash, nil
	})
	jwtManager := newTestJWTManager(t)
	service := users_service.New(store, jwtManager)

	token, err := service.Login(ctx, "gopher", "my password")

	require.NoError(t, err)
	gotUserID, err := jwtManager.UserID(token)
	require.NoError(t, err)
	require.Equal(t, userID, gotUserID)
}

func TestLoginRejectsInvalidCredentials(t *testing.T) {
	tests := []struct {
		name     string
		login    string
		password string
	}{
		{name: "missing login", password: "pw"},
		{name: "blank login", login: " ", password: "pw"},
		{name: "login with NUL", login: "a\x00b", password: "pw"},
		{name: "empty password", login: "gopher"},
		{name: "password exceeds bcrypt byte limit", login: "gopher", password: strings.Repeat("ø", 37)},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			store := userLookupFunc(func(context.Context, string) (int64, string, error) {
				t.Fatal("invalid credentials reached the store")
				return 0, "", nil
			})
			service := users_service.New(store, newTestJWTManager(t))

			token, err := service.Login(t.Context(), tt.login, tt.password)

			require.ErrorIs(t, err, apperrors.ErrInvalidCredentials)
			require.Empty(t, token)
		})
	}
}

func TestLoginHandlesFailures(t *testing.T) {
	hash, err := auth.HashPassword("correct password")
	require.NoError(t, err)
	storageErr := errors.New("database unavailable")
	tests := []struct {
		name       string
		hash       string
		storageErr error
		wantErr    error
	}{
		{"unknown login", "", fmt.Errorf("lookup: %w", apperrors.ErrUserNotFound), apperrors.ErrAuthenticationFailed},
		{"wrong password", hash, nil, apperrors.ErrAuthenticationFailed},
		{"database unavailable", "", storageErr, storageErr},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			store := userLookupFunc(func(context.Context, string) (int64, string, error) {
				return 42, tt.hash, tt.storageErr
			})
			service := users_service.New(store, newTestJWTManager(t))

			token, err := service.Login(t.Context(), "gopher", "wrong password")

			require.ErrorIs(t, err, tt.wantErr)
			require.Empty(t, token)
		})
	}
}

func TestLoginRejectsInvalidStoredHash(t *testing.T) {
	store := userLookupFunc(func(context.Context, string) (int64, string, error) {
		return 42, "invalid hash", nil
	})
	service := users_service.New(store, newTestJWTManager(t))

	token, err := service.Login(t.Context(), "gopher", "pw")

	require.ErrorContains(t, err, "verify login password")
	require.NotErrorIs(t, err, apperrors.ErrAuthenticationFailed)
	require.Empty(t, token)
}

type userLookupFunc func(context.Context, string) (int64, string, error)

func (f userLookupFunc) FindByLogin(ctx context.Context, login string) (int64, string, error) {
	return f(ctx, login)
}

func (f userLookupFunc) CreateUser(context.Context, string, string) (int64, error) {
	panic("login must not create a user")
}
