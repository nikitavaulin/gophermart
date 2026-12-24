// Package balance_service provides loyalty balance operations.
package balance_service

import (
	"context"

	"github.com/jackc/pgx/v5/pgtype"

	"github.com/nikitavaulin/gophermart/internal/models"
)

// Repository reads balances and manages withdrawals.
type Repository interface {
	Get(ctx context.Context, userID int64) (models.Balance, error)
	Withdraw(ctx context.Context, userID int64, order string, amount pgtype.Numeric) error
	ListWithdrawals(ctx context.Context, userID int64) ([]models.Withdrawal, error)
}

// Service manages users' loyalty balances.
type Service struct {
	repo Repository
}

// New creates a balance service with its repository.
func New(repo Repository) *Service {
	return &Service{repo: repo}
}
