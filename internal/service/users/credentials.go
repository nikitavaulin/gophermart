package users_service

import (
	"strings"

	"github.com/nikitavaulin/gophermart/internal/auth"
)

func validCredentials(login, password string) bool {
	return strings.TrimSpace(login) != "" && !strings.ContainsRune(login, 0) &&
		password != "" && len(password) <= auth.MaxPasswordBytes
}
