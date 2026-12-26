package balance

import (
	"context"
	"fmt"

	"github.com/jackc/pgx/v5"

	"github.com/nikitavaulin/gophermart/internal/models"
)

// ListWithdrawals returns the user's withdrawals from newest to oldest.
func (r *Repository) ListWithdrawals(ctx context.Context, userID int64) ([]models.Withdrawal, error) {
	ctx, cancel := context.WithTimeout(ctx, r.pool.OperationTime())
	defer cancel()

	const query = `
		SELECT order_number, sum, processed_at
		FROM withdrawals
		WHERE user_id = $1
		ORDER BY processed_at DESC, id DESC
	`
	rows, err := r.pool.Query(ctx, query, userID)
	if err != nil {
		return nil, fmt.Errorf("query withdrawals for user %d: %w", userID, err)
	}
	withdrawals, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (models.Withdrawal, error) {
		var withdrawal models.Withdrawal
		err := row.Scan(&withdrawal.OrderNumber, &withdrawal.Sum, &withdrawal.ProcessedAt)
		return withdrawal, err
	})
	if err != nil {
		return nil, fmt.Errorf("read withdrawals for user %d: %w", userID, err)
	}
	if len(withdrawals) == 0 {
		return nil, nil
	}
	return withdrawals, nil
}
