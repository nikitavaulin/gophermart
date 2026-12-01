// Package postgres opens and checks connections to PostgreSQL.
package postgres

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

const defaultOpTime = 10 * time.Minute

var (
	// ErrMissingDatabaseURI indicates that no connection string was provided.
	ErrMissingDatabaseURI = errors.New("DATABASE_URI is required")
	// ErrInvalidDatabaseURI indicates that the driver could not parse the connection string.
	ErrInvalidDatabaseURI = errors.New("invalid PostgreSQL connection string")
	// ErrPingFailed indicates that the PostgreSQL startup check failed.
	ErrPingFailed = errors.New("ping PostgreSQL")
)

// Pool wraps a pgx connection pool and stores the timeout for database operations.
type Pool struct {
	*pgxpool.Pool
	opTime time.Duration
}

// OperationTime returns the timeout for a database operation.
func (p *Pool) OperationTime() time.Duration {
	if p.opTime == 0 {
		return defaultOpTime
	}
	return p.opTime
}

// Open returns a pool after PostgreSQL responds to Ping. The caller must close it.
func Open(ctx context.Context, databaseURI string) (*Pool, error) {
	if databaseURI == "" {
		return nil, fmt.Errorf("open PostgreSQL pool: %w", ErrMissingDatabaseURI)
	}

	cfg, err := pgxpool.ParseConfig(databaseURI)
	if err != nil {
		// Driver parse errors can include credentials from a malformed URI.
		return nil, fmt.Errorf("parse DATABASE_URI: %w", ErrInvalidDatabaseURI)
	}

	pool, err := pgxpool.NewWithConfig(ctx, cfg)
	if err != nil {
		return nil, fmt.Errorf("open PostgreSQL pool: %v", err)
	}

	if err := pool.Ping(ctx); err != nil {
		pool.Close()
		return nil, fmt.Errorf("%w: %v", ErrPingFailed, err)
	}

	return &Pool{Pool: pool, opTime: defaultOpTime}, nil
}
