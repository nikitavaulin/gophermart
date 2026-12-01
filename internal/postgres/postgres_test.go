package postgres_test

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nikitavaulin/gophermart/internal/postgres"
)

func TestOpenRejectsMissingDatabaseURI(t *testing.T) {
	pool, err := postgres.Open(t.Context(), "")

	require.ErrorIs(t, err, postgres.ErrMissingDatabaseURI)
	assert.Nil(t, pool)
}

func TestOpenRejectsInvalidDatabaseURI(t *testing.T) {
	const databaseURI = "postgres://user:example-password@127.0.0.1:invalid/gophermart"
	pool, err := postgres.Open(t.Context(), databaseURI)

	require.ErrorIs(t, err, postgres.ErrInvalidDatabaseURI)
	assert.NotContains(t, err.Error(), "example-password")
	assert.Nil(t, pool)
}

func TestOpenChecksPostgresAvailability(t *testing.T) {
	const databaseURI = "postgres://user@127.0.0.1:1/gophermart?sslmode=disable&connect_timeout=1"
	pool, err := postgres.Open(t.Context(), databaseURI)

	require.ErrorIs(t, err, postgres.ErrPingFailed)
	assert.Nil(t, pool)
}
