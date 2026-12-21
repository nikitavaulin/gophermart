package orders_transport_http_test

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgtype"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/zap"

	"github.com/nikitavaulin/gophermart/internal/auth"
	"github.com/nikitavaulin/gophermart/internal/httpserver"
	"github.com/nikitavaulin/gophermart/internal/models"
	orders_transport_http "github.com/nikitavaulin/gophermart/internal/transport/orders"
)

func TestListReturnsOrders(t *testing.T) {
	manager, token := session(t)
	const preciseAmount = "12345678901234567890.123456789"
	var accrual, zero pgtype.Numeric
	require.NoError(t, accrual.Scan(preciseAmount))
	require.NoError(t, zero.Scan("0"))
	latest := time.Date(2020, 12, 10, 12, 15, 45, 0, time.UTC)
	orders := []models.Order{
		{Number: "00012345678903", Status: models.OrderStatusProcessed, Accrual: accrual, UploadedAt: latest},
		{Number: "9278923470", Status: models.OrderStatusProcessed, Accrual: zero, UploadedAt: latest.Add(-time.Hour)},
		{Number: "12345678903", Status: models.OrderStatusProcessing, UploadedAt: latest.Add(-2 * time.Hour)},
		{Number: "346436439", Status: models.OrderStatusInvalid, UploadedAt: latest.Add(-3 * time.Hour)},
		{Number: "18", Status: models.OrderStatusNew, UploadedAt: latest.Add(-4 * time.Hour)},
		{Number: "59", Status: models.OrderStatusProcessed, UploadedAt: latest.Add(-5 * time.Hour)},
	}
	called := false
	service := listFunc(func(_ context.Context, userID int64) ([]models.Order, error) {
		called = true
		assert.EqualValues(t, 42, userID)
		return orders, nil
	})
	router := httpserver.NewRouter(orders_transport_http.New(service, manager, zap.NewNop()).Routes()...)
	response := listRequest(router, token)

	require.Equal(t, http.StatusOK, response.Code)
	assert.True(t, called)
	assert.Equal(t, "application/json", response.Header().Get("Content-Type"))
	decoder := json.NewDecoder(response.Body)
	decoder.UseNumber()
	var got []map[string]any
	require.NoError(t, decoder.Decode(&got))
	require.Len(t, got, len(orders))
	for i, order := range orders {
		expected := map[string]any{
			"number":      order.Number,
			"status":      string(order.Status),
			"uploaded_at": order.UploadedAt.Format(time.RFC3339),
		}
		switch i {
		case 0:
			expected["accrual"] = json.Number(preciseAmount)
		case 1:
			expected["accrual"] = json.Number("0")
		}
		assert.Equal(t, expected, got[i])
	}
}

func TestListReturnsNoContent(t *testing.T) {
	manager, token := session(t)
	for _, orders := range [][]models.Order{nil, {}} {
		service := listFunc(func(_ context.Context, userID int64) ([]models.Order, error) {
			assert.EqualValues(t, 42, userID)
			return orders, nil
		})
		router := httpserver.NewRouter(orders_transport_http.New(service, manager, zap.NewNop()).Routes()...)
		response := listRequest(router, token)

		assert.Equal(t, http.StatusNoContent, response.Code)
		assert.Empty(t, response.Body.String())
	}
}

func TestListHandlesServiceError(t *testing.T) {
	manager, token := session(t)
	service := listFunc(func(context.Context, int64) ([]models.Order, error) {
		return nil, errors.New("private database error")
	})
	router := httpserver.NewRouter(orders_transport_http.New(service, manager, zap.NewNop()).Routes()...)
	response := listRequest(router, token)

	assert.Equal(t, http.StatusInternalServerError, response.Code)
	assert.Equal(t, "Internal Server Error\n", response.Body.String())
}

func TestListHandlesEncodingError(t *testing.T) {
	manager, token := session(t)
	service := listFunc(func(context.Context, int64) ([]models.Order, error) {
		return []models.Order{{
			Number:     "18",
			Status:     models.OrderStatusNew,
			UploadedAt: time.Date(10000, 1, 1, 0, 0, 0, 0, time.UTC),
		}}, nil
	})
	router := httpserver.NewRouter(orders_transport_http.New(service, manager, zap.NewNop()).Routes()...)
	response := listRequest(router, token)

	assert.Equal(t, http.StatusInternalServerError, response.Code)
	assert.Equal(t, "Internal Server Error\n", response.Body.String())
}

func TestListRequiresSessionCookie(t *testing.T) {
	manager, _ := session(t)
	otherManager, err := auth.NewJWTManager(strings.Repeat("b", 32))
	require.NoError(t, err)
	wrongSignature, err := otherManager.Issue(42)
	require.NoError(t, err)
	service := listFunc(func(context.Context, int64) ([]models.Order, error) {
		t.Fatal("unauthenticated request reached the service")
		return nil, nil
	})
	router := httpserver.NewRouter(orders_transport_http.New(service, manager, zap.NewNop()).Routes()...)

	for _, tt := range []struct{ name, token string }{
		{"no cookie", ""},
		{"invalid token", "wrong-token"},
		{"wrong signature", wrongSignature},
	} {
		t.Run(tt.name, func(t *testing.T) {
			response := listRequest(router, tt.token)
			assert.Equal(t, http.StatusUnauthorized, response.Code)
		})
	}
}

type listFunc func(context.Context, int64) ([]models.Order, error)

func (f listFunc) List(ctx context.Context, userID int64) ([]models.Order, error) {
	return f(ctx, userID)
}

func (f listFunc) Upload(context.Context, int64, string) (bool, error) {
	panic("listing orders must not upload an order")
}

func listRequest(router http.Handler, token string) *httptest.ResponseRecorder {
	request := httptest.NewRequest(http.MethodGet, "/api/user/orders", nil)
	if token != "" {
		request.AddCookie(&http.Cookie{Name: httpserver.SessionCookieName, Value: token})
	}
	response := httptest.NewRecorder()
	router.ServeHTTP(response, request)
	return response
}
