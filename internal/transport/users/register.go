package users_transport_http

import (
	"errors"
	"net/http"

	"github.com/nikitavaulin/gophermart/internal/apperrors"
	"github.com/nikitavaulin/gophermart/internal/httpserver"
)

// Register creates a user and returns an authentication cookie.
func (h *UsersTransportHTTP) Register(w http.ResponseWriter, r *http.Request) {
	creds, ok := readCredentials(w, r)
	if !ok {
		return
	}

	token, err := h.usersService.Register(r.Context(), creds.Login, creds.Password)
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

	h.writeSession(w, token)
}
