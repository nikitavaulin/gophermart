// Package accrual polls accrual calculations for pending orders.
package accrual

import (
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5/pgtype"
	"go.uber.org/zap"

	"github.com/nikitavaulin/gophermart/internal/accrual"
	"github.com/nikitavaulin/gophermart/internal/models"
)

// OrdersRepository provides pending orders and persists calculation results.
type OrdersRepository interface {
	ListPending(ctx context.Context) ([]string, error)
	ApplyCalculation(ctx context.Context, number string, status models.OrderStatus, amount *pgtype.Numeric) error
}

// AccrualClient retrieves calculations from the accrual service.
type AccrualClient interface {
	GetOrder(ctx context.Context, number string) (*accrual.OrderResult, error)
}

// Poller processes pending orders sequentially until its context is canceled.
type Poller struct {
	repo     OrdersRepository
	client   AccrualClient
	interval time.Duration
	log      *zap.Logger
}

// New creates a poller with a positive interval between passes.
func New(repo OrdersRepository, client AccrualClient, interval time.Duration, log *zap.Logger) *Poller {
	return &Poller{repo: repo, client: client, interval: interval, log: log}
}

// Run polls immediately and repeats after each interval until ctx is canceled.
func (p *Poller) Run(ctx context.Context) {
	for ctx.Err() == nil {
		p.pollPending(ctx)
		if !wait(ctx, p.interval) {
			return
		}
	}
}

func (p *Poller) pollPending(ctx context.Context) {
	numbers, err := p.repo.ListPending(ctx)
	if err != nil {
		if ctx.Err() == nil {
			p.log.Error("list pending orders", zap.Error(err))
		}
		return
	}
	for _, number := range numbers {
		if ctx.Err() != nil {
			return
		}
		if delay := p.pollOrder(ctx, number); delay > 0 && !wait(ctx, delay) {
			return
		}
	}
}

// pollOrder returns the delay before the next request when accrual is rate-limited.
func (p *Poller) pollOrder(ctx context.Context, number string) time.Duration {
	result, err := p.client.GetOrder(ctx, number)
	if ctx.Err() != nil {
		return 0
	}

	if err != nil {
		var rateLimit *accrual.RateLimitError
		if errors.As(err, &rateLimit) {
			delay := p.interval
			if rateLimit.RetryAfter != nil && *rateLimit.RetryAfter > 0 {
				delay = *rateLimit.RetryAfter
			}
			p.log.Warn("accrual rate limit", zap.Duration("retry_after", delay), zap.Error(err))
			return delay
		}
		p.log.Error("get accrual calculation", zap.String("order", number), zap.Error(err))
		return 0
	}

	if result == nil || result.Status == models.OrderStatusNew {
		return 0
	}
	if err := p.repo.ApplyCalculation(ctx, number, result.Status, result.Accrual); err != nil && ctx.Err() == nil {
		p.log.Error("apply accrual calculation", zap.String("order", number), zap.Error(err))
	}
	return 0
}

func wait(ctx context.Context, delay time.Duration) bool {
	timer := time.NewTimer(delay)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return false
	case <-timer.C:
		return true
	}
}
