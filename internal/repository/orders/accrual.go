package orders_repository

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/nikitavaulin/gophermart/internal/models"
)

// ListPending returns unfinished order numbers from oldest to newest.
func (r *OrdersRepository) ListPending(ctx context.Context) ([]string, error) {
	ctx, cancel := context.WithTimeout(ctx, r.pool.OperationTime())
	defer cancel()

	const query = `
		SELECT number
		FROM orders
		WHERE status IN ('NEW', 'PROCESSING')
		ORDER BY uploaded_at ASC, number ASC
	`
	rows, err := r.pool.Query(ctx, query)
	if err != nil {
		return nil, fmt.Errorf("query pending orders: %w", err)
	}
	defer rows.Close()

	var numbers []string
	for rows.Next() {
		var number string
		if err := rows.Scan(&number); err != nil {
			return nil, fmt.Errorf("scan pending order: %w", err)
		}
		numbers = append(numbers, number)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("read pending orders: %w", err)
	}
	return numbers, nil
}

// ApplyCalculation updates an unfinished order and credits its accrual atomically.
// An order in a terminal state is left as is, including during concurrent updates.
func (r *OrdersRepository) ApplyCalculation(ctx context.Context, number string, status models.OrderStatus, amount *pgtype.Numeric) error {
	if status == models.OrderStatusNew {
		return nil
	}

	ctx, cancel := context.WithTimeout(ctx, r.pool.OperationTime())
	defer cancel()

	err := pgx.BeginFunc(ctx, r.pool, func(tx pgx.Tx) error {
		const updateOrder = `
			UPDATE orders
			SET status = $2, accrual = $3
			WHERE number = $1 AND status IN ('NEW', 'PROCESSING')
			RETURNING user_id
		`
		var userID int64
		err := tx.QueryRow(ctx, updateOrder, number, status, amount).Scan(&userID)
		if errors.Is(err, pgx.ErrNoRows) {
			return nil
		}
		if err != nil {
			return fmt.Errorf("update order status: %w", err)
		}
		if status != models.OrderStatusProcessed || amount == nil {
			return nil
		}

		const creditBalance = `
			UPDATE balances
			SET current = current + $2
			WHERE user_id = $1
		`
		result, err := tx.Exec(ctx, creditBalance, userID, amount)
		if err != nil {
			return fmt.Errorf("credit order accrual: %w", err)
		}
		if result.RowsAffected() != 1 {
			return fmt.Errorf("balance for user %d not found", userID)
		}
		return nil
	})
	if err != nil {
		return fmt.Errorf("apply order calculation: %w", err)
	}
	return nil
}
