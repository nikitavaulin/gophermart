// Package orders stores uploaded orders in PostgreSQL.
package orders

import "github.com/nikitavaulin/gophermart/internal/postgres"

// OrdersRepository manages order records in PostgreSQL.
type OrdersRepository struct {
	pool *postgres.Pool
}

// New creates an order repository backed by pool.
func New(pool *postgres.Pool) *OrdersRepository {
	return &OrdersRepository{pool: pool}
}
