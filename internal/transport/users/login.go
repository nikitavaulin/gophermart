package users_transport_http

import (
	"errors"
	"net/http"

	"github.com/nikitavaulin/gophermart/internal/apperrors"
	"github.com/nikitavaulin/gophermart/internal/httpserver"
)

// Login authenticates an existing user and returns an authentication cookie.
func (h *UsersTransportHTTP) Login(w http.ResponseWriter, r *http.Request) {
	creds, ok := readCredentials(w, r)
	if !ok {
		return
	}

	token, err := h.usersService.Login(r.Context(), creds.Login, creds.Password)
	switch {
	case errors.Is(err, apperrors.ErrInvalidCredentials):
		http.Error(w, "invalid login or password", http.StatusBadRequest)
		return
	case errors.Is(err, apperrors.ErrAuthenticationFailed):
		http.Error(w, "invalid login or password", http.StatusUnauthorized)
		return
	case err != nil:
		httpserver.InternalError(w, h.log, "login user", err)
		return
	}

	h.writeSession(w, token)
}
