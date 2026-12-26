package orders

import (
	"context"
	"fmt"

	"github.com/jackc/pgx/v5"

	"github.com/nikitavaulin/gophermart/internal/models"
)

// List returns the user's orders from newest to oldest.
func (r *OrdersRepository) List(ctx context.Context, userID int64) ([]models.Order, error) {
	ctx, cancel := context.WithTimeout(ctx, r.pool.OperationTime())
	defer cancel()

	const query = `
		SELECT number, status, accrual, uploaded_at
		FROM orders
		WHERE user_id = $1
		ORDER BY uploaded_at DESC, number ASC
	`
	rows, err := r.pool.Query(ctx, query, userID)
	if err != nil {
		return nil, fmt.Errorf("query user orders: %w", err)
	}
	orders, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (models.Order, error) {
		var order models.Order
		err := row.Scan(&order.Number, &order.Status, &order.Accrual, &order.UploadedAt)
		return order, err
	})
	if err != nil {
		return nil, fmt.Errorf("read user orders: %w", err)
	}
	if len(orders) == 0 {
		return nil, nil
	}
	return orders, nil
}
