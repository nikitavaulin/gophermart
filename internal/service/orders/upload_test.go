package orders_service_test

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nikitavaulin/gophermart/internal/apperrors"
	"github.com/nikitavaulin/gophermart/internal/models"
	orders_service "github.com/nikitavaulin/gophermart/internal/service/orders"
)

func TestUploadAcceptsValidOrderNumbers(t *testing.T) {
	for _, number := range []string{
		"12345678903",
		"79927398713",
		"18",
		"59",
		"0",
		"00012345678903",
		strings.Repeat("18", 20),
	} {
		t.Run(number, func(t *testing.T) {
			const userID int64 = 42
			called := false
			repo := uploadFunc(func(_ context.Context, id int64, storedNumber string) (bool, error) {
				called = true
				assert.Equal(t, userID, id)
				assert.Equal(t, number, storedNumber)
				return true, nil
			})
			created, err := orders_service.New(repo).Upload(t.Context(), userID, number)

			require.NoError(t, err)
			assert.True(t, created)
			assert.True(t, called)
		})
	}
}

func TestUploadRejectsInvalidOrderNumbers(t *testing.T) {
	tests := []struct {
		name   string
		number string
	}{
		{"empty", ""},
		{"wrong checksum", "12345678904"},
		{"letter", "123A45678903"},
		{"leading space", " 12345678903"},
		{"trailing newline", "12345678903\n"},
		{"unicode digits", "１２３４５６７８９０３"},
		{"positive sign", "+12345678903"},
		{"negative sign", "-12345678903"},
		{"long invalid number", strings.Repeat("18", 20) + "1"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			repo := uploadFunc(func(context.Context, int64, string) (bool, error) {
				t.Fatal("invalid number reached the repository")
				return false, nil
			})
			created, err := orders_service.New(repo).Upload(t.Context(), 42, tt.number)

			assert.ErrorIs(t, err, apperrors.ErrInvalidOrderNumber)
			assert.False(t, created)
		})
	}
}

func TestUploadReturnsRepositoryResult(t *testing.T) {
	dbErr := errors.New("database unavailable")
	tests := []struct {
		name    string
		created bool
		err     error
	}{
		{"new order", true, nil},
		{"same owner", false, nil},
		{"another owner", false, fmt.Errorf("insert order: %w", apperrors.ErrOrderTaken)},
		{"database error", false, dbErr},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			repo := uploadFunc(func(context.Context, int64, string) (bool, error) {
				return tt.created, tt.err
			})
			created, err := orders_service.New(repo).Upload(t.Context(), 42, "12345678903")

			assert.Equal(t, tt.created, created)
			if tt.err == nil {
				require.NoError(t, err)
			} else {
				assert.ErrorIs(t, err, tt.err)
			}
		})
	}
}

type uploadFunc func(context.Context, int64, string) (bool, error)

func (f uploadFunc) Upload(ctx context.Context, userID int64, number string) (bool, error) {
	return f(ctx, userID, number)
}

func (f uploadFunc) List(context.Context, int64) ([]models.Order, error) {
	panic("uploading an order must not list orders")
}
