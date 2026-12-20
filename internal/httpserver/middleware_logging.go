package httpserver

import (
	"net/http"
	"time"

	"go.uber.org/zap"
)

// LogRequests logs incoming requests and their response status, size and duration.
func LogRequests(log *zap.Logger) Middleware {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			start := time.Now()
			requestLog := log.With(zap.String("method", r.Method), zap.String("path", r.URL.Path))
			requestLog.Info("HTTP request received")

			response := &responseWriter{ResponseWriter: w}
			defer func() {
				status := response.status
				if status == 0 {
					status = http.StatusOK
				}

				requestLog.Info("HTTP response completed",
					zap.Int("status", status),
					zap.Int("size", response.size),
					zap.Duration("duration", time.Since(start)),
				)
			}()

			next.ServeHTTP(response, r)
		})
	}
}
