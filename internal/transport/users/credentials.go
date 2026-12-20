package users_transport_http

import (
	"net/http"
	"time"

	"github.com/nikitavaulin/gophermart/internal/auth"
	"github.com/nikitavaulin/gophermart/internal/httpserver"
)

const maxCredentialsBody = 1 << 20

type credentials struct {
	Login    string `json:"login"`
	Password string `json:"password"`
}

func readCredentials(w http.ResponseWriter, r *http.Request) (credentials, bool) {
	if !httpserver.IsJSONContentType(r.Header.Get("Content-Type")) {
		http.Error(w, "expected application/json", http.StatusBadRequest)
		return credentials{}, false
	}

	var creds credentials
	if err := httpserver.ParseRequestBodyJSON(w, r, maxCredentialsBody, &creds); err != nil {
		http.Error(w, "invalid JSON body", http.StatusBadRequest)
		return credentials{}, false
	}
	return creds, true
}

func (h *UsersTransportHTTP) writeSession(w http.ResponseWriter, token string) {
	http.SetCookie(w, &http.Cookie{
		Name:     httpserver.SessionCookieName,
		Value:    token,
		Path:     "/api/user",
		HttpOnly: true,
		Secure:   h.secureCookie,
		SameSite: http.SameSiteStrictMode,
		MaxAge:   int(auth.TokenLifetime / time.Second),
	})
	w.WriteHeader(http.StatusOK)
}
