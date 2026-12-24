package balance_service

import (
	"context"

	"github.com/nikitavaulin/gophermart/internal/models"
)

// ListWithdrawals returns the user's recorded withdrawals from newest to oldest.
func (s *Service) ListWithdrawals(ctx context.Context, userID int64) ([]models.Withdrawal, error) {
	return s.repo.ListWithdrawals(ctx, userID)
}
