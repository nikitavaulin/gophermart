// Package balance reads loyalty balances from PostgreSQL.
package balance

import (
	"context"
	"fmt"

	"github.com/nikitavaulin/gophermart/internal/models"
	"github.com/nikitavaulin/gophermart/internal/postgres"
)

// Repository reads stored user balances.
type Repository struct {
	pool *postgres.Pool
}

// New creates a balance repository backed by pool.
func New(pool *postgres.Pool) *Repository {
	return &Repository{pool: pool}
}

// Get returns the stored balance for userID.
func (r *Repository) Get(ctx context.Context, userID int64) (models.Balance, error) {
	ctx, cancel := context.WithTimeout(ctx, r.pool.OperationTime())
	defer cancel()

	const query = `
		SELECT current, withdrawn
		FROM balances
		WHERE user_id = $1
	`
	var result models.Balance
	err := r.pool.QueryRow(ctx, query, userID).Scan(&result.Current, &result.Withdrawn)
	if err != nil {
		return models.Balance{}, fmt.Errorf("read balance for user %d: %w", userID, err)
	}
	return result, nil
}
