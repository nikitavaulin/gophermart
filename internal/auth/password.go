package auth

import (
	"fmt"

	"golang.org/x/crypto/bcrypt"
)

// MaxPasswordBytes is the largest password bcrypt accepts.
const MaxPasswordBytes = 72

// HashPassword hashes a password with bcrypt for storage.
func HashPassword(password string) (string, error) {
	hash, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.DefaultCost)
	if err != nil {
		return "", fmt.Errorf("hash password with bcrypt: %w", err)
	}
	return string(hash), nil
}
