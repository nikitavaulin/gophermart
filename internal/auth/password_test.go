package auth_test

import (
	"testing"

	"github.com/stretchr/testify/require"
	"golang.org/x/crypto/bcrypt"

	"github.com/nikitavaulin/gophermart/internal/apperrors"
	"github.com/nikitavaulin/gophermart/internal/auth"
)

func TestVerifyPassword(t *testing.T) {
	hash, err := auth.HashPassword("correct password")
	require.NoError(t, err)
	cost, err := bcrypt.Cost([]byte(hash))
	require.NoError(t, err)
	require.Equal(t, bcrypt.DefaultCost, cost)

	require.NoError(t, auth.VerifyPassword(hash, "correct password"))
	require.ErrorIs(t, auth.VerifyPassword(hash, "wrong password"), apperrors.ErrAuthenticationFailed)
	require.ErrorIs(t, auth.VerifyPassword("invalid hash", "correct password"), bcrypt.ErrHashTooShort)
}
