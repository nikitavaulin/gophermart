package users_test

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/zap"

	"github.com/nikitavaulin/gophermart/internal/apperrors"
	"github.com/nikitavaulin/gophermart/internal/httpserver"
	"github.com/nikitavaulin/gophermart/internal/transport/users"
)

func TestLoginSuccess(t *testing.T) {
	for _, tt := range []struct {
		name   string
		secure bool
	}{{"https", true}, {"local HTTP", false}} {
		t.Run(tt.name, func(t *testing.T) {
			const token = "issued-token"
			service := userLoginFunc(func(_ context.Context, login, password string) (string, error) {
				assert.Equal(t, "gopher", login)
				assert.Equal(t, "my password", password)
				return token, nil
			})
			transport := users.New(service, tt.secure, zap.NewNop())
			router := httpserver.NewRouter(transport.Routes()...)
			response := loginRequest(router, "application/json; charset=utf-8", `{"login":"gopher","password":"my password"}`)

			require.Equal(t, http.StatusOK, response.Code)
			assert.Empty(t, response.Body.String())
			cookies := response.Result().Cookies()
			require.Len(t, cookies, 1)
			cookie := cookies[0]
			assert.Equal(t, "session", cookie.Name)
			assert.Equal(t, token, cookie.Value)
			assert.Equal(t, "/api/user", cookie.Path)
			assert.Equal(t, tt.secure, cookie.Secure)
			assert.True(t, cookie.HttpOnly)
			assert.Equal(t, http.SameSiteStrictMode, cookie.SameSite)
			assert.Equal(t, 3600, cookie.MaxAge)
		})
	}
}

func TestLoginRejectsInvalidRequests(t *testing.T) {
	service := userLoginFunc(func(context.Context, string, string) (string, error) {
		t.Fatal("invalid request reached the service")
		return "", nil
	})
	transport := users.New(service, true, zap.NewNop())
	router := httpserver.NewRouter(transport.Routes()...)
	tests := []struct {
		name        string
		contentType string
		body        string
	}{
		{"wrong content type", "text/plain", `{"login":"gopher","password":"pw"}`},
		{"invalid JSON", "application/json", `{"login":`},
		{"trailing data", "application/json", `{"login":"gopher","password":"pw"} garbage`},
		{"wrong field type", "application/json", `{"login":42,"password":"pw"}`},
		{"body too large", "application/json", strings.Repeat(" ", 1<<20) + `{"login":"gopher","password":"pw"}`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			response := loginRequest(router, tt.contentType, tt.body)
			assert.Equal(t, http.StatusBadRequest, response.Code)
			assert.Empty(t, response.Header().Get("Set-Cookie"))
		})
	}
}

func TestLoginHandlesServiceErrors(t *testing.T) {
	tests := []struct {
		name   string
		err    error
		status int
		body   string
	}{
		{"invalid credentials", apperrors.ErrInvalidCredentials, http.StatusBadRequest, "invalid login or password\n"},
		{"unknown login", apperrors.ErrAuthenticationFailed, http.StatusUnauthorized, "invalid login or password\n"},
		{"wrong password", fmt.Errorf("login: %w", apperrors.ErrAuthenticationFailed), http.StatusUnauthorized, "invalid login or password\n"},
		{"database error", errors.New("private database error"), http.StatusInternalServerError, "Internal Server Error\n"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			service := userLoginFunc(func(context.Context, string, string) (string, error) {
				return "", tt.err
			})
			transport := users.New(service, true, zap.NewNop())
			router := httpserver.NewRouter(transport.Routes()...)
			response := loginRequest(router, "application/json", `{"login":"gopher","password":"pw"}`)
			assert.Equal(t, tt.status, response.Code)
			assert.Equal(t, tt.body, response.Body.String())
			assert.Empty(t, response.Header().Get("Set-Cookie"))
		})
	}
}

func loginRequest(router http.Handler, contentType, body string) *httptest.ResponseRecorder {
	response := httptest.NewRecorder()
	request := httptest.NewRequest(http.MethodPost, "/api/user/login", strings.NewReader(body))
	request.Header.Set("Content-Type", contentType)
	router.ServeHTTP(response, request)
	return response
}

type userLoginFunc func(context.Context, string, string) (string, error)

func (f userLoginFunc) Login(ctx context.Context, login, password string) (string, error) {
	return f(ctx, login, password)
}

func (f userLoginFunc) Register(context.Context, string, string) (string, error) {
	panic("login must not register a user")
}
