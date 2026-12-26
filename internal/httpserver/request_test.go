package httpserver_test

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"testing/iotest"

	"github.com/stretchr/testify/require"

	"github.com/nikitavaulin/gophermart/internal/httpserver"
)

func TestIsTextPlainContentType(t *testing.T) {
	for _, tt := range []struct {
		contentType string
		valid       bool
	}{
		{"text/plain", true},
		{"text/plain; charset=utf-8", true},
		{"TEXT/PLAIN", true},
		{"application/json", false},
		{"text/plain; charset", false},
		{"", false},
	} {
		t.Run(tt.contentType, func(t *testing.T) {
			require.Equal(t, tt.valid, httpserver.IsTextPlainContentType(tt.contentType))
		})
	}
}

func TestParseRequestBodyText(t *testing.T) {
	const body = " 00012345678903\n"
	request := httptest.NewRequest(http.MethodPost, "/", strings.NewReader(body))

	text, err := httpserver.ParseRequestBodyText(httptest.NewRecorder(), request, int64(len(body)))

	require.NoError(t, err)
	require.Equal(t, body, text)
}

func TestParseRequestBodyTextRejectsEmptyBody(t *testing.T) {
	request := httptest.NewRequest(http.MethodPost, "/", nil)

	_, err := httpserver.ParseRequestBodyText(httptest.NewRecorder(), request, 1024)

	require.Error(t, err)
}

func TestParseRequestBodyTextReportsReadError(t *testing.T) {
	readErr := errors.New("read failed")
	request := httptest.NewRequest(http.MethodPost, "/", iotest.ErrReader(readErr))

	_, err := httpserver.ParseRequestBodyText(httptest.NewRecorder(), request, 1024)

	require.ErrorIs(t, err, readErr)
}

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

func TestParseRequestBodyJSONRejectsTrailingData(t *testing.T) {
	for _, tt := range []struct {
		name string
		tail string
	}{
		{"second object", ` {}`},
		{"second scalar", ` null`},
		{"invalid suffix", " garbage"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			request := httptest.NewRequest(http.MethodPost, "/", strings.NewReader(`{"name":"gopher"}`+tt.tail))
			var payload struct {
				Name string `json:"name"`
			}

			err := httpserver.ParseRequestBodyJSON(httptest.NewRecorder(), request, 1024, &payload)

			require.Error(t, err)
		})
	}
}

func TestParseRequestBodyJSONIncludesTrailingWhitespaceInLimit(t *testing.T) {
	const maxBytes = 16
	body := `"gopher"` + strings.Repeat(" ", maxBytes)
	request := httptest.NewRequest(http.MethodPost, "/", strings.NewReader(body))
	var payload string

	err := httpserver.ParseRequestBodyJSON(httptest.NewRecorder(), request, maxBytes, &payload)

	var limitErr *http.MaxBytesError
	require.ErrorAs(t, err, &limitErr)
	require.EqualValues(t, maxBytes, limitErr.Limit)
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
