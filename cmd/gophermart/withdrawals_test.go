package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestIntegrationWithdrawalHistoryPostgres(t *testing.T) {
	pool, uri := openTestDatabase(t)
	accrual := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		order := strings.TrimPrefix(r.URL.Path, "/api/orders/")
		w.Header().Set("Content-Type", "application/json")
		_, err := fmt.Fprintf(w, `{"order":%q,"status":"PROCESSED","accrual":12345678901234567900}`, order)
		assert.NoError(t, err)
	}))
	t.Cleanup(accrual.Close)
	client, baseURL := startBalanceTestServer(t, uri, accrual.URL)
	historyEndpoint := baseURL + "/api/user/withdrawals"
	alice := registerBalanceTestUser(t, client, baseURL, "alice")
	bob := registerBalanceTestUser(t, client, baseURL, "bob")

	t.Run("authorization required", func(t *testing.T) {
		response := getUserAPI(t, client, historyEndpoint, nil)
		assert.Equal(t, http.StatusUnauthorized, response.statusCode)
	})

	t.Run("empty history", func(t *testing.T) {
		response := getUserAPI(t, client, historyEndpoint, alice)
		require.Equal(t, http.StatusNoContent, response.statusCode)
		assert.Empty(t, response.body)
	})

	t.Run("accrual to ordered and isolated history", func(t *testing.T) {
		uploadTestOrder(t, client, baseURL, alice, "18", http.StatusAccepted)
		uploadTestOrder(t, client, baseURL, bob, "26", http.StatusAccepted)
		require.Eventually(t, func() bool {
			var processed int
			err := pool.QueryRow(t.Context(), "SELECT count(*) FROM orders WHERE status = 'PROCESSED'").Scan(&processed)
			return err == nil && processed == 2
		}, 10*time.Second, 50*time.Millisecond)

		const preciseSum = "12345678901234567890.123456789"
		endpoint := baseURL + "/api/user/balance/withdraw"
		for _, attempt := range []struct {
			session    *http.Cookie
			order, sum string
		}{
			{alice, "00034", preciseSum},
			{alice, "42", "1.25"},
			{alice, "59", "2"},
			{bob, "67", "2.5"},
		} {
			status, err := postWithdrawal(t.Context(), client, endpoint, attempt.session, attempt.order, attempt.sum)
			require.NoError(t, err)
			require.Equal(t, http.StatusOK, status)
		}

		// Make two rows tie on time and give a higher ID to an older row.
		older := time.Date(2020, 12, 9, 12, 0, 0, 0, time.UTC)
		newer := older.Add(time.Hour)
		_, err := pool.Exec(t.Context(), `
			UPDATE withdrawals
			SET processed_at = CASE WHEN order_number = '59' THEN $1::timestamptz ELSE $2::timestamptz END
		`, older, newer)
		require.NoError(t, err)

		assert.Equal(t, []map[string]any{
			{"order": "42", "sum": json.Number("1.25"), "processed_at": newer.Format(time.RFC3339)},
			{"order": "00034", "sum": json.Number(preciseSum), "processed_at": newer.Format(time.RFC3339)},
			{"order": "59", "sum": json.Number("2"), "processed_at": older.Format(time.RFC3339)},
		}, readWithdrawalHistory(t, getUserAPI(t, client, historyEndpoint, alice)))

		assert.Equal(t, []map[string]any{
			{"order": "67", "sum": json.Number("2.5"), "processed_at": newer.Format(time.RFC3339)},
		}, readWithdrawalHistory(t, getUserAPI(t, client, historyEndpoint, bob)))
	})
}

func uploadTestOrder(t *testing.T, client *http.Client, baseURL string, session *http.Cookie, order string, status int) {
	t.Helper()
	request, err := http.NewRequestWithContext(t.Context(), http.MethodPost, baseURL+"/api/user/orders", strings.NewReader(order))
	require.NoError(t, err)
	request.Header.Set("Content-Type", "text/plain")
	request.AddCookie(session)
	response, err := client.Do(request)
	require.NoError(t, err)
	defer response.Body.Close()
	require.Equal(t, status, response.StatusCode)
}

func readWithdrawalHistory(t *testing.T, response testHTTPResponse) []map[string]any {
	t.Helper()
	require.Equal(t, http.StatusOK, response.statusCode)
	assert.Equal(t, "application/json", response.contentType)
	decoder := json.NewDecoder(bytes.NewReader(response.body))
	decoder.UseNumber()
	var history []map[string]any
	require.NoError(t, decoder.Decode(&history))
	return history
}
