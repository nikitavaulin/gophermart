package httpapi

import (
	"context"
	"net"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestServerUsesRouter(t *testing.T) {
	router := NewRouter()
	router.RegisterRoutes([]Route{{
		Method: http.MethodGet,
		Path:   "/example",
		Handler: http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			w.WriteHeader(http.StatusNoContent)
		}),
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
