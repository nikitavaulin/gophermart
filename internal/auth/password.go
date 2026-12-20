package auth

import (
	"errors"
	"fmt"

	"golang.org/x/crypto/bcrypt"

	"github.com/nikitavaulin/gophermart/internal/apperrors"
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

// VerifyPassword checks a password against its stored hash.
// It returns apperrors.ErrAuthenticationFailed when the password does not match.
func VerifyPassword(hash, password string) error {
	err := bcrypt.CompareHashAndPassword([]byte(hash), []byte(password))
	if errors.Is(err, bcrypt.ErrMismatchedHashAndPassword) {
		return apperrors.ErrAuthenticationFailed
	}
	if err != nil {
		return fmt.Errorf("compare password with bcrypt: %w", err)
	}
	return nil
}
