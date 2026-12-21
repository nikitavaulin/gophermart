// Package orders_transport_http provides HTTP handlers for uploaded orders.
package orders_transport_http

import (
	"context"
	"net/http"

	"go.uber.org/zap"

	"github.com/nikitavaulin/gophermart/internal/auth"
	"github.com/nikitavaulin/gophermart/internal/httpserver"
)

// OrderService validates and uploads order numbers.
type OrderService interface {
	Upload(ctx context.Context, userID int64, number string) (created bool, err error)
}

// OrdersTransportHTTP handles HTTP requests for orders.
type OrdersTransportHTTP struct {
	ordersService OrderService
	jwtManager    *auth.JWTManager
	log           *zap.Logger
}

// New creates the transport with its dependencies.
func New(orders OrderService, jwtManager *auth.JWTManager, log *zap.Logger) *OrdersTransportHTTP {
	return &OrdersTransportHTTP{
		ordersService: orders,
		jwtManager:    jwtManager,
		log:           log,
	}
}

// Routes returns the protected HTTP routes for orders.
func (h *OrdersTransportHTTP) Routes() []httpserver.Route {
	return []httpserver.Route{
		{
			Method:      http.MethodPost,
			Path:        "/api/user/orders",
			Handler:     h.Upload,
			Middlewares: []httpserver.Middleware{httpserver.Authorize(h.jwtManager)},
		},
	}
}
