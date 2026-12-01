package httpapi_test

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/nikitavaulin/gophermart/internal/httpapi"
)

func TestRouterReturnsNotFound(t *testing.T) {
	router := httpapi.NewRouter()
	response := httptest.NewRecorder()

	router.ServeHTTP(response, httptest.NewRequest(http.MethodGet, "/unknown", nil))

	assert.Equal(t, http.StatusNotFound, response.Code)
}

func TestRouterRoutesByMethod(t *testing.T) {
	router := httpapi.NewRouter()
	router.RegisterRoutes([]httpapi.Route{
		{
			Method: http.MethodGet,
			Path:   "/orders",
			Handler: http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
				w.WriteHeader(http.StatusNoContent)
			}),
		},
		{
			Method: http.MethodPost,
			Path:   "/orders",
			Handler: http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
				w.WriteHeader(http.StatusAccepted)
			}),
		},
	})

	tests := []struct {
		method string
		status int
		allow  string
	}{
		{method: http.MethodGet, status: http.StatusNoContent},
		{method: http.MethodPost, status: http.StatusAccepted},
		{method: http.MethodDelete, status: http.StatusMethodNotAllowed, allow: "GET, HEAD, POST"},
	}

	for _, tt := range tests {
		t.Run(tt.method, func(t *testing.T) {
			response := httptest.NewRecorder()
			router.ServeHTTP(response, httptest.NewRequest(tt.method, "/orders", nil))

			assert.Equal(t, tt.status, response.Code)
			assert.Equal(t, tt.allow, response.Header().Get("Allow"))
		})
	}
}
