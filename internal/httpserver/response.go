package httpserver

import (
	"net/http"

	"go.uber.org/zap"
)

// InternalError logs an operation failure and writes a generic HTTP 500 response.
func InternalError(w http.ResponseWriter, log *zap.Logger, operation string, err error) {
	log.Error(operation, zap.Error(err))
	http.Error(w, http.StatusText(http.StatusInternalServerError), http.StatusInternalServerError)
}
