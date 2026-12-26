package accrual

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgtype"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/zap"

	"github.com/nikitavaulin/gophermart/internal/models"
)

func TestGetOrderReturnsCalculation(t *testing.T) {
	const number = "000123456789012345678901234567890"
	const amount = "12345678901234567890.123456789"

	for _, tt := range []struct {
		name    string
		status  string
		accrual string
		want    models.OrderStatus
	}{
		{"registered", "REGISTERED", "", models.OrderStatusNew},
		{"processing", "PROCESSING", "", models.OrderStatusProcessing},
		{"invalid", "INVALID", "", models.OrderStatusInvalid},
		{"processed with accrual", "PROCESSED", amount, models.OrderStatusProcessed},
		{"processed with zero accrual", "PROCESSED", "0", models.OrderStatusProcessed},
		{"processed without accrual", "PROCESSED", "", models.OrderStatusProcessed},
	} {
		t.Run(tt.name, func(t *testing.T) {
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				assert.Equal(t, http.MethodGet, r.Method)
				assert.Equal(t, "/api/orders/"+number, r.URL.Path)
				assert.Empty(t, r.URL.RawQuery)
				assert.Zero(t, r.ContentLength)

				response := map[string]any{"order": number, "status": tt.status}
				if tt.accrual != "" {
					response["accrual"] = json.Number(tt.accrual)
				}
				w.Header().Set("Content-Type", "application/json")
				assert.NoError(t, json.NewEncoder(w).Encode(response))
			}))
			defer server.Close()

			got, err := New(server.URL+"/", time.Second, zap.NewNop()).GetOrder(t.Context(), number)

			require.NoError(t, err)
			require.NotNil(t, got)
			assert.Equal(t, number, got.Number)
			assert.Equal(t, tt.want, got.Status)

			var expected *pgtype.Numeric
			if tt.accrual != "" {
				expected = new(pgtype.Numeric)
				require.NoError(t, expected.Scan(tt.accrual))
			}
			assert.Equal(t, expected, got.Accrual)
		})
	}
}

func TestGetOrderReturnsNoCalculation(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusNoContent)
	}))
	defer server.Close()

	got, err := New(server.URL, time.Second, zap.NewNop()).GetOrder(t.Context(), "18")

	require.NoError(t, err)
	assert.Nil(t, got)
}

func TestGetOrderReturnsRetryAfter(t *testing.T) {
	minute := time.Minute
	zero := time.Duration(0)

	for _, tt := range []struct {
		name   string
		header string
		want   *time.Duration
	}{
		{"valid delay", "60", &minute},
		{"explicit zero delay", "0", &zero},
		{"missing header", "", nil},
		{"invalid header", "invalid", nil},
		{"negative delay", "-1", nil},
		{"overflowing delay", "9223372037", nil},
	} {
		t.Run(tt.name, func(t *testing.T) {
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if tt.header != "" {
					w.Header().Set("Retry-After", tt.header)
				}
				http.Error(w, "No more than N requests per minute allowed", http.StatusTooManyRequests)
			}))
			defer server.Close()

			got, err := New(server.URL, time.Second, zap.NewNop()).GetOrder(t.Context(), "18")

			assert.Nil(t, got)
			var rateLimit *RateLimitError
			require.ErrorAs(t, err, &rateLimit)
			assert.Equal(t, tt.want, rateLimit.RetryAfter)
			assert.ErrorContains(t, err, "429")
		})
	}
}

func TestGetOrderReturnsHTTPError(t *testing.T) {
	for _, status := range []int{http.StatusInternalServerError, http.StatusServiceUnavailable} {
		t.Run(http.StatusText(status), func(t *testing.T) {
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				http.Error(w, http.StatusText(status), status)
			}))
			defer server.Close()

			got, err := New(server.URL, time.Second, zap.NewNop()).GetOrder(t.Context(), "18")

			assert.Nil(t, got)
			assert.ErrorContains(t, err, fmt.Sprint(status))
		})
	}
}

func TestGetOrderRejectsInvalidResponse(t *testing.T) {
	for _, tt := range []struct {
		name string
		body string
	}{
		{"malformed JSON", `{"order":"18","status":`},
		{"missing order", `{"status":"PROCESSED","accrual":10}`},
		{"different order", `{"order":"59","status":"PROCESSED","accrual":10}`},
		{"missing status", `{"order":"18"}`},
		{"unknown status", `{"order":"18","status":"UNKNOWN"}`},
		{"invalid accrual type", `{"order":"18","status":"PROCESSED","accrual":"10"}`},
		{"negative accrual", `{"order":"18","status":"PROCESSED","accrual":-10}`},
		{"non-finite accrual", `{"order":"18","status":"PROCESSED","accrual":"Infinity"}`},
		{"accrual before processing finished", `{"order":"18","status":"PROCESSING","accrual":10}`},
		{"multiple JSON values", `{"order":"18","status":"PROCESSED"}{}`},
	} {
		t.Run(tt.name, func(t *testing.T) {
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				w.Header().Set("Content-Type", "application/json")
				_, err := fmt.Fprint(w, tt.body)
				assert.NoError(t, err)
			}))
			defer server.Close()

			got, err := New(server.URL, time.Second, zap.NewNop()).GetOrder(t.Context(), "18")

			assert.Nil(t, got)
			assert.Error(t, err)
		})
	}
}

func TestGetOrderReturnsNetworkError(t *testing.T) {
	server := httptest.NewServer(http.NotFoundHandler())
	client := New(server.URL, time.Second, zap.NewNop())
	server.Close()

	got, err := client.GetOrder(t.Context(), "18")

	assert.Nil(t, got)
	assert.Error(t, err)
}

func TestGetOrderUsesRequestContext(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		cancel()
		select {
		case <-r.Context().Done():
		case <-time.After(2 * time.Second):
		}
	}))
	defer server.Close()

	got, err := New(server.URL, time.Second, zap.NewNop()).GetOrder(ctx, "18")

	assert.Nil(t, got)
	assert.ErrorIs(t, err, context.Canceled)
}

func TestGetOrderUsesHTTPTimeout(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		select {
		case <-r.Context().Done():
		case <-time.After(2 * time.Second):
		}
	}))
	defer server.Close()

	got, err := New(server.URL, 50*time.Millisecond, zap.NewNop()).GetOrder(t.Context(), "18")

	assert.Nil(t, got)
	assert.ErrorIs(t, err, context.DeadlineExceeded)
}
