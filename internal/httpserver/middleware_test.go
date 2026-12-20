package httpserver_test

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/golang-jwt/jwt/v5"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/zap"
	"go.uber.org/zap/zaptest/observer"

	"github.com/nikitavaulin/gophermart/internal/auth"
	"github.com/nikitavaulin/gophermart/internal/httpserver"
)

func TestAuthorizePassesUserIDToProtectedRoute(t *testing.T) {
	const userID int64 = 42
	manager, err := auth.NewJWTManager(strings.Repeat("s", 32))
	require.NoError(t, err)
	token, err := manager.Issue(userID)
	require.NoError(t, err)

	router := httpserver.NewRouter(
		httpserver.Route{
			Method:      http.MethodGet,
			Path:        "/private",
			Middlewares: []httpserver.Middleware{httpserver.Authorize(manager)},
			Handler: func(w http.ResponseWriter, r *http.Request) {
				id, ok := httpserver.UserIDFromContext(r.Context())
				assert.True(t, ok)
				assert.Equal(t, userID, id)
				w.WriteHeader(http.StatusNoContent)
			},
		},
		httpserver.Route{
			Method: http.MethodPost,
			Path:   "/api/user/login",
			Handler: func(w http.ResponseWriter, r *http.Request) {
				_, ok := httpserver.UserIDFromContext(r.Context())
				assert.False(t, ok)
				w.WriteHeader(http.StatusOK)
			},
		},
	)

	request := httptest.NewRequest(http.MethodGet, "/private", nil)
	request.AddCookie(&http.Cookie{Name: "session", Value: token})
	response := httptest.NewRecorder()
	router.ServeHTTP(response, request)
	assert.Equal(t, http.StatusNoContent, response.Code)

	response = httptest.NewRecorder()
	router.ServeHTTP(response, httptest.NewRequest(http.MethodGet, "/private", nil))
	assert.Equal(t, http.StatusUnauthorized, response.Code)

	response = httptest.NewRecorder()
	router.ServeHTTP(response, httptest.NewRequest(http.MethodPost, "/api/user/login", nil))
	assert.Equal(t, http.StatusOK, response.Code)
}

func TestAuthorizeRejectsInvalidTokens(t *testing.T) {
	secret := strings.Repeat("s", 32)
	manager, err := auth.NewJWTManager(secret)
	require.NoError(t, err)
	expired, err := jwt.NewWithClaims(jwt.SigningMethodHS256, jwt.MapClaims{
		"iss":     "gophermart",
		"user_id": 42,
		"exp":     time.Now().Add(-time.Hour).Unix(),
	}).SignedString([]byte(secret))
	require.NoError(t, err)
	otherManager, err := auth.NewJWTManager(strings.Repeat("x", 32))
	require.NoError(t, err)
	wrongSignature, err := otherManager.Issue(42)
	require.NoError(t, err)

	handler := httpserver.Authorize(manager)(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {
		t.Fatal("unauthorized request reached the handler")
	}))
	tests := []struct {
		name  string
		token string
	}{
		{"empty token", ""},
		{"malformed token", "invalid"},
		{"expired token", expired},
		{"wrong signature", wrongSignature},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			request := httptest.NewRequest(http.MethodGet, "/private", nil)
			request.AddCookie(&http.Cookie{Name: "session", Value: tt.token})
			response := httptest.NewRecorder()

			handler.ServeHTTP(response, request)

			assert.Equal(t, http.StatusUnauthorized, response.Code)
			assert.Equal(t, "Unauthorized\n", response.Body.String())
		})
	}
}

func TestLogRequestsRecordsResponse(t *testing.T) {
	tests := []struct {
		name   string
		write  func(http.ResponseWriter)
		status int
		size   int
	}{
		{"implicit OK", func(w http.ResponseWriter) { _, _ = w.Write([]byte("hello")) }, http.StatusOK, 5},
		{"explicit status", func(w http.ResponseWriter) {
			w.WriteHeader(http.StatusBadRequest)
			_, _ = w.Write([]byte("bad"))
			w.WriteHeader(http.StatusInternalServerError)
		}, http.StatusBadRequest, 3},
		{"empty response", func(http.ResponseWriter) {}, http.StatusOK, 0},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			core, logs := observer.New(zap.InfoLevel)
			handler := httpserver.LogRequests(zap.New(core))(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
				require.Equal(t, 1, logs.Len())
				entry := logs.All()[0]
				assert.Equal(t, "HTTP request received", entry.Message)
				fields := entry.ContextMap()
				assert.Equal(t, http.MethodPost, fields["method"])
				assert.Equal(t, "/example", fields["path"])
				assert.NotContains(t, fields, "status")
				tt.write(w)
			}))
			request := httptest.NewRequest(http.MethodPost, "/example?secret=private", nil)
			response := httptest.NewRecorder()

			handler.ServeHTTP(response, request)

			assert.Equal(t, tt.status, response.Code)
			require.Equal(t, 2, logs.Len())
			entry := logs.All()[1]
			assert.Equal(t, "HTTP response completed", entry.Message)
			fields := entry.ContextMap()
			assert.Equal(t, http.MethodPost, fields["method"])
			assert.Equal(t, "/example", fields["path"])
			assert.EqualValues(t, tt.status, fields["status"])
			assert.EqualValues(t, tt.size, fields["size"])
			assert.Contains(t, fields, "duration")
		})
	}
}

func TestRecoverPanicsReturnsInternalError(t *testing.T) {
	core, logs := observer.New(zap.ErrorLevel)
	handler := httpserver.RecoverPanics(zap.New(core))(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Set-Cookie", "session=private")
		w.Header().Set("Content-Length", "1")
		panic("private panic")
	}))
	response := httptest.NewRecorder()

	handler.ServeHTTP(response, httptest.NewRequest(http.MethodGet, "/example", nil))

	assert.Equal(t, http.StatusInternalServerError, response.Code)
	assert.Equal(t, "Internal Server Error\n", response.Body.String())
	assert.Empty(t, response.Header().Get("Set-Cookie"))
	assert.Empty(t, response.Header().Get("Content-Length"))
	require.Equal(t, 1, logs.Len())
	assert.Contains(t, logs.All()[0].ContextMap(), "stack")
}

func TestRecoverPanicsPassesNormalResponses(t *testing.T) {
	core, logs := observer.New(zap.ErrorLevel)
	handler := httpserver.RecoverPanics(zap.New(core))(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusAccepted)
		_, _ = w.Write([]byte("accepted"))
	}))
	response := httptest.NewRecorder()

	handler.ServeHTTP(response, httptest.NewRequest(http.MethodGet, "/example", nil))

	assert.Equal(t, http.StatusAccepted, response.Code)
	assert.Equal(t, "accepted", response.Body.String())
	assert.Zero(t, logs.Len())
}

func TestRecoverPanicsAbortsCommittedResponse(t *testing.T) {
	core, logs := observer.New(zap.ErrorLevel)
	handler := httpserver.RecoverPanics(zap.New(core))(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte("partial"))
		panic("private panic")
	}))
	response := httptest.NewRecorder()

	require.PanicsWithValue(t, http.ErrAbortHandler, func() {
		handler.ServeHTTP(response, httptest.NewRequest(http.MethodGet, "/example", nil))
	})
	assert.Equal(t, http.StatusOK, response.Code)
	assert.Equal(t, "partial", response.Body.String())
	assert.Equal(t, 1, logs.Len())
}

func TestRecoverPanicsAbortsFlushedResponse(t *testing.T) {
	handler := httpserver.RecoverPanics(zap.NewNop())(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		require.NoError(t, http.NewResponseController(w).Flush())
		panic("private panic")
	}))
	response := httptest.NewRecorder()

	require.PanicsWithValue(t, http.ErrAbortHandler, func() {
		handler.ServeHTTP(response, httptest.NewRequest(http.MethodGet, "/example", nil))
	})
	assert.True(t, response.Flushed)
	assert.Empty(t, response.Body.String())
}

func TestRecoverPanicsPreservesIntentionalAbort(t *testing.T) {
	core, logs := observer.New(zap.ErrorLevel)
	handler := httpserver.RecoverPanics(zap.New(core))(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {
		panic(http.ErrAbortHandler)
	}))
	response := httptest.NewRecorder()

	require.PanicsWithValue(t, http.ErrAbortHandler, func() {
		handler.ServeHTTP(response, httptest.NewRequest(http.MethodGet, "/example", nil))
	})
	assert.Empty(t, response.Body.String())
	assert.Zero(t, logs.Len())
}
