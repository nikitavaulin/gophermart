package httpserver

import (
	"net/http"
	"runtime/debug"

	"go.uber.org/zap"
)

// RecoverPanics logs unexpected panics and returns an HTTP 500 when possible.
func RecoverPanics(log *zap.Logger) Middleware {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			response := &responseWriter{ResponseWriter: w}
			defer func() {
				recovered := recover()
				if recovered == nil {
					return
				}
				if recovered == http.ErrAbortHandler {
					panic(recovered)
				}

				log.Error("HTTP handler panicked",
					zap.String("method", r.Method),
					zap.String("path", r.URL.Path),
					zap.Any("panic", recovered),
					zap.ByteString("stack", debug.Stack()),
				)
				if response.status != 0 {
					// A committed response cannot be replaced with an HTTP error.
					panic(http.ErrAbortHandler)
				}

				clear(response.Header())
				http.Error(response, http.StatusText(http.StatusInternalServerError), http.StatusInternalServerError)
			}()

			next.ServeHTTP(response, r)
		})
	}
}
