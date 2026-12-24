// Package balance_transport_http provides HTTP handlers for loyalty balances.
package balance_transport_http

import (
	"context"
	"net/http"

	"github.com/jackc/pgx/v5/pgtype"
	"go.uber.org/zap"

	"github.com/nikitavaulin/gophermart/internal/auth"
	"github.com/nikitavaulin/gophermart/internal/httpserver"
	"github.com/nikitavaulin/gophermart/internal/models"
)

// Service reads loyalty balances and manages withdrawals.
type Service interface {
	Get(ctx context.Context, userID int64) (models.Balance, error)
	Withdraw(ctx context.Context, userID int64, order string, amount pgtype.Numeric) error
	ListWithdrawals(ctx context.Context, userID int64) ([]models.Withdrawal, error)
}

// Transport handles HTTP requests for loyalty balances.
type Transport struct {
	service    Service
	jwtManager *auth.JWTManager
	log        *zap.Logger
}

// New creates a balance transport with its dependencies.
func New(service Service, jwtManager *auth.JWTManager, log *zap.Logger) *Transport {
	return &Transport{service: service, jwtManager: jwtManager, log: log}
}

// Routes returns the protected HTTP routes for loyalty balances.
func (h *Transport) Routes() []httpserver.Route {
	authorize := httpserver.Authorize(h.jwtManager)
	return []httpserver.Route{
		{
			Method:      http.MethodGet,
			Path:        "/api/user/balance",
			Handler:     h.Get,
			Middlewares: []httpserver.Middleware{authorize},
		},
		{
			Method:      http.MethodPost,
			Path:        "/api/user/balance/withdraw",
			Handler:     h.withdraw,
			Middlewares: []httpserver.Middleware{authorize},
		},
		{
			Method:      http.MethodGet,
			Path:        "/api/user/withdrawals",
			Handler:     h.listWithdrawals,
			Middlewares: []httpserver.Middleware{authorize},
		},
	}
}
