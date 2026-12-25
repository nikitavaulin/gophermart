package accrual

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/zap"
	"go.uber.org/zap/zaptest/observer"
)

func TestGetOrderLogsRequestAndResult(t *testing.T) {
	const number = "00018"
	const amount = "12345678901234567890.123456789"
	for _, tt := range []struct {
		name        string
		httpStatus  int
		body        string
		orderStatus string
		errorText   string
	}{
		{name: "calculated", httpStatus: http.StatusOK, body: `{"order":"00018","status":"PROCESSED","accrual":` + amount + `}`, orderStatus: "PROCESSED"},
		{name: "unknown order", httpStatus: http.StatusNoContent},
		{name: "rate limited", httpStatus: http.StatusTooManyRequests, errorText: "HTTP 429"},
		{name: "invalid response", httpStatus: http.StatusOK, body: "{", errorText: "decode accrual response"},
		{name: "canceled", errorText: "context canceled"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			core, logs := observer.New(zap.InfoLevel)
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				assert.Equal(t, 1, logs.Len(), "the request must be logged before sending")
				w.WriteHeader(tt.httpStatus)
				if tt.body != "" {
					_, err := fmt.Fprint(w, tt.body)
					assert.NoError(t, err)
				}
			}))
			defer server.Close()

			ctx, cancel := context.WithCancel(t.Context())
			defer cancel()
			if tt.httpStatus == 0 {
				cancel()
			}
			result, err := New(server.URL, time.Second, zap.New(core)).GetOrder(ctx, number)
			if tt.errorText == "" {
				require.NoError(t, err)
			} else {
				require.ErrorContains(t, err, tt.errorText)
			}

			entries := logs.All()
			require.Len(t, entries, 2)
			assert.Equal(t, "sending accrual request", entries[0].Message)
			assert.Equal(t, map[string]any{
				"order": number, "method": http.MethodGet, "path": "/api/orders/" + number,
			}, entries[0].ContextMap())

			assert.Equal(t, "accrual request completed", entries[1].Message)
			fields := entries[1].ContextMap()
			assert.Equal(t, number, fields["order"])
			assert.Contains(t, fields, "duration")
			if tt.httpStatus == 0 {
				assert.NotContains(t, fields, "http_status")
			} else {
				assert.EqualValues(t, tt.httpStatus, fields["http_status"])
			}
			if tt.orderStatus != "" {
				require.NotNil(t, result)
				assert.Equal(t, tt.orderStatus, fields["order_status"])
				assert.Equal(t, result.Accrual, fields["accrual"])
			} else {
				assert.NotContains(t, fields, "order_status")
				assert.NotContains(t, fields, "accrual")
			}
			if tt.errorText != "" {
				assert.Contains(t, fields["error"], tt.errorText)
			} else {
				assert.NotContains(t, fields, "error")
			}
		})
	}
}
