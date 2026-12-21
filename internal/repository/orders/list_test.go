package orders_repository_test

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nikitavaulin/gophermart/internal/models"
	orders_repository "github.com/nikitavaulin/gophermart/internal/repository/orders"
)

func TestListPostgres(t *testing.T) {
	pool := testPool(t)
	repo := orders_repository.New(pool)
	ctx := t.Context()
	var first, second, empty int64
	require.NoError(t, pool.QueryRow(ctx, "INSERT INTO users (login, password_hash) VALUES ('first', 'hash') RETURNING id").Scan(&first))
	require.NoError(t, pool.QueryRow(ctx, "INSERT INTO users (login, password_hash) VALUES ('second', 'hash') RETURNING id").Scan(&second))
	require.NoError(t, pool.QueryRow(ctx, "INSERT INTO users (login, password_hash) VALUES ('empty', 'hash') RETURNING id").Scan(&empty))

	// Insert orders out of chronological order, including an order of another user.
	const insert = `
		INSERT INTO orders (number, user_id, status, accrual, uploaded_at) VALUES
		('59', $1, 'PROCESSED', NULL, '2020-12-09T12:15:45Z'),
		('18', $1, 'NEW', NULL, '2020-12-09T12:15:45Z'),
		('0', $2, 'NEW', NULL, '2020-12-11T12:15:45Z'),
		('00012345678903', $1, 'PROCESSED', 12345678901234567890.123456789, '2020-12-10T12:15:45Z'),
		('12345678903', $1, 'PROCESSING', NULL, '2020-12-10T10:15:45Z'),
		('346436439', $1, 'INVALID', NULL, '2020-12-10T09:15:45Z'),
		('9278923470', $1, 'PROCESSED', 0, '2020-12-10T11:15:45Z')
	`
	_, err := pool.Exec(ctx, insert, first, second)
	require.NoError(t, err)

	t.Run("user orders in descending upload time", func(t *testing.T) {
		expected := []struct {
			number     string
			status     models.OrderStatus
			accrual    string
			uploadedAt string
		}{
			{"00012345678903", models.OrderStatusProcessed, "12345678901234567890.123456789", "2020-12-10T12:15:45Z"},
			{"9278923470", models.OrderStatusProcessed, "0", "2020-12-10T11:15:45Z"},
			{"12345678903", models.OrderStatusProcessing, "", "2020-12-10T10:15:45Z"},
			{"346436439", models.OrderStatusInvalid, "", "2020-12-10T09:15:45Z"},
			{"18", models.OrderStatusNew, "", "2020-12-09T12:15:45Z"},
			{"59", models.OrderStatusProcessed, "", "2020-12-09T12:15:45Z"},
		}
		orders, err := repo.List(ctx, first)
		require.NoError(t, err)
		require.Len(t, orders, len(expected))
		for i, want := range expected {
			got := orders[i]
			assert.Equal(t, want.number, got.Number)
			assert.Equal(t, want.status, got.Status)
			assert.Equal(t, want.uploadedAt, got.UploadedAt.UTC().Format(time.RFC3339))
			if want.accrual == "" {
				assert.False(t, got.Accrual.Valid)
			} else {
				assert.True(t, got.Accrual.Valid)
				amount, err := got.Accrual.MarshalJSON()
				require.NoError(t, err)
				assert.Equal(t, want.accrual, string(amount))
			}
		}
	})

	t.Run("isolated user orders", func(t *testing.T) {
		orders, err := repo.List(ctx, second)
		require.NoError(t, err)
		require.Len(t, orders, 1)
		assert.Equal(t, "0", orders[0].Number)
	})

	t.Run("user without orders", func(t *testing.T) {
		orders, err := repo.List(ctx, empty)
		require.NoError(t, err)
		assert.Empty(t, orders)
	})

	t.Run("cancelled context", func(t *testing.T) {
		cancelled, cancel := context.WithCancel(ctx)
		cancel()
		orders, err := repo.List(cancelled, first)
		assert.Error(t, err)
		assert.Empty(t, orders)
	})
}
