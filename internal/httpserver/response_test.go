package httpserver_test

import (
	"io"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/zap"
	"go.uber.org/zap/zaptest/observer"

	"github.com/nikitavaulin/gophermart/internal/httpserver"
)

func TestWriteJSON(t *testing.T) {
	response := httptest.NewRecorder()
	httpserver.WriteJSON(response, zap.NewNop(), "test response", map[string]string{"name": "gopher"})

	assert.Equal(t, http.StatusOK, response.Code)
	assert.Equal(t, "application/json", response.Header().Get("Content-Type"))
	assert.JSONEq(t, `{"name":"gopher"}`, response.Body.String())
}

func TestWriteJSONHandlesEncodingError(t *testing.T) {
	core, logs := observer.New(zap.ErrorLevel)
	response := httptest.NewRecorder()
	httpserver.WriteJSON(response, zap.New(core), "test response", make(chan int))

	assert.Equal(t, http.StatusInternalServerError, response.Code)
	assert.Equal(t, "Internal Server Error\n", response.Body.String())
	require.Equal(t, 1, logs.Len())
	assert.Equal(t, "encode test response", logs.All()[0].Message)
}

func TestWriteJSONLogsWriteError(t *testing.T) {
	core, logs := observer.New(zap.ErrorLevel)
	response := &failingResponseWriter{ResponseRecorder: httptest.NewRecorder()}
	httpserver.WriteJSON(response, zap.New(core), "test response", map[string]string{"name": "gopher"})

	assert.Equal(t, http.StatusOK, response.Code)
	assert.Equal(t, "{", response.Body.String())
	require.Equal(t, 1, logs.Len())
	entry := logs.All()[0]
	assert.Equal(t, "write test response", entry.Message)
	assert.Equal(t, io.ErrClosedPipe.Error(), entry.ContextMap()["error"])
}

type failingResponseWriter struct {
	*httptest.ResponseRecorder
}

func (w *failingResponseWriter) Write(body []byte) (int, error) {
	n, _ := w.ResponseRecorder.Write(body[:1])
	return n, io.ErrClosedPipe
}
