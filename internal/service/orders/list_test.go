package orders_service_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nikitavaulin/gophermart/internal/models"
	orders_service "github.com/nikitavaulin/gophermart/internal/service/orders"
)

func TestListReturnsUserOrders(t *testing.T) {
	const userID int64 = 42
	latest := time.Date(2020, 12, 10, 12, 15, 45, 0, time.UTC)
	orders := []models.Order{
		{Number: "12345678903", Status: models.OrderStatusNew, UploadedAt: latest},
		{Number: "18", Status: models.OrderStatusProcessing, UploadedAt: latest.Add(-time.Hour)},
	}
	for _, expected := range [][]models.Order{orders, nil} {
		called := false
		repo := listFunc(func(ctx context.Context, id int64) ([]models.Order, error) {
			called = true
			assert.Equal(t, t.Context(), ctx)
			assert.Equal(t, userID, id)
			return expected, nil
		})
		got, err := orders_service.New(repo).List(t.Context(), userID)
		require.NoError(t, err)
		assert.True(t, called)
		assert.Equal(t, expected, got)
	}
}

func TestListReturnsRepositoryError(t *testing.T) {
	dbErr := errors.New("database unavailable")
	repo := listFunc(func(context.Context, int64) ([]models.Order, error) {
		return nil, dbErr
	})
	got, err := orders_service.New(repo).List(t.Context(), 42)

	assert.ErrorIs(t, err, dbErr)
	assert.Empty(t, got)
}

type listFunc func(context.Context, int64) ([]models.Order, error)

func (f listFunc) List(ctx context.Context, userID int64) ([]models.Order, error) {
	return f(ctx, userID)
}

func (f listFunc) Upload(context.Context, int64, string) (bool, error) {
	panic("listing orders must not upload an order")
}
