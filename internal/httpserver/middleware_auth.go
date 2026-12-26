package httpserver

import (
	"context"
	"net/http"

	"github.com/nikitavaulin/gophermart/internal/auth"
)

// SessionCookieName is the name of the cookie containing the authentication token.
const SessionCookieName = "session"

type userIDContextKey struct{}

// UserIDFromContext returns the authenticated user ID stored by Authorize.
func UserIDFromContext(ctx context.Context) (int64, bool) {
	id, ok := ctx.Value(userIDContextKey{}).(int64)
	return id, ok
}

// Authorize verifies the session cookie and passes the user ID to the next handler.
func Authorize(jwtManager *auth.JWTManager) Middleware {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			cookie, err := r.Cookie(SessionCookieName)
			if err != nil {
				http.Error(w, http.StatusText(http.StatusUnauthorized), http.StatusUnauthorized)
				return
			}

			id, err := jwtManager.UserID(cookie.Value)
			if err != nil {
				http.Error(w, http.StatusText(http.StatusUnauthorized), http.StatusUnauthorized)
				return
			}

			ctx := context.WithValue(r.Context(), userIDContextKey{}, id)
			next.ServeHTTP(w, r.WithContext(ctx))
		})
	}
}
