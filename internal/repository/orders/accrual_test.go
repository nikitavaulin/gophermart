package orders_repository_test

import (
	"context"
	"testing"

	"github.com/jackc/pgx/v5/pgtype"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nikitavaulin/gophermart/internal/models"
	orders_repository "github.com/nikitavaulin/gophermart/internal/repository/orders"
)

func TestListPendingPostgres(t *testing.T) {
	pool := testPool(t)
	repo := orders_repository.New(pool)
	ctx := t.Context()
	var first, second int64
	require.NoError(t, pool.QueryRow(ctx, "INSERT INTO users (login, password_hash) VALUES ('first', 'hash') RETURNING id").Scan(&first))
	require.NoError(t, pool.QueryRow(ctx, "INSERT INTO users (login, password_hash) VALUES ('second', 'hash') RETURNING id").Scan(&second))
	_, err := pool.Exec(ctx, `
		INSERT INTO orders (number, user_id, status, uploaded_at) VALUES
		('59', $1, 'PROCESSING', '2020-12-10T12:00:00Z'),
		('00012345678903', $1, 'NEW', '2020-12-10T12:00:00Z'),
		('18', $2, 'NEW', '2020-12-09T12:00:00Z'),
		('0', $2, 'PROCESSED', '2020-12-08T12:00:00Z'),
		('9278923470', $1, 'INVALID', '2020-12-08T12:00:00Z')
	`, first, second)
	require.NoError(t, err)

	numbers, err := repo.ListPending(ctx)
	require.NoError(t, err)
	assert.Equal(t, []string{"18", "00012345678903", "59"}, numbers)

	_, err = pool.Exec(ctx, "UPDATE orders SET status = 'INVALID' WHERE status IN ('NEW', 'PROCESSING')")
	require.NoError(t, err)
	numbers, err = repo.ListPending(ctx)
	require.NoError(t, err)
	assert.Empty(t, numbers)

	canceled, cancel := context.WithCancel(ctx)
	cancel()
	numbers, err = repo.ListPending(canceled)
	assert.ErrorIs(t, err, context.Canceled)
	assert.Empty(t, numbers)
}

func TestApplyCalculationPostgres(t *testing.T) {
	pool := testPool(t)
	repo := orders_repository.New(pool)
	ctx := t.Context()
	var owner, other int64
	require.NoError(t, pool.QueryRow(ctx, "INSERT INTO users (login, password_hash) VALUES ('owner', 'hash') RETURNING id").Scan(&owner))
	require.NoError(t, pool.QueryRow(ctx, "INSERT INTO users (login, password_hash) VALUES ('other', 'hash') RETURNING id").Scan(&other))
	_, err := pool.Exec(ctx, `INSERT INTO balances (user_id, current, withdrawn) VALUES ($1, 7.25, 3.5), ($2, 11, 0)`, owner, other)
	require.NoError(t, err)
	_, err = pool.Exec(ctx, `
		INSERT INTO orders (number, user_id) VALUES
		('00012345678903', $1), ('18', $1), ('59', $1), ('0', $1), ('9278923470', $2)
	`, owner, other)
	require.NoError(t, err)

	checkOrder := func(number string, wantStatus models.OrderStatus, wantAmount string) {
		t.Helper()
		var status models.OrderStatus
		var amount *string
		require.NoError(t, pool.QueryRow(ctx, "SELECT status, accrual::text FROM orders WHERE number = $1", number).Scan(&status, &amount))
		assert.Equal(t, wantStatus, status)
		if wantAmount == "" {
			assert.Nil(t, amount)
		} else {
			require.NotNil(t, amount)
			assert.Equal(t, wantAmount, *amount)
		}
	}
	checkBalance := func(userID int64, wantCurrent, wantWithdrawn string) {
		t.Helper()
		var current, withdrawn string
		require.NoError(t, pool.QueryRow(ctx, "SELECT current::text, withdrawn::text FROM balances WHERE user_id = $1", userID).Scan(&current, &withdrawn))
		assert.Equal(t, wantCurrent, current)
		assert.Equal(t, wantWithdrawn, withdrawn)
	}

	const number = "00012345678903"
	const preciseAmount = "12345678901234567890.123456789"
	const wantBalance = "12345678901234567897.373456789"
	var amount, zero pgtype.Numeric
	require.NoError(t, amount.Scan(preciseAmount))
	require.NoError(t, zero.Scan("0"))

	require.NoError(t, repo.ApplyCalculation(ctx, number, models.OrderStatusProcessing, nil))
	checkOrder(number, models.OrderStatusProcessing, "")
	require.NoError(t, repo.ApplyCalculation(ctx, number, models.OrderStatusNew, nil))
	checkOrder(number, models.OrderStatusProcessing, "")
	checkBalance(owner, "7.25", "3.5")

	const attempts = 12
	start := make(chan struct{})
	results := make(chan error, attempts)
	for i := 0; i < attempts; i++ {
		go func() {
			<-start
			results <- repo.ApplyCalculation(ctx, number, models.OrderStatusProcessed, &amount)
		}()
	}
	close(start)
	for i := 0; i < attempts; i++ {
		assert.NoError(t, <-results)
	}
	checkOrder(number, models.OrderStatusProcessed, preciseAmount)
	checkBalance(owner, wantBalance, "3.5")

	require.NoError(t, repo.ApplyCalculation(ctx, number, models.OrderStatusInvalid, nil))
	require.NoError(t, repo.ApplyCalculation(ctx, "18", models.OrderStatusInvalid, nil))
	require.NoError(t, repo.ApplyCalculation(ctx, "18", models.OrderStatusProcessed, &amount))
	require.NoError(t, repo.ApplyCalculation(ctx, "59", models.OrderStatusProcessed, nil))
	require.NoError(t, repo.ApplyCalculation(ctx, "0", models.OrderStatusProcessed, &zero))
	checkOrder(number, models.OrderStatusProcessed, preciseAmount)
	checkOrder("18", models.OrderStatusInvalid, "")
	checkOrder("59", models.OrderStatusProcessed, "")
	checkOrder("0", models.OrderStatusProcessed, "0")
	checkBalance(owner, wantBalance, "3.5")
	checkBalance(other, "11", "0")

	numbers, err := repo.ListPending(ctx)
	require.NoError(t, err)
	assert.Equal(t, []string{"9278923470"}, numbers)
}

func TestApplyCalculationRollsBackOnBalanceErrorPostgres(t *testing.T) {
	pool := testPool(t)
	repo := orders_repository.New(pool)
	ctx := t.Context()
	var userID int64
	require.NoError(t, pool.QueryRow(ctx, "INSERT INTO users (login, password_hash) VALUES ('owner', 'hash') RETURNING id").Scan(&userID))
	_, err := pool.Exec(ctx, "INSERT INTO orders (number, user_id) VALUES ('18', $1)", userID)
	require.NoError(t, err)
	var amount pgtype.Numeric
	require.NoError(t, amount.Scan("10.25"))

	assert.Error(t, repo.ApplyCalculation(ctx, "18", models.OrderStatusProcessed, &amount))
	var status models.OrderStatus
	var noAccrual bool
	require.NoError(t, pool.QueryRow(ctx, "SELECT status, accrual IS NULL FROM orders WHERE number = '18'").Scan(&status, &noAccrual))
	assert.Equal(t, models.OrderStatusNew, status)
	assert.True(t, noAccrual)

	_, err = pool.Exec(ctx, "INSERT INTO balances (user_id) VALUES ($1)", userID)
	require.NoError(t, err)
	canceled, cancel := context.WithCancel(ctx)
	cancel()
	assert.ErrorIs(t, repo.ApplyCalculation(canceled, "18", models.OrderStatusProcessed, &amount), context.Canceled)
	require.NoError(t, repo.ApplyCalculation(ctx, "18", models.OrderStatusProcessed, &amount))
	var current string
	require.NoError(t, pool.QueryRow(ctx, "SELECT current::text FROM balances WHERE user_id = $1", userID).Scan(&current))
	assert.Equal(t, "10.25", current)
	require.NoError(t, pool.QueryRow(ctx, "SELECT status FROM orders WHERE number = '18'").Scan(&status))
	assert.Equal(t, models.OrderStatusProcessed, status)
}
