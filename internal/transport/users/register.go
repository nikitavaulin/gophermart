package users_transport_http

import (
	"errors"
	"net/http"
	"time"

	"github.com/nikitavaulin/gophermart/internal/apperrors"
	"github.com/nikitavaulin/gophermart/internal/auth"
	"github.com/nikitavaulin/gophermart/internal/httpserver"
)

const maxRegistrationBody = 1 << 20

type credentials struct {
	Login    string `json:"login"`
	Password string `json:"password"`
}

// Register creates a user and returns an authentication cookie.
func (h *UsersTransportHTTP) Register(w http.ResponseWriter, r *http.Request) {
	if !httpserver.IsJSONContentType(r.Header.Get("Content-Type")) {
		http.Error(w, "expected application/json", http.StatusBadRequest)
		return
	}

	var creds credentials
	if err := httpserver.ParseRequestBodyJSON(w, r, maxRegistrationBody, &creds); err != nil {
		http.Error(w, "invalid JSON body", http.StatusBadRequest)
		return
	}

	token, err := h.users.Register(r.Context(), creds.Login, creds.Password)
	switch {
	case errors.Is(err, apperrors.ErrInvalidCredentials):
		http.Error(w, "invalid login or password", http.StatusBadRequest)
		return
	case errors.Is(err, apperrors.ErrLoginTaken):
		http.Error(w, "login already taken", http.StatusConflict)
		return
	case err != nil:
		httpserver.InternalError(w, h.log, "register user", err)
		return
	}

	http.SetCookie(w, &http.Cookie{
		Name:     "session",
		Value:    token,
		Path:     "/api/user",
		HttpOnly: true,
		Secure:   h.secureCookie,
		SameSite: http.SameSiteStrictMode,
		MaxAge:   int(auth.TokenLifetime / time.Second),
	})
	w.WriteHeader(http.StatusOK)
}
