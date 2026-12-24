package balance_service

import (
	"context"
	"fmt"

	"github.com/jackc/pgx/v5/pgtype"

	"github.com/nikitavaulin/gophermart/internal/apperrors"
	"github.com/nikitavaulin/gophermart/internal/models"
)

// Withdraw validates and submits a withdrawal for an order.
func (s *Service) Withdraw(ctx context.Context, userID int64, order string, amount pgtype.Numeric) error {
	if !models.ValidOrderNumber(order) {
		return apperrors.ErrInvalidOrderNumber
	}
	if !validWithdrawalAmount(amount) {
		return apperrors.ErrInvalidWithdrawalAmount
	}
	if err := s.repo.Withdraw(ctx, userID, order, amount); err != nil {
		return fmt.Errorf("withdraw loyalty points: %w", err)
	}
	return nil
}

func validWithdrawalAmount(amount pgtype.Numeric) bool {
	if !amount.Valid || amount.NaN || amount.InfinityModifier != pgtype.Finite || amount.Int == nil || amount.Int.Sign() <= 0 {
		return false
	}

	// Match the precision limits of an unconstrained PostgreSQL NUMERIC.
	const maxIntegerDigits = 131_072
	const maxFractionalDigits = 16_383
	integerDigits := int64(len(amount.Int.String())) + int64(amount.Exp)
	return integerDigits <= maxIntegerDigits && amount.Exp >= -maxFractionalDigits
}
