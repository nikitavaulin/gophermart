// Package users_transport_http provides HTTP handlers for user accounts.
package users_transport_http

import (
	"context"
	"net/http"

	"go.uber.org/zap"

	"github.com/nikitavaulin/gophermart/internal/httpserver"
)

// UserService registers and authenticates users.
type UserService interface {
	Register(ctx context.Context, login, password string) (string, error)
	Login(ctx context.Context, login, password string) (string, error)
}

// UsersTransportHTTP handles HTTP requests for user accounts.
type UsersTransportHTTP struct {
	usersService UserService
	secureCookie bool
	log          *zap.Logger
}

// New creates the transport with its dependencies.
func New(users UserService, secureCookie bool, log *zap.Logger) *UsersTransportHTTP {
	return &UsersTransportHTTP{
		usersService: users,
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
		{
			Method:  http.MethodPost,
			Path:    "/api/user/login",
			Handler: h.Login,
		},
	}
}
