package main

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestRunBalancePostgres(t *testing.T) {
	pool, uri := openTestDatabase(t)
	client, baseURL := startBalanceTestServer(t, uri, "")
	alice := registerBalanceTestUser(t, client, baseURL, "alice")
	bob := registerBalanceTestUser(t, client, baseURL, "bob")

	t.Run("authorization required", func(t *testing.T) {
		for _, session := range []*http.Cookie{nil, {Name: "session", Value: "invalid-token"}} {
			response := requestBalance(t, client, baseURL, session)
			assert.Equal(t, http.StatusUnauthorized, response.StatusCode)
		}
	})

	t.Run("initial balance", func(t *testing.T) {
		assertBalance(t, requestBalance(t, client, baseURL, alice), "0", "0")
	})

	t.Run("precise and isolated balances", func(t *testing.T) {
		const current = "12345678901234567890.123456789"
		const withdrawn = "42.125"
		_, err := pool.Exec(t.Context(), `
			UPDATE balances SET current = $1::text::numeric, withdrawn = $2::text::numeric
			WHERE user_id = (SELECT id FROM users WHERE login = 'alice')
		`, current, withdrawn)
		require.NoError(t, err)

		assertBalance(t, requestBalance(t, client, baseURL, alice), current, withdrawn)
		assertBalance(t, requestBalance(t, client, baseURL, bob), "0", "0")
	})

	t.Run("storage error", func(t *testing.T) {
		_, err := pool.Exec(t.Context(), `
			DELETE FROM balances WHERE user_id = (SELECT id FROM users WHERE login = 'alice')
		`)
		require.NoError(t, err)

		response := requestBalance(t, client, baseURL, alice)
		body, err := io.ReadAll(response.Body)
		require.NoError(t, err)
		assert.Equal(t, http.StatusInternalServerError, response.StatusCode)
		assert.Equal(t, "Internal Server Error\n", string(body))
	})
}

func startBalanceTestServer(t *testing.T, uri, accrualURL string) (*http.Client, string) {
	t.Helper()
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	require.NoError(t, err)
	addr := listener.Addr().String()
	require.NoError(t, listener.Close())

	t.Setenv("JWT_SECRET", strings.Repeat("s", 32))
	t.Setenv("COOKIE_SECURE", "false")
	ctx, cancel := context.WithTimeout(t.Context(), 30*time.Second)
	var stdout, stderr bytes.Buffer
	done := make(chan int, 1)
	go func() {
		done <- run(ctx, []string{"-a", addr, "-d", uri, "-r", accrualURL}, &stdout, &stderr)
	}()
	t.Cleanup(func() {
		cancel()
		select {
		case code := <-done:
			assert.Zero(t, code, stderr.String())
		case <-time.After(5 * time.Second):
			t.Error("application did not stop after cancellation")
		}
	})

	client := &http.Client{Timeout: 2 * time.Second}
	t.Cleanup(client.CloseIdleConnections)
	baseURL := "http://" + addr
	require.Eventually(t, func() bool {
		response, err := client.Get(baseURL + "/")
		if err != nil {
			return false
		}
		response.Body.Close()
		return response.StatusCode == http.StatusNotFound
	}, 10*time.Second, 50*time.Millisecond)
	return client, baseURL
}

func registerBalanceTestUser(t *testing.T, client *http.Client, baseURL, login string) *http.Cookie {
	t.Helper()
	body := fmt.Sprintf(`{"login":%q,"password":"password"}`, login)
	response, err := client.Post(baseURL+"/api/user/register", "application/json", strings.NewReader(body))
	require.NoError(t, err)
	defer response.Body.Close()
	require.Equal(t, http.StatusOK, response.StatusCode)
	cookies := response.Cookies()
	require.Len(t, cookies, 1)
	return cookies[0]
}

func requestBalance(t *testing.T, client *http.Client, baseURL string, session *http.Cookie) *http.Response {
	t.Helper()
	request, err := http.NewRequestWithContext(t.Context(), http.MethodGet, baseURL+"/api/user/balance", nil)
	require.NoError(t, err)
	if session != nil {
		request.AddCookie(session)
	}
	response, err := client.Do(request)
	require.NoError(t, err)
	t.Cleanup(func() { response.Body.Close() })
	return response
}

func assertBalance(t *testing.T, response *http.Response, current, withdrawn string) {
	t.Helper()
	require.Equal(t, http.StatusOK, response.StatusCode)
	assert.Equal(t, "application/json", response.Header.Get("Content-Type"))
	body, err := io.ReadAll(response.Body)
	require.NoError(t, err)
	var fields map[string]json.RawMessage
	require.NoError(t, json.Unmarshal(body, &fields))
	assert.Len(t, fields, 2)
	assert.Equal(t, current, string(fields["current"]))
	assert.Equal(t, withdrawn, string(fields["withdrawn"]))
}
