// Package balance provides loyalty balance operations.
package balance

import (
	"context"

	"github.com/nikitavaulin/gophermart/internal/models"
)

// Repository retrieves the stored balance for a user.
type Repository interface {
	Get(ctx context.Context, userID int64) (models.Balance, error)
}

// Service retrieves users' loyalty balances.
type Service struct {
	repo Repository
}

// New creates a balance service with its repository.
func New(repo Repository) *Service {
	return &Service{repo: repo}
}

// Get returns the user's current and lifetime withdrawn points.
func (s *Service) Get(ctx context.Context, userID int64) (models.Balance, error) {
	return s.repo.Get(ctx, userID)
}
