package balance_repository

import (
	"context"
	"fmt"

	"github.com/nikitavaulin/gophermart/internal/models"
)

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
