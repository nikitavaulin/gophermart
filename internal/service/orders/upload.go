package orders_service

import (
	"context"
	"fmt"

	"github.com/nikitavaulin/gophermart/internal/apperrors"
	"github.com/nikitavaulin/gophermart/internal/models"
)

// Upload validates the order number and reports whether a new order was created.
func (s *OrdersService) Upload(ctx context.Context, userID int64, number string) (bool, error) {
	if !models.ValidOrderNumber(number) {
		return false, apperrors.ErrInvalidOrderNumber
	}

	created, err := s.repo.Upload(ctx, userID, number)
	if err != nil {
		return false, fmt.Errorf("upload order: %w", err)
	}
	return created, nil
}
