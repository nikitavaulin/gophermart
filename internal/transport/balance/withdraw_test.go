package balance_test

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

	"github.com/nikitavaulin/gophermart/internal/apperrors"
	"github.com/nikitavaulin/gophermart/internal/auth"
	"github.com/nikitavaulin/gophermart/internal/httpserver"
	balancesvc "github.com/nikitavaulin/gophermart/internal/service/balance"
	balancehttp "github.com/nikitavaulin/gophermart/internal/transport/balance"
)

func TestWithdrawRoute(t *testing.T) {
	const userID int64 = 42
	manager, err := auth.NewJWTManager(strings.Repeat("s", 32))
	require.NoError(t, err)
	token, err := manager.Issue(userID)
	require.NoError(t, err)

	const order = "00000000000000000000000000000018"
	const body = `{"order":"` + order + `","sum":1.234567890123456789e-1}`
	const maxBytes = 1 << 20
	bodyAtLimit := body + strings.Repeat(" ", maxBytes-len(body))
	for _, tt := range []struct {
		name        string
		body        string
		token       string
		contentType string
		status      int
		repoCalled  bool
		repoErr     error
	}{
		{name: "success", body: body, token: token, status: http.StatusOK, repoCalled: true},
		{name: "body at the limit", body: bodyAtLimit, token: token, status: http.StatusOK, repoCalled: true},
		{name: "body over the limit", body: bodyAtLimit + " ", token: token, status: http.StatusBadRequest},
		{name: "no cookie", body: body, status: http.StatusUnauthorized},
		{name: "invalid cookie", body: body, token: "invalid", status: http.StatusUnauthorized},
		{name: "invalid checksum", body: `{"order":"19","sum":1}`, token: token, status: http.StatusUnprocessableEntity},
		{name: "non-ASCII digits", body: `{"order":"１８","sum":1}`, token: token, status: http.StatusUnprocessableEntity},
		{name: "missing order", body: `{"sum":1}`, token: token, status: http.StatusUnprocessableEntity},
		{name: "invalid content type", body: body, contentType: "text/plain", token: token, status: http.StatusBadRequest},
		{name: "malformed JSON", body: `{"order":`, token: token, status: http.StatusBadRequest},
		{name: "null JSON body", body: "null", token: token, status: http.StatusBadRequest},
		{name: "second JSON object", body: body + "{}", token: token, status: http.StatusBadRequest},
		{name: "missing amount", body: `{"order":"18"}`, token: token, status: http.StatusBadRequest},
		{name: "string amount", body: `{"order":"18","sum":"1"}`, token: token, status: http.StatusBadRequest},
		{name: "zero amount", body: `{"order":"18","sum":0}`, token: token, status: http.StatusBadRequest},
		{name: "negative amount", body: `{"order":"18","sum":-1}`, token: token, status: http.StatusBadRequest},
		{name: "non-finite amount", body: `{"order":"18","sum":"Infinity"}`, token: token, status: http.StatusBadRequest},
		{name: "amount exceeds numeric scale", body: `{"order":"18","sum":1e-16384}`, token: token, status: http.StatusBadRequest},
		{name: "amount exceeds numeric magnitude", body: `{"order":"18","sum":11e131071}`, token: token, status: http.StatusBadRequest},
		{name: "insufficient funds", body: body, token: token, status: http.StatusPaymentRequired, repoCalled: true, repoErr: apperrors.ErrInsufficientFunds},
		{name: "withdrawal conflict", body: body, token: token, status: http.StatusConflict, repoCalled: true, repoErr: apperrors.ErrWithdrawalConflict},
		{name: "storage failure", body: body, token: token, status: http.StatusInternalServerError, repoCalled: true, repoErr: errors.New("private database error")},
	} {
		t.Run(tt.name, func(t *testing.T) {
			repoCalled := false
			repo := withdrawRepository{withdraw: func(_ context.Context, id int64, number string, amount pgtype.Numeric) error {
				repoCalled = true
				if !tt.repoCalled {
					t.Fatal("invalid request reached the repository")
				}
				assert.Equal(t, userID, id)
				assert.Equal(t, order, number)
				raw, err := amount.MarshalJSON()
				assert.NoError(t, err)
				assert.Equal(t, "0.1234567890123456789", string(raw))
				return tt.repoErr
			}}
			transport := balancehttp.New(balancesvc.New(repo), manager, zap.NewNop())
			router := httpserver.NewRouter(transport.Routes()...)
			request := httptest.NewRequest(http.MethodPost, "/api/user/balance/withdraw", strings.NewReader(tt.body))
			contentType := tt.contentType
			if contentType == "" {
				contentType = "application/json; charset=utf-8"
			}
			request.Header.Set("Content-Type", contentType)
			if tt.token != "" {
				request.AddCookie(&http.Cookie{Name: httpserver.SessionCookieName, Value: tt.token})
			}
			response := httptest.NewRecorder()
			router.ServeHTTP(response, request)

			assert.Equal(t, tt.status, response.Code)
			assert.Equal(t, tt.repoCalled, repoCalled)
			if tt.status == http.StatusInternalServerError {
				assert.Equal(t, "Internal Server Error\n", response.Body.String())
			}
		})
	}
}

type withdrawRepository struct {
	repositoryFunc
	withdraw func(context.Context, int64, string, pgtype.Numeric) error
}

func (r withdrawRepository) Withdraw(ctx context.Context, userID int64, order string, amount pgtype.Numeric) error {
	return r.withdraw(ctx, userID, order, amount)
}
