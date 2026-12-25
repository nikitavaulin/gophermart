package orders

import (
	"context"
	"fmt"

	"github.com/nikitavaulin/gophermart/internal/apperrors"
)

// Upload creates a new order or checks the owner of an existing order.
func (r *OrdersRepository) Upload(ctx context.Context, userID int64, number string) (bool, error) {
	ctx, cancel := context.WithTimeout(ctx, r.pool.OperationTime())
	defer cancel()

	const insert = `
		INSERT INTO orders (number, user_id)
		VALUES ($1, $2)
		ON CONFLICT ON CONSTRAINT orders_number_excl DO NOTHING
	`
	result, err := r.pool.Exec(ctx, insert, number, userID)
	if err != nil {
		return false, fmt.Errorf("insert order: %w", err)
	}
	if result.RowsAffected() == 1 {
		return true, nil
	}

	// A separate statement sees the committed row after a concurrent insert.
	const selectOwner = `SELECT user_id FROM orders WHERE number = $1`
	var owner int64
	if err := r.pool.QueryRow(ctx, selectOwner, number).Scan(&owner); err != nil {
		return false, fmt.Errorf("find order owner: %w", err)
	}
	if owner != userID {
		return false, apperrors.ErrOrderTaken
	}
	return false, nil
}
