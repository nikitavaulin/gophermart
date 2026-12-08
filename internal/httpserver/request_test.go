package httpserver_test

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/nikitavaulin/gophermart/internal/httpserver"
)

func TestParseRequestBodyJSON(t *testing.T) {
	body := "{\"name\":\"gopher\"}\n"
	request := httptest.NewRequest(http.MethodPost, "/", strings.NewReader(body))
	var payload struct {
		Name string `json:"name"`
	}

	err := httpserver.ParseRequestBodyJSON(httptest.NewRecorder(), request, int64(len(body)), &payload)

	require.NoError(t, err)
	require.Equal(t, "gopher", payload.Name)
}

func TestParseRequestBodyJSONDecodesFirstValue(t *testing.T) {
	request := httptest.NewRequest(http.MethodPost, "/", strings.NewReader(`"first" "second"`))
	var payload string

	err := httpserver.ParseRequestBodyJSON(httptest.NewRecorder(), request, 1024, &payload)

	require.NoError(t, err)
	require.Equal(t, "first", payload)
}

func TestParseRequestBodyJSONRejectsOversizedValue(t *testing.T) {
	const maxBytes = 16
	body := `"` + strings.Repeat("a", maxBytes) + `"`
	request := httptest.NewRequest(http.MethodPost, "/", strings.NewReader(body))
	var payload string

	err := httpserver.ParseRequestBodyJSON(httptest.NewRecorder(), request, maxBytes, &payload)

	var limitErr *http.MaxBytesError
	require.ErrorAs(t, err, &limitErr)
	require.EqualValues(t, maxBytes, limitErr.Limit)
}
