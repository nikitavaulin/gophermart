package orders_service

import (
	"context"
	"fmt"

	"github.com/nikitavaulin/gophermart/internal/apperrors"
)

// Upload validates the order number and reports whether a new order was created.
func (s *OrdersService) Upload(ctx context.Context, userID int64, number string) (bool, error) {
	if !validOrderNumber(number) {
		return false, apperrors.ErrInvalidOrderNumber
	}

	created, err := s.repo.Upload(ctx, userID, number)
	if err != nil {
		return false, fmt.Errorf("upload order: %w", err)
	}
	return created, nil
}

func validOrderNumber(number string) bool {
	if number == "" {
		return false
	}

	sum := 0
	double := false
	for i := len(number) - 1; i >= 0; i-- {
		if number[i] < '0' || number[i] > '9' {
			return false
		}

		digit := int(number[i] - '0')
		if double {
			digit *= 2
			if digit > 9 {
				digit -= 9
			}
		}
		sum = (sum + digit) % 10
		double = !double
	}
	return sum == 0
}
