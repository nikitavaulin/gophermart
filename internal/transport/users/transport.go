// Package users_transport_http provides HTTP handlers for user accounts.
package users_transport_http

import (
	"context"
	"net/http"

	"go.uber.org/zap"

	"github.com/nikitavaulin/gophermart/internal/httpserver"
)

// UserRegistrar registers a user and returns an authentication token.
type UserRegistrar interface {
	Register(ctx context.Context, login, password string) (string, error)
}

// UsersTransportHTTP handles HTTP requests for user accounts.
type UsersTransportHTTP struct {
	users        UserRegistrar
	secureCookie bool
	log          *zap.Logger
}

// New creates the transport with its dependencies.
func New(users UserRegistrar, secureCookie bool, log *zap.Logger) *UsersTransportHTTP {
	return &UsersTransportHTTP{
		users:        users,
		secureCookie: secureCookie,
		log:          log,
	}
}

// Routes returns the HTTP routes for user accounts.
func (h *UsersTransportHTTP) Routes() []httpserver.Route {
	return []httpserver.Route{
		{
			Method:  http.MethodPost,
			Path:    "/api/user/register",
			Handler: h.Register,
		},
	}
}
