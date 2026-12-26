// Package auth handles credentials and JWTs for Gophermart.
package auth

import (
	"errors"
	"fmt"
	"time"

	"github.com/golang-jwt/jwt/v5"
)

const issuer = "gophermart"

// TokenLifetime is the validity period of a newly issued JWT.
const TokenLifetime = time.Hour

type claims struct {
	jwt.RegisteredClaims
	UserID int64 `json:"user_id"`
}

// JWTManager issues and verifies JWTs signed with HS256.
type JWTManager struct {
	key []byte
}

// NewJWTManager configures JWT signing with a secret of at least 32 bytes.
func NewJWTManager(secret string) (*JWTManager, error) {
	if len(secret) < 32 {
		return nil, errors.New("JWT_SECRET must contain at least 32 bytes")
	}
	return &JWTManager{key: []byte(secret)}, nil
}

// Issue creates a signed JWT for userID.
func (m *JWTManager) Issue(userID int64) (string, error) {
	token := jwt.NewWithClaims(jwt.SigningMethodHS256, claims{
		UserID: userID,
		RegisteredClaims: jwt.RegisteredClaims{
			Issuer:    issuer,
			ExpiresAt: jwt.NewNumericDate(time.Now().Add(TokenLifetime)),
		},
	})
	signed, err := token.SignedString(m.key)
	if err != nil {
		return "", fmt.Errorf("sign JWT: %w", err)
	}
	return signed, nil
}

// UserID returns the user ID from a verified, unexpired JWT.
func (m *JWTManager) UserID(raw string) (int64, error) {
	tokenClaims, err := m.parseClaims(raw)
	if err != nil {
		return 0, err
	}
	return tokenClaims.UserID, nil
}

func (m *JWTManager) parseClaims(raw string) (*claims, error) {
	tokenClaims := new(claims)
	_, err := jwt.ParseWithClaims(
		raw, tokenClaims,
		func(*jwt.Token) (any, error) {
			return m.key, nil
		},
		jwt.WithValidMethods([]string{jwt.SigningMethodHS256.Alg()}),
		jwt.WithIssuer(issuer),
		jwt.WithExpirationRequired(),
	)
	if err != nil {
		return nil, fmt.Errorf("verify JWT: %w", err)
	}
	if tokenClaims.UserID <= 0 {
		return nil, errors.New("verify JWT: invalid user_id")
	}
	return tokenClaims, nil
}
