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

func TestIntegrationBalancePostgres(t *testing.T) {
	pool, uri := openTestDatabase(t)
	client, baseURL := startBalanceTestServer(t, uri, "")
	endpoint := baseURL + "/api/user/balance"
	alice := registerBalanceTestUser(t, client, baseURL, "alice")
	bob := registerBalanceTestUser(t, client, baseURL, "bob")

	t.Run("authorization required", func(t *testing.T) {
		for _, session := range []*http.Cookie{nil, {Name: "session", Value: "invalid-token"}} {
			response := getUserAPI(t, client, endpoint, session)
			assert.Equal(t, http.StatusUnauthorized, response.statusCode)
		}
	})

	t.Run("initial balance", func(t *testing.T) {
		assertBalance(t, getUserAPI(t, client, endpoint, alice), "0", "0")
	})

	t.Run("precise and isolated balances", func(t *testing.T) {
		const current = "12345678901234567890.123456789"
		const withdrawn = "42.125"
		_, err := pool.Exec(t.Context(), `
			UPDATE balances SET current = $1::text::numeric, withdrawn = $2::text::numeric
			WHERE user_id = (SELECT id FROM users WHERE login = 'alice')
		`, current, withdrawn)
		require.NoError(t, err)

		assertBalance(t, getUserAPI(t, client, endpoint, alice), current, withdrawn)
		assertBalance(t, getUserAPI(t, client, endpoint, bob), "0", "0")
	})

	t.Run("storage error", func(t *testing.T) {
		_, err := pool.Exec(t.Context(), `
			DELETE FROM balances WHERE user_id = (SELECT id FROM users WHERE login = 'alice')
		`)
		require.NoError(t, err)

		response := getUserAPI(t, client, endpoint, alice)
		assert.Equal(t, http.StatusInternalServerError, response.statusCode)
		assert.Equal(t, "Internal Server Error\n", string(response.body))
	})
}

func startBalanceTestServer(t *testing.T, uri, accrualURL string) (*http.Client, string) {
	t.Helper()
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	require.NoError(t, err)
	t.Cleanup(func() { _ = listener.Close() })
	addr := listener.Addr().String()

	t.Setenv("JWT_SECRET", strings.Repeat("s", 32))
	t.Setenv("COOKIE_SECURE", "false")
	ctx, cancel := context.WithTimeout(t.Context(), 30*time.Second)
	var stdout, stderr bytes.Buffer
	done := make(chan int, 1)
	go func() {
		done <- runWithListener(ctx, []string{"-d", uri, "-r", accrualURL}, &stdout, &stderr, listener)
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

type testHTTPResponse struct {
	statusCode  int
	contentType string
	body        []byte
}

func getUserAPI(t *testing.T, client *http.Client, endpoint string, session *http.Cookie) testHTTPResponse {
	t.Helper()
	request, err := http.NewRequestWithContext(t.Context(), http.MethodGet, endpoint, nil)
	require.NoError(t, err)
	if session != nil {
		request.AddCookie(session)
	}
	response, err := client.Do(request)
	require.NoError(t, err)
	defer response.Body.Close()

	body, err := io.ReadAll(response.Body)
	require.NoError(t, err)
	return testHTTPResponse{
		statusCode:  response.StatusCode,
		contentType: response.Header.Get("Content-Type"),
		body:        body,
	}
}

func assertBalance(t *testing.T, response testHTTPResponse, current, withdrawn string) {
	t.Helper()
	require.Equal(t, http.StatusOK, response.statusCode)
	assert.Equal(t, "application/json", response.contentType)
	var fields map[string]json.RawMessage
	require.NoError(t, json.Unmarshal(response.body, &fields))
	assert.Len(t, fields, 2)
	assert.Equal(t, current, string(fields["current"]))
	assert.Equal(t, withdrawn, string(fields["withdrawn"]))
}
