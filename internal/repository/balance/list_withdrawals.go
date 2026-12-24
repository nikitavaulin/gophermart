package balance_repository

import (
	"context"
	"fmt"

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
	defer rows.Close()

	var withdrawals []models.Withdrawal
	for rows.Next() {
		var withdrawal models.Withdrawal
		if err := rows.Scan(&withdrawal.OrderNumber, &withdrawal.Sum, &withdrawal.ProcessedAt); err != nil {
			return nil, fmt.Errorf("scan withdrawal: %w", err)
		}
		withdrawals = append(withdrawals, withdrawal)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("read withdrawals for user %d: %w", userID, err)
	}
	return withdrawals, nil
}
