package httpserver

import (
	"encoding/json"
	"fmt"
	"mime"
	"net/http"
)

// IsJSONContentType reports whether contentType is application/json with optional parameters.
func IsJSONContentType(contentType string) bool {
	mediaType, _, err := mime.ParseMediaType(contentType)
	return err == nil && mediaType == "application/json"
}

// ParseRequestBodyJSON decodes the first JSON value into dst, a non-nil pointer.
// It limits reads from the request body to maxBytes.
func ParseRequestBodyJSON(w http.ResponseWriter, r *http.Request, maxBytes int64, dst any) error {
	decoder := json.NewDecoder(http.MaxBytesReader(w, r.Body, maxBytes))
	if err := decoder.Decode(dst); err != nil {
		return fmt.Errorf("decode JSON body: %w", err)
	}
	return nil
}
