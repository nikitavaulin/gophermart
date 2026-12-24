// Package balance provides HTTP handlers for loyalty balances.
package balance

import (
	"context"
	"net/http"

	"github.com/jackc/pgx/v5/pgtype"
	"go.uber.org/zap"

	"github.com/nikitavaulin/gophermart/internal/auth"
	"github.com/nikitavaulin/gophermart/internal/httpserver"
	"github.com/nikitavaulin/gophermart/internal/models"
)

// Service retrieves users' loyalty balances.
type Service interface {
	Get(ctx context.Context, userID int64) (models.Balance, error)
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
	return []httpserver.Route{
		{
			Method:      http.MethodGet,
			Path:        "/api/user/balance",
			Handler:     h.Get,
			Middlewares: []httpserver.Middleware{httpserver.Authorize(h.jwtManager)},
		},
	}
}

type balanceResponse struct {
	Current   pgtype.Numeric `json:"current"`
	Withdrawn pgtype.Numeric `json:"withdrawn"`
}

func (h *Transport) Get(w http.ResponseWriter, r *http.Request) {
	userID, ok := httpserver.UserIDFromContext(r.Context())
	if !ok {
		http.Error(w, http.StatusText(http.StatusUnauthorized), http.StatusUnauthorized)
		return
	}

	result, err := h.service.Get(r.Context(), userID)
	if err != nil {
		httpserver.InternalError(w, h.log, "get user balance", err)
		return
	}

	httpserver.WriteJSON(w, h.log, "user balance", balanceResponse{
		Current:   result.Current,
		Withdrawn: result.Withdrawn,
	})
}
