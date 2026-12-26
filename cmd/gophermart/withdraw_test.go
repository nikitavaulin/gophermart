package main

import (
	"context"
	"fmt"
	"net/http"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestIntegrationWithdrawPostgres(t *testing.T) {
	pool, uri := openTestDatabase(t)
	client, baseURL := startBalanceTestServer(t, uri, "")
	alice := registerBalanceTestUser(t, client, baseURL, "alice")
	bob := registerBalanceTestUser(t, client, baseURL, "bob")
	endpoint := baseURL + "/api/user/balance/withdraw"

	setBalance := func(t *testing.T, login, current string) {
		t.Helper()
		_, err := pool.Exec(t.Context(), `
			UPDATE balances SET current = $2::text::numeric
			WHERE user_id = (SELECT id FROM users WHERE login = $1)
		`, login, current)
		require.NoError(t, err)
	}
	checkBalance := func(t *testing.T, login, current, withdrawn string) {
		t.Helper()
		var matches bool
		err := pool.QueryRow(t.Context(), `
			SELECT b.current = $2::text::numeric AND b.withdrawn = $3::text::numeric
			FROM balances b JOIN users u ON u.id = b.user_id WHERE u.login = $1
		`, login, current, withdrawn).Scan(&matches)
		require.NoError(t, err)
		assert.True(t, matches, "expected %s to have current %s and withdrawn %s", login, current, withdrawn)
	}
	post := func(t *testing.T, session *http.Cookie, order, amount string, expected int) {
		t.Helper()
		status, err := postWithdrawal(t.Context(), client, endpoint, session, order, amount)
		require.NoError(t, err)
		require.Equal(t, expected, status)
	}

	t.Run("exact debit and retry", func(t *testing.T) {
		const order = "00018"
		const amount = "0.1234567890123456789"
		setBalance(t, "alice", amount)
		post(t, alice, order, amount, http.StatusOK)
		post(t, alice, order, "1.234567890123456789e-1", http.StatusOK)
		post(t, alice, order, "1", http.StatusConflict)
		post(t, bob, order, amount, http.StatusConflict)
		checkBalance(t, "alice", "0", amount)
		checkBalance(t, "bob", "0", "0")

		var login, recorded string
		var dated bool
		err := pool.QueryRow(t.Context(), `
			SELECT u.login, w.sum::text, w.processed_at <= now()
			FROM withdrawals w JOIN users u ON u.id = w.user_id WHERE w.order_number = $1
		`, order).Scan(&login, &recorded, &dated)
		require.NoError(t, err)
		assert.Equal(t, "alice", login)
		assert.Equal(t, amount, recorded)
		assert.True(t, dated)
	})

	t.Run("insufficient funds leaves no history", func(t *testing.T) {
		post(t, bob, "26", "1", http.StatusPaymentRequired)
		checkBalance(t, "bob", "0", "0")
		var count int
		require.NoError(t, pool.QueryRow(t.Context(), "SELECT count(*) FROM withdrawals WHERE order_number = '26'").Scan(&count))
		assert.Zero(t, count)
	})

	t.Run("concurrent debits cannot overdraw", func(t *testing.T) {
		racer := registerBalanceTestUser(t, client, baseURL, "racer")
		setBalance(t, "racer", "10")
		statuses := concurrentWithdrawalStatuses(t, client, endpoint, "7",
			withdrawalAttempt{racer, "34"}, withdrawalAttempt{racer, "42"})
		require.ElementsMatch(t, []int{http.StatusOK, http.StatusPaymentRequired}, statuses)
		checkBalance(t, "racer", "3", "7")

		var count int
		require.NoError(t, pool.QueryRow(t.Context(), "SELECT count(*) FROM withdrawals WHERE order_number IN ('34', '42')").Scan(&count))
		assert.Equal(t, 1, count)
	})

	t.Run("concurrent retries debit once", func(t *testing.T) {
		retry := registerBalanceTestUser(t, client, baseURL, "retry")
		setBalance(t, "retry", "10")
		statuses := concurrentWithdrawalStatuses(t, client, endpoint, "7",
			withdrawalAttempt{retry, "67"}, withdrawalAttempt{retry, "67"})
		require.ElementsMatch(t, []int{http.StatusOK, http.StatusOK}, statuses)
		checkBalance(t, "retry", "3", "7")
	})

	t.Run("concurrent users cannot pay the same order", func(t *testing.T) {
		first := registerBalanceTestUser(t, client, baseURL, "first")
		second := registerBalanceTestUser(t, client, baseURL, "second")
		setBalance(t, "first", "10")
		setBalance(t, "second", "10")
		statuses := concurrentWithdrawalStatuses(t, client, endpoint, "7",
			withdrawalAttempt{first, "75"}, withdrawalAttempt{second, "75"})
		require.ElementsMatch(t, []int{http.StatusOK, http.StatusConflict}, statuses)
		var owner string
		require.NoError(t, pool.QueryRow(t.Context(), `
			SELECT u.login FROM withdrawals w JOIN users u ON u.id = w.user_id WHERE w.order_number = '75'
		`).Scan(&owner))
		for _, login := range []string{"first", "second"} {
			if login == owner {
				checkBalance(t, login, "3", "7")
			} else {
				checkBalance(t, login, "10", "0")
			}
		}
	})

	t.Run("long order is debited only once", func(t *testing.T) {
		first := registerBalanceTestUser(t, client, baseURL, "long-first")
		second := registerBalanceTestUser(t, client, baseURL, "long-second")
		setBalance(t, "long-first", "10")
		setBalance(t, "long-second", "10")
		order := longTestOrderNumber(t, 3)

		statuses := concurrentWithdrawalStatuses(t, client, endpoint, "7",
			withdrawalAttempt{first, order}, withdrawalAttempt{second, order})
		require.ElementsMatch(t, []int{http.StatusOK, http.StatusConflict}, statuses)

		var owner string
		require.NoError(t, pool.QueryRow(t.Context(), `
			SELECT u.login FROM withdrawals w JOIN users u ON u.id = w.user_id WHERE w.order_number = $1
		`, order).Scan(&owner))
		winner, loser := first, second
		other := "long-second"
		if owner == "long-second" {
			winner, loser = second, first
			other = "long-first"
		}

		post(t, winner, order, "7", http.StatusOK)
		post(t, winner, order, "1", http.StatusConflict)
		post(t, loser, order, "7", http.StatusConflict)
		checkBalance(t, owner, "3", "7")
		checkBalance(t, other, "10", "0")

		history := readWithdrawalHistory(t, getUserAPI(t, client, baseURL+"/api/user/withdrawals", winner))
		require.Len(t, history, 1)
		require.Equal(t, order, history[0]["order"])
	})

	t.Run("history failure rolls back the balance", func(t *testing.T) {
		rollback := registerBalanceTestUser(t, client, baseURL, "rollback")
		setBalance(t, "rollback", "10")
		_, err := pool.Exec(t.Context(), `
			ALTER TABLE withdrawals ADD CONSTRAINT test_reject_withdrawal CHECK (order_number <> '59')
		`)
		require.NoError(t, err)
		post(t, rollback, "59", "1", http.StatusInternalServerError)
		checkBalance(t, "rollback", "10", "0")
	})
}

func postWithdrawal(ctx context.Context, client *http.Client, endpoint string, session *http.Cookie, order, amount string) (int, error) {
	body := fmt.Sprintf(`{"order":%q,"sum":%s}`, order, amount)
	request, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, strings.NewReader(body))
	if err != nil {
		return 0, err
	}
	request.Header.Set("Content-Type", "application/json")
	request.AddCookie(session)
	response, err := client.Do(request)
	if err != nil {
		return 0, err
	}
	defer response.Body.Close()
	return response.StatusCode, nil
}

type withdrawalAttempt struct {
	session *http.Cookie
	order   string
}

func concurrentWithdrawalStatuses(t *testing.T, client *http.Client, endpoint, amount string, attempts ...withdrawalAttempt) []int {
	t.Helper()
	type result struct {
		status int
		err    error
	}
	results := make(chan result, len(attempts))
	start := make(chan struct{})
	for _, attempt := range attempts {
		go func() {
			<-start
			status, err := postWithdrawal(t.Context(), client, endpoint, attempt.session, attempt.order, amount)
			results <- result{status: status, err: err}
		}()
	}
	close(start)
	statuses := make([]int, 0, len(attempts))
	for range attempts {
		result := <-results
		require.NoError(t, result.err)
		statuses = append(statuses, result.status)
	}
	return statuses
}
