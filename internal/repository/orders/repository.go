// Package orders stores uploaded orders in PostgreSQL.
package orders

import "github.com/nikitavaulin/gophermart/internal/postgres"

// Repository manages order records in PostgreSQL.
type Repository struct {
	pool *postgres.Pool
}

// New creates an order repository backed by pool.
func New(pool *postgres.Pool) *Repository {
	return &Repository{pool: pool}
}
