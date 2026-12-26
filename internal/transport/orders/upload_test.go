package orders_test

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/zap"

	"github.com/nikitavaulin/gophermart/internal/apperrors"
	"github.com/nikitavaulin/gophermart/internal/auth"
	"github.com/nikitavaulin/gophermart/internal/httpserver"
	"github.com/nikitavaulin/gophermart/internal/models"
	"github.com/nikitavaulin/gophermart/internal/transport/orders"
)

func TestUploadHTTPResults(t *testing.T) {
	manager, token := session(t)
	tests := []struct {
		name    string
		created bool
		err     error
		status  int
	}{
		{"new order", true, nil, http.StatusAccepted},
		{"same owner", false, nil, http.StatusOK},
		{"another owner", false, fmt.Errorf("upload: %w", apperrors.ErrOrderTaken), http.StatusConflict},
		{"invalid number", false, apperrors.ErrInvalidOrderNumber, http.StatusUnprocessableEntity},
		{"internal error", false, errors.New("private database error"), http.StatusInternalServerError},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			const number = "00012345678903"
			called := false
			service := uploadFunc(func(_ context.Context, id int64, got string) (bool, error) {
				called = true
				assert.EqualValues(t, 42, id)
				assert.Equal(t, number, got)
				return tt.created, tt.err
			})
			router := httpserver.NewRouter(orders.New(service, manager, zap.NewNop()).Routes()...)
			response := uploadRequest(router, "text/plain; charset=utf-8", strings.NewReader(number), token)

			assert.True(t, called)
			assert.Equal(t, tt.status, response.Code)
			if tt.err == nil {
				assert.Empty(t, response.Body.String())
			}
			assert.NotContains(t, response.Body.String(), "private database error")
		})
	}
}

func TestUploadRejectsInvalidRequests(t *testing.T) {
	manager, token := session(t)
	service := uploadFunc(func(context.Context, int64, string) (bool, error) {
		t.Fatal("invalid request reached the service")
		return false, nil
	})
	router := httpserver.NewRouter(orders.New(service, manager, zap.NewNop()).Routes()...)
	tests := []struct {
		name        string
		contentType string
		body        io.Reader
	}{
		{"empty body", "text/plain", strings.NewReader("")},
		{"wrong content type", "application/json", strings.NewReader("12345678903")},
		{"missing content type", "", strings.NewReader("12345678903")},
		{"invalid content type", "text/plain; charset", strings.NewReader("12345678903")},
		{"read failure", "text/plain", failingReader{}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			response := uploadRequest(router, tt.contentType, tt.body, token)
			assert.Equal(t, http.StatusBadRequest, response.Code)
		})
	}
}

func TestUploadBodySizeLimit(t *testing.T) {
	const maxBytes = 1 << 20
	manager, token := session(t)
	for _, tt := range []struct {
		name   string
		size   int
		status int
	}{
		{"at the limit", maxBytes, http.StatusAccepted},
		{"one byte over the limit", maxBytes + 1, http.StatusBadRequest},
	} {
		t.Run(tt.name, func(t *testing.T) {
			number := strings.Repeat("0", tt.size-2) + "18"
			called := false
			service := uploadFunc(func(_ context.Context, _ int64, got string) (bool, error) {
				called = true
				assert.True(t, got == number)
				return true, nil
			})
			router := httpserver.NewRouter(orders.New(service, manager, zap.NewNop()).Routes()...)
			body := struct{ io.Reader }{strings.NewReader(number)}
			response := uploadRequest(router, "text/plain", body, token)

			assert.Equal(t, tt.status, response.Code)
			assert.Equal(t, tt.status == http.StatusAccepted, called)
		})
	}
}

func TestUploadRequiresSessionCookie(t *testing.T) {
	manager, _ := session(t)
	otherManager, err := auth.NewJWTManager(strings.Repeat("b", 32))
	require.NoError(t, err)
	wrongSignature, err := otherManager.Issue(42)
	require.NoError(t, err)
	service := uploadFunc(func(context.Context, int64, string) (bool, error) {
		t.Fatal("unauthenticated request reached the service")
		return false, nil
	})
	router := httpserver.NewRouter(orders.New(service, manager, zap.NewNop()).Routes()...)
	for _, tt := range []struct{ name, token string }{
		{"no cookie", ""},
		{"invalid token", "wrong-token"},
		{"wrong signature", wrongSignature},
	} {
		t.Run(tt.name, func(t *testing.T) {
			response := uploadRequest(router, "text/plain", strings.NewReader("12345678903"), tt.token)
			assert.Equal(t, http.StatusUnauthorized, response.Code)
		})
	}
}

func session(t *testing.T) (*auth.JWTManager, string) {
	t.Helper()
	manager, err := auth.NewJWTManager(strings.Repeat("a", 32))
	require.NoError(t, err)
	token, err := manager.Issue(42)
	require.NoError(t, err)
	return manager, token
}

func uploadRequest(router http.Handler, contentType string, body io.Reader, token string) *httptest.ResponseRecorder {
	request := httptest.NewRequest(http.MethodPost, "/api/user/orders", body)
	request.Header.Set("Content-Type", contentType)
	if token != "" {
		request.AddCookie(&http.Cookie{Name: httpserver.SessionCookieName, Value: token})
	}
	response := httptest.NewRecorder()
	router.ServeHTTP(response, request)
	return response
}

type uploadFunc func(context.Context, int64, string) (bool, error)

func (f uploadFunc) Upload(ctx context.Context, userID int64, number string) (bool, error) {
	return f(ctx, userID, number)
}

func (f uploadFunc) List(context.Context, int64) ([]models.Order, error) {
	panic("uploading an order must not list orders")
}

type failingReader struct{}

func (failingReader) Read([]byte) (int, error) {
	return 0, errors.New("read failed")
}
