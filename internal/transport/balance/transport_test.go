package balance_transport_http_test

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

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

func TestBalanceRoute(t *testing.T) {
	const userID int64 = 42
	manager, err := auth.NewJWTManager(strings.Repeat("s", 32))
	require.NoError(t, err)
	token, err := manager.Issue(userID)
	require.NoError(t, err)
	dbErr := errors.New("private database error")
	balance := models.Balance{
		Current:   pgtype.Numeric{Valid: true},
		Withdrawn: pgtype.Numeric{Valid: true},
	}

	for _, tt := range []struct {
		name, token string
		status      int
		err         error
	}{
		{name: "authorized", token: token, status: http.StatusOK},
		{name: "no cookie", status: http.StatusUnauthorized},
		{name: "invalid cookie", token: "invalid-token", status: http.StatusUnauthorized},
		{name: "repository error", token: token, status: http.StatusInternalServerError, err: dbErr},
	} {
		t.Run(tt.name, func(t *testing.T) {
			calls := 0
			repo := repositoryFunc(func(ctx context.Context, id int64) (models.Balance, error) {
				calls++
				assert.Equal(t, userID, id)
				idFromContext, ok := httpserver.UserIDFromContext(ctx)
				assert.True(t, ok)
				assert.Equal(t, userID, idFromContext)
				return balance, tt.err
			})
			transport := balance_transport_http.New(balance_service.New(repo), manager, zap.NewNop())
			router := httpserver.NewRouter(transport.Routes()...)
			request := httptest.NewRequest(http.MethodGet, "/api/user/balance", nil)
			if tt.token != "" {
				request.AddCookie(&http.Cookie{Name: httpserver.SessionCookieName, Value: tt.token})
			}
			response := httptest.NewRecorder()
			router.ServeHTTP(response, request)

			require.Equal(t, tt.status, response.Code)
			switch tt.status {
			case http.StatusOK:
				assert.Equal(t, 1, calls)
				assert.Equal(t, "application/json", response.Header().Get("Content-Type"))
				assert.JSONEq(t, `{"current":0,"withdrawn":0}`, response.Body.String())
			case http.StatusUnauthorized:
				assert.Zero(t, calls)
			case http.StatusInternalServerError:
				assert.Equal(t, 1, calls)
				assert.Equal(t, "Internal Server Error\n", response.Body.String())
			}
		})
	}
}

type repositoryFunc func(context.Context, int64) (models.Balance, error)

func (f repositoryFunc) Get(ctx context.Context, userID int64) (models.Balance, error) {
	return f(ctx, userID)
}

func (f repositoryFunc) Withdraw(context.Context, int64, string, pgtype.Numeric) error {
	panic("reading the balance must not withdraw points")
}

func (f repositoryFunc) ListWithdrawals(context.Context, int64) ([]models.Withdrawal, error) {
	panic("reading the balance or withdrawing points must not read withdrawal history")
}
