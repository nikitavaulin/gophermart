package orders_test

import (
	"context"
	"crypto/rand"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nikitavaulin/gophermart/internal/apperrors"
	"github.com/nikitavaulin/gophermart/internal/postgres"
	"github.com/nikitavaulin/gophermart/internal/repository/orders"
)

func TestIntegrationUploadPostgres(t *testing.T) {
	pool := testPool(t)
	repo := orders.New(pool)
	ctx := t.Context()
	var first, second int64
	require.NoError(t, pool.QueryRow(ctx, "INSERT INTO users (login, password_hash) VALUES ('first', 'hash') RETURNING id").Scan(&first))
	require.NoError(t, pool.QueryRow(ctx, "INSERT INTO users (login, password_hash) VALUES ('second', 'hash') RETURNING id").Scan(&second))

	t.Run("preserve original order", func(t *testing.T) {
		const number = "00012345678903"
		created, err := repo.Upload(ctx, first, number)
		require.NoError(t, err)
		require.True(t, created)

		var owner int64
		var status string
		var uploadedAt time.Time
		var noAccrual bool
		require.NoError(t, pool.QueryRow(ctx, `SELECT user_id, status, uploaded_at, accrual IS NULL FROM orders WHERE number = $1`, number).Scan(&owner, &status, &uploadedAt, &noAccrual))
		assert.Equal(t, first, owner)
		assert.Equal(t, "NEW", status)
		assert.True(t, noAccrual)

		_, err = pool.Exec(ctx, "UPDATE orders SET status = 'PROCESSED', accrual = 7 WHERE number = $1", number)
		require.NoError(t, err)

		created, err = repo.Upload(ctx, first, number)
		require.NoError(t, err)
		assert.False(t, created)
		created, err = repo.Upload(ctx, second, number)
		assert.ErrorIs(t, err, apperrors.ErrOrderTaken)
		assert.False(t, created)

		var storedAt time.Time
		var accrual string
		require.NoError(t, pool.QueryRow(ctx, `SELECT user_id, status, uploaded_at, accrual::text FROM orders WHERE number = $1`, number).Scan(&owner, &status, &storedAt, &accrual))
		assert.Equal(t, first, owner)
		assert.Equal(t, "PROCESSED", status)
		assert.Equal(t, uploadedAt, storedAt)
		assert.Equal(t, "7", accrual)
	})

	t.Run("concurrent uploads", func(t *testing.T) {
		const number = "1818181818181818181818181818181818181818"
		const attempts = 12
		type result struct {
			userID  int64
			created bool
			err     error
		}
		start := make(chan struct{})
		results := make(chan result, attempts)
		for i := 0; i < attempts; i++ {
			userID := first
			if i%2 == 1 {
				userID = second
			}
			go func(id int64) {
				<-start
				created, err := repo.Upload(ctx, id, number)
				results <- result{id, created, err}
			}(userID)
		}
		close(start)

		var all []result
		var winner int64
		newCount := 0
		for i := 0; i < attempts; i++ {
			got := <-results
			all = append(all, got)
			if got.created {
				newCount++
				winner = got.userID
				assert.NoError(t, got.err)
			}
		}
		require.Equal(t, 1, newCount)
		for _, got := range all {
			if got.userID == winner {
				assert.NoError(t, got.err)
			} else {
				assert.ErrorIs(t, got.err, apperrors.ErrOrderTaken)
				assert.False(t, got.created)
			}
		}
		var owner int64
		require.NoError(t, pool.QueryRow(ctx, "SELECT user_id FROM orders WHERE number = $1", number).Scan(&owner))
		assert.Equal(t, winner, owner)
	})
}

func testPool(t *testing.T) *postgres.Pool {
	t.Helper()
	uri := os.Getenv("GOPHERMART_TEST_DATABASE_URI")
	if uri == "" {
		t.Skip("GOPHERMART_TEST_DATABASE_URI is not set")
	}
	admin, err := pgxpool.New(t.Context(), uri)
	require.NoError(t, err)
	t.Cleanup(admin.Close)

	schema := "orders_test_" + strings.ToLower(rand.Text())
	quotedSchema := pgx.Identifier{schema}.Sanitize()
	_, err = admin.Exec(t.Context(), "CREATE SCHEMA "+quotedSchema)
	require.NoError(t, err)
	t.Cleanup(func() {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		_, err := admin.Exec(ctx, "DROP SCHEMA "+quotedSchema+" CASCADE")
		assert.NoError(t, err)
	})

	cfg, err := pgxpool.ParseConfig(uri)
	require.NoError(t, err)
	cfg.ConnConfig.RuntimeParams["search_path"] = schema
	pool, err := pgxpool.NewWithConfig(t.Context(), cfg)
	require.NoError(t, err)
	t.Cleanup(pool.Close)

	migrations, err := filepath.Glob(filepath.Join("..", "..", "..", "migrations", "*.up.sql"))
	require.NoError(t, err)
	require.NotEmpty(t, migrations)
	for _, path := range migrations {
		migration, err := os.ReadFile(path)
		require.NoError(t, err, path)
		_, err = pool.Exec(t.Context(), string(migration))
		require.NoError(t, err, path)
	}
	return &postgres.Pool{Pool: pool}
}
