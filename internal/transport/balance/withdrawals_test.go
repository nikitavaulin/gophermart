package balance_transport_http_test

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
	"github.com/nikitavaulin/gophermart/internal/service/balance"
	"github.com/nikitavaulin/gophermart/internal/transport/balance"
)

func TestWithdrawalHistoryRoute(t *testing.T) {
	const userID int64 = 42
	const preciseSum = "12345678901234567890.123456789"
	manager, err := auth.NewJWTManager(strings.Repeat("s", 32))
	require.NoError(t, err)
	token, err := manager.Issue(userID)
	require.NoError(t, err)
	var sum pgtype.Numeric
	require.NoError(t, sum.Scan(preciseSum))
	history := []models.Withdrawal{
		{
			OrderNumber: "00000000000000000000000000000018",
			Sum:         sum,
			ProcessedAt: time.Date(2020, 12, 9, 16, 9, 57, 0,
				time.FixedZone("UTC+3", 3*60*60)),
		},
	}

	for _, tt := range []struct {
		name    string
		token   string
		history []models.Withdrawal
		repoErr error
		status  int
	}{
		{name: "history", token: token, history: history, status: http.StatusOK},
		{name: "empty history", token: token, status: http.StatusNoContent},
		{name: "no cookie", status: http.StatusUnauthorized},
		{name: "invalid cookie", token: "invalid-token", status: http.StatusUnauthorized},
		{name: "storage failure", token: token, repoErr: errors.New("private database error"), status: http.StatusInternalServerError},
	} {
		t.Run(tt.name, func(t *testing.T) {
			calls := 0
			repo := withdrawalHistoryRepository{
				list: func(ctx context.Context, id int64) ([]models.Withdrawal, error) {
					calls++
					assert.Equal(t, userID, id)
					idFromContext, ok := httpserver.UserIDFromContext(ctx)
					assert.True(t, ok)
					assert.Equal(t, userID, idFromContext)
					return tt.history, tt.repoErr
				},
			}
			transport := balance_transport_http.New(balance_service.New(repo), manager, zap.NewNop())
			router := httpserver.NewRouter(transport.Routes()...)
			request := httptest.NewRequest(http.MethodGet, "/api/user/withdrawals?user_id=99", nil)
			if tt.token != "" {
				request.AddCookie(&http.Cookie{Name: httpserver.SessionCookieName, Value: tt.token})
			}
			response := httptest.NewRecorder()
			router.ServeHTTP(response, request)

			require.Equal(t, tt.status, response.Code)
			if tt.status == http.StatusUnauthorized {
				assert.Zero(t, calls)
				return
			}
			assert.Equal(t, 1, calls)
			switch tt.status {
			case http.StatusOK:
				assert.Equal(t, "application/json", response.Header().Get("Content-Type"))
				decoder := json.NewDecoder(response.Body)
				decoder.UseNumber()
				var body []map[string]any
				require.NoError(t, decoder.Decode(&body))
				assert.Equal(t, []map[string]any{
					{"order": history[0].OrderNumber, "sum": json.Number(preciseSum), "processed_at": "2020-12-09T13:09:57Z"},
				}, body)
			case http.StatusNoContent:
				assert.Empty(t, response.Body.String())
			case http.StatusInternalServerError:
				assert.Equal(t, "Internal Server Error\n", response.Body.String())
			}
		})
	}
}

type withdrawalHistoryRepository struct {
	repositoryFunc
	list func(context.Context, int64) ([]models.Withdrawal, error)
}

func (r withdrawalHistoryRepository) ListWithdrawals(ctx context.Context, userID int64) ([]models.Withdrawal, error) {
	return r.list(ctx, userID)
}
