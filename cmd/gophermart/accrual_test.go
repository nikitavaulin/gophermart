package main

import (
	"bytes"
	"context"
	"crypto/rand"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestIntegrationPollsAccrualPostgres(t *testing.T) {
	pool, scopedURI := openTestDatabase(t)
	var userID int64
	require.NoError(t, pool.QueryRow(t.Context(), "INSERT INTO users (login, password_hash) VALUES ('owner', 'hash') RETURNING id").Scan(&userID))
	_, err := pool.Exec(t.Context(), "INSERT INTO balances (user_id) VALUES ($1)", userID)
	require.NoError(t, err)
	_, err = pool.Exec(t.Context(), "INSERT INTO orders (number, user_id) VALUES ('18', $1)", userID)
	require.NoError(t, err)

	accrualServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		assert.Equal(t, http.MethodGet, r.Method)
		assert.Equal(t, "/api/orders/18", r.URL.Path)
		w.Header().Set("Content-Type", "application/json")
		_, err := fmt.Fprint(w, `{"order":"18","status":"PROCESSED","accrual":5.25}`)
		assert.NoError(t, err)
	}))
	defer accrualServer.Close()
	t.Setenv("JWT_SECRET", strings.Repeat("s", 32))
	ctx, cancel := context.WithTimeout(t.Context(), 30*time.Second)
	var stdout, stderr bytes.Buffer
	done := make(chan int, 1)
	go func() {
		done <- run(ctx, []string{"-a", "127.0.0.1:0", "-d", scopedURI, "-r", accrualServer.URL}, &stdout, &stderr)
	}()
	defer func() {
		cancel()
		select {
		case code := <-done:
			assert.Zero(t, code, stderr.String())
		case <-time.After(5 * time.Second):
			t.Error("application did not stop after cancellation")
		}
	}()

	require.Eventually(t, func() bool {
		var status string
		var amount *string
		var current string
		err := pool.QueryRow(ctx, `
			SELECT o.status, o.accrual::text, b.current::text
			FROM orders o JOIN balances b ON b.user_id = o.user_id
			WHERE o.number = '18'
		`).Scan(&status, &amount, &current)
		return err == nil && status == "PROCESSED" && amount != nil && *amount == "5.25" && current == "5.25"
	}, 10*time.Second, 50*time.Millisecond)
}

func openTestDatabase(t *testing.T) (*pgxpool.Pool, string) {
	t.Helper()
	uri := os.Getenv("GOPHERMART_TEST_DATABASE_URI")
	if uri == "" {
		t.Skip("GOPHERMART_TEST_DATABASE_URI is not set")
	}
	admin, err := pgxpool.New(t.Context(), uri)
	require.NoError(t, err)
	t.Cleanup(admin.Close)
	schema := "gophermart_run_test_" + strings.ToLower(rand.Text())
	quotedSchema := pgx.Identifier{schema}.Sanitize()
	_, err = admin.Exec(t.Context(), "CREATE SCHEMA "+quotedSchema)
	require.NoError(t, err)
	t.Cleanup(func() {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		_, err := admin.Exec(ctx, "DROP SCHEMA "+quotedSchema+" CASCADE")
		assert.NoError(t, err)
	})

	scopedURI := uri + " search_path=" + schema
	if strings.HasPrefix(uri, "postgres://") || strings.HasPrefix(uri, "postgresql://") {
		databaseURL, err := url.Parse(uri)
		require.NoError(t, err)
		query := databaseURL.Query()
		query.Set("search_path", schema)
		databaseURL.RawQuery = query.Encode()
		scopedURI = databaseURL.String()
	}
	pool, err := pgxpool.New(t.Context(), scopedURI)
	require.NoError(t, err)
	t.Cleanup(pool.Close)
	migrations, err := filepath.Glob(filepath.Join("..", "..", "migrations", "*.up.sql"))
	require.NoError(t, err)
	require.NotEmpty(t, migrations)
	for _, path := range migrations {
		migration, err := os.ReadFile(path)
		require.NoError(t, err, path)
		_, err = pool.Exec(t.Context(), string(migration))
		require.NoError(t, err, path)
	}
	return pool, scopedURI
}
