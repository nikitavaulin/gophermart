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

func TestRegisterSuccess(t *testing.T) {
	for _, tt := range []struct {
		name   string
		secure bool
	}{{"https", true}, {"local HTTP", false}} {
		t.Run(tt.name, func(t *testing.T) {
			const token = "issued-token"
			service := userRegistrarFunc(func(_ context.Context, login, password string) (string, error) {
				assert.Equal(t, "gopher", login)
				assert.Equal(t, "my password", password)
				return token, nil
			})
			transport := users.New(service, tt.secure, zap.NewNop())
			router := httpserver.NewRouter(transport.Routes()...)
			response := registerRequest(router, "application/json; charset=utf-8", `{"login":"gopher","password":"my password"}`)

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

func TestRegisterRejectsInvalidRequests(t *testing.T) {
	service := userRegistrarFunc(func(context.Context, string, string) (string, error) {
		t.Error("invalid request reached the service")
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
		{"second JSON object", "application/json", `{"login":"gopher","password":"pw"} {}`},
		{"wrong field type", "application/json", `{"login":42,"password":"pw"}`},
		{"body too large", "application/json", strings.Repeat(" ", 1<<20) + `{"login":"gopher","password":"pw"}`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			response := registerRequest(router, tt.contentType, tt.body)
			assert.Equal(t, http.StatusBadRequest, response.Code)
			assert.Empty(t, response.Header().Get("Set-Cookie"))
		})
	}
}

func TestRegisterHandlesServiceErrors(t *testing.T) {
	tests := []struct {
		name   string
		err    error
		status int
	}{
		{"invalid credentials", apperrors.ErrInvalidCredentials, http.StatusBadRequest},
		{"login taken", fmt.Errorf("store registration: %w", apperrors.ErrLoginTaken), http.StatusConflict},
		{"database error", errors.New("private database error"), http.StatusInternalServerError},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			service := userRegistrarFunc(func(context.Context, string, string) (string, error) {
				return "", tt.err
			})
			transport := users.New(service, true, zap.NewNop())
			router := httpserver.NewRouter(transport.Routes()...)
			response := registerRequest(router, "application/json", `{"login":"gopher","password":"pw"}`)
			assert.Equal(t, tt.status, response.Code)
			assert.Empty(t, response.Header().Get("Set-Cookie"))
			assert.NotContains(t, response.Body.String(), "private database error")
		})
	}
}

func registerRequest(router http.Handler, contentType, body string) *httptest.ResponseRecorder {
	response := httptest.NewRecorder()
	request := httptest.NewRequest(http.MethodPost, "/api/user/register", strings.NewReader(body))
	request.Header.Set("Content-Type", contentType)
	router.ServeHTTP(response, request)
	return response
}

type userRegistrarFunc func(context.Context, string, string) (string, error)

func (f userRegistrarFunc) Register(ctx context.Context, login, password string) (string, error) {
	return f(ctx, login, password)
}

func (f userRegistrarFunc) Login(context.Context, string, string) (string, error) {
	panic("registration must not log in")
}
