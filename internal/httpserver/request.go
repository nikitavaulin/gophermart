package httpserver

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"mime"
	"net/http"
)

// MaxRequestBodyBytes is the maximum size of a supported API request body.
const MaxRequestBodyBytes = 1 << 20

// IsJSONContentType reports whether contentType is application/json with optional parameters.
func IsJSONContentType(contentType string) bool {
	return isContentType(contentType, "application/json")
}

// IsTextPlainContentType reports whether contentType is text/plain with optional parameters.
func IsTextPlainContentType(contentType string) bool {
	return isContentType(contentType, "text/plain")
}

func isContentType(contentType, expected string) bool {
	mediaType, _, err := mime.ParseMediaType(contentType)
	return err == nil && mediaType == expected
}

// ParseRequestBodyJSON decodes exactly one JSON value into dst, a non-nil pointer.
// It limits reads from the request body to maxBytes.
func ParseRequestBodyJSON(w http.ResponseWriter, r *http.Request, maxBytes int64, dst any) error {
	decoder := json.NewDecoder(http.MaxBytesReader(w, r.Body, maxBytes))
	if err := decoder.Decode(dst); err != nil {
		return fmt.Errorf("decode JSON body: %w", err)
	}
	_, err := decoder.Token()
	switch err {
	case io.EOF:
		return nil
	case nil:
		return errors.New("unexpected data after JSON value")
	default:
		return fmt.Errorf("check end of JSON body: %w", err)
	}
}

// ParseRequestBodyText reads a non-empty request body of at most maxBytes as text.
func ParseRequestBodyText(w http.ResponseWriter, r *http.Request, maxBytes int64) (string, error) {
	body, err := io.ReadAll(http.MaxBytesReader(w, r.Body, maxBytes))
	if err != nil {
		return "", fmt.Errorf("read text body: %w", err)
	}
	if len(body) == 0 {
		return "", errors.New("empty request body")
	}
	return string(body), nil
}
