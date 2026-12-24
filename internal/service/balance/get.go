package balance_service

import (
	"context"

	"github.com/nikitavaulin/gophermart/internal/models"
)

// Get returns the user's current and lifetime withdrawn points.
func (s *Service) Get(ctx context.Context, userID int64) (models.Balance, error) {
	return s.repo.Get(ctx, userID)
}
