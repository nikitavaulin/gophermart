// Package balance_repository stores loyalty balances and withdrawals in PostgreSQL.
package balance_repository

import (
	"github.com/nikitavaulin/gophermart/internal/postgres"
)

// Repository reads balances and manages withdrawals.
type Repository struct {
	pool *postgres.Pool
}

// New creates a balance repository backed by pool.
func New(pool *postgres.Pool) *Repository {
	return &Repository{pool: pool}
}
