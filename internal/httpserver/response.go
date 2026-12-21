package httpserver

import (
	"encoding/json"
	"net/http"

	"go.uber.org/zap"
)

// InternalError logs an operation failure and writes a generic HTTP 500 response.
func InternalError(w http.ResponseWriter, log *zap.Logger, operation string, err error) {
	log.Error(operation, zap.Error(err))
	http.Error(w, http.StatusText(http.StatusInternalServerError), http.StatusInternalServerError)
}

// WriteJSON writes a JSON response and logs encoding or write failures.
func WriteJSON(w http.ResponseWriter, log *zap.Logger, operation string, value any) {
	body, err := json.Marshal(value)
	if err != nil {
		InternalError(w, log, "encode "+operation, err)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	if _, err := w.Write(body); err != nil {
		log.Error("write "+operation, zap.Error(err))
	}
}
