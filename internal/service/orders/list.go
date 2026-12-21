package orders_service

import (
	"context"
	"fmt"

	"github.com/nikitavaulin/gophermart/internal/models"
)

// List returns the user's orders in descending upload time.
func (s *OrdersService) List(ctx context.Context, userID int64) ([]models.Order, error) {
	orders, err := s.repo.List(ctx, userID)
	if err != nil {
		return nil, fmt.Errorf("list user orders: %w", err)
	}
	return orders, nil
}
