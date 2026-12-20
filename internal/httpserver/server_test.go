package httpserver

import (
	"context"
	"net"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/zap"
	"go.uber.org/zap/zaptest/observer"
)

func TestServerUsesRouter(t *testing.T) {
	router := NewRouter()
	router.RegisterRoutes([]Route{{
		Method: http.MethodGet,
		Path:   "/example",
		Handler: func(w http.ResponseWriter, _ *http.Request) {
			w.WriteHeader(http.StatusNoContent)
		},
	}})

	server := NewServer("127.0.0.1:8081")
	server.RegisterRouter(router)

	assert.Equal(t, "127.0.0.1:8081", server.httpServer.Addr)
	require.Same(t, router, server.httpServer.Handler)

	response := httptest.NewRecorder()
	server.httpServer.Handler.ServeHTTP(response, httptest.NewRequest(http.MethodGet, "/example", nil))
	assert.Equal(t, http.StatusNoContent, response.Code)
}

func TestServerReturnsNotFoundBeforeRouterRegistration(t *testing.T) {
	server := NewServer("127.0.0.1:8081")
	response := httptest.NewRecorder()

	server.httpServer.Handler.ServeHTTP(response, httptest.NewRequest(http.MethodGet, "/example", nil))

	assert.Equal(t, http.StatusNotFound, response.Code)
}

func TestServerAppliesMiddlewareInOrder(t *testing.T) {
	core, logs := observer.New(zap.InfoLevel)
	log := zap.New(core)
	router := NewRouter(Route{
		Method: http.MethodGet,
		Path:   "/example",
		Handler: func(http.ResponseWriter, *http.Request) {
			panic("test panic")
		},
	})
	server := NewServer("127.0.0.1:8081")
	server.RegisterRouter(router, LogRequests(log), RecoverPanics(log))
	response := httptest.NewRecorder()

	server.httpServer.Handler.ServeHTTP(response, httptest.NewRequest(http.MethodGet, "/example", nil))

	assert.Equal(t, http.StatusInternalServerError, response.Code)
	require.Equal(t, 3, logs.Len())
	entries := logs.All()
	assert.Equal(t, "HTTP request received", entries[0].Message)
	assert.Equal(t, zap.ErrorLevel, entries[1].Level)
	assert.Equal(t, "HTTP response completed", entries[2].Message)
	assert.EqualValues(t, http.StatusInternalServerError, entries[2].ContextMap()["status"])
}

func TestServerRunReturnsListenError(t *testing.T) {
	server := NewServer("127.0.0.1")

	err := server.Run(t.Context())

	var addrErr *net.AddrError
	require.ErrorAs(t, err, &addrErr)
}

func TestServerRunAfterShutdown(t *testing.T) {
	server := NewServer("127.0.0.1:0")
	require.NoError(t, server.httpServer.Shutdown(t.Context()))

	require.NoError(t, server.Run(t.Context()))
}

func TestServerRunDoesNotListenAfterCancellation(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	cancel()

	server := NewServer("127.0.0.1")

	require.NoError(t, server.Run(ctx))
}
