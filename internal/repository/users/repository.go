// Package users stores user accounts in PostgreSQL.
package users

import (
	"github.com/nikitavaulin/gophermart/internal/postgres"
)

// UsersRepository manages user records in PostgreSQL.
type UsersRepository struct {
	pool *postgres.Pool
}

// New creates a user repository backed by pool.
func New(pool *postgres.Pool) *UsersRepository {
	return &UsersRepository{pool: pool}
}
