package users_service_test

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
	"golang.org/x/crypto/bcrypt"

	"github.com/nikitavaulin/gophermart/internal/apperrors"
	"github.com/nikitavaulin/gophermart/internal/auth"
	"github.com/nikitavaulin/gophermart/internal/service/users"
)

func TestRegisterCreatesUserAndIssuesToken(t *testing.T) {
	const userID int64 = 42
	ctx := t.Context()
	jwtManager := newTestJWTManager(t)
	store := userStoreFunc(func(gotCtx context.Context, login, hash string) (int64, error) {
		require.Equal(t, ctx, gotCtx)
		require.Equal(t, "gopher", login)
		require.NoError(t, bcrypt.CompareHashAndPassword([]byte(hash), []byte("my password")))
		cost, err := bcrypt.Cost([]byte(hash))
		require.NoError(t, err)
		require.Equal(t, bcrypt.DefaultCost, cost)
		return userID, nil
	})
	service := users_service.New(store, jwtManager)

	token, err := service.Register(ctx, "gopher", "my password")

	require.NoError(t, err)
	gotUserID, err := jwtManager.UserID(token)
	require.NoError(t, err)
	require.Equal(t, userID, gotUserID)
}

func TestRegisterRejectsInvalidCredentials(t *testing.T) {
	tests := []struct {
		name     string
		login    string
		password string
	}{
		{name: "blank login", login: " ", password: "pw"},
		{name: "login with NUL", login: "a\x00b", password: "pw"},
		{name: "empty password", login: "gopher"},
		{name: "password exceeds bcrypt byte limit", login: "gopher", password: strings.Repeat("ø", 37)},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			store := userStoreFunc(func(context.Context, string, string) (int64, error) {
				t.Fatal("invalid credentials reached the store")
				return 0, nil
			})
			service := users_service.New(store, newTestJWTManager(t))

			token, err := service.Register(t.Context(), tt.login, tt.password)

			require.ErrorIs(t, err, apperrors.ErrInvalidCredentials)
			require.Empty(t, token)
		})
	}
}

func TestRegisterHandlesStorageErrors(t *testing.T) {
	storageErr := errors.New("database unavailable")
	tests := []struct {
		name    string
		err     error
		wantErr error
	}{
		{
			name:    "duplicate login",
			err:     fmt.Errorf("create user: %w", apperrors.ErrLoginTaken),
			wantErr: apperrors.ErrLoginTaken,
		},
		{name: "database unavailable", err: storageErr, wantErr: storageErr},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			store := userStoreFunc(func(context.Context, string, string) (int64, error) {
				return 0, tt.err
			})
			service := users_service.New(store, newTestJWTManager(t))

			token, err := service.Register(t.Context(), "gopher", "pw")

			require.ErrorIs(t, err, tt.wantErr)
			require.Empty(t, token)
		})
	}
}

func newTestJWTManager(t *testing.T) *auth.JWTManager {
	t.Helper()
	jwtManager, err := auth.NewJWTManager(strings.Repeat("s", 32))
	require.NoError(t, err)
	return jwtManager
}

type userStoreFunc func(context.Context, string, string) (int64, error)

func (f userStoreFunc) CreateUser(ctx context.Context, login, hash string) (int64, error) {
	return f(ctx, login, hash)
}
