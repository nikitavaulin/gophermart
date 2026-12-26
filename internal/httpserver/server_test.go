package httpserver

import (
	"context"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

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

func TestServerTimesOutReadingRequestBody(t *testing.T) {
	server := NewServer("127.0.0.1:0")
	assert.Equal(t, 10*time.Second, server.httpServer.ReadTimeout)
	server.httpServer.ReadTimeout /= 20

	readErrors := make(chan error, 1)
	handler := http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) {
		_, err := io.ReadAll(r.Body)
		readErrors <- err
	})
	server.RegisterRouter(handler)
	testServer := httptest.NewUnstartedServer(handler)
	testServer.Config = server.httpServer
	testServer.Start()
	defer testServer.Close()

	ctx, cancel := context.WithTimeout(t.Context(), 3*time.Second)
	defer cancel()
	conn, err := (&net.Dialer{}).DialContext(ctx, "tcp", testServer.Listener.Addr().String())
	require.NoError(t, err)
	defer conn.Close()
	_, err = io.WriteString(conn, "POST / HTTP/1.1\r\nHost: localhost\r\nContent-Length: 2\r\n\r\n1")
	require.NoError(t, err)

	select {
	case err := <-readErrors:
		var timeout net.Error
		require.ErrorAs(t, err, &timeout)
		assert.True(t, timeout.Timeout())
	case <-ctx.Done():
		t.Fatal("reading an incomplete request body did not time out")
	}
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

func TestServerServesOnAlreadyOpenListener(t *testing.T) {
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	require.NoError(t, err)
	defer listener.Close()

	addr := listener.Addr().String()
	server := NewServer(addr)
	server.RegisterRouter(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusNoContent)
	}))

	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	done := make(chan error, 1)
	go func() {
		done <- server.Serve(ctx, listener)
	}()

	client := &http.Client{Timeout: 2 * time.Second}
	defer client.CloseIdleConnections()
	response, err := client.Get("http://" + addr)
	require.NoError(t, err)
	require.NoError(t, response.Body.Close())
	assert.Equal(t, http.StatusNoContent, response.StatusCode)

	cancel()
	select {
	case err := <-done:
		require.NoError(t, err)
	case <-time.After(5 * time.Second):
		t.Fatal("server did not stop after cancellation")
	}
	require.ErrorIs(t, listener.Close(), net.ErrClosed)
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
