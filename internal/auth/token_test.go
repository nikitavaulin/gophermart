package auth_test

import (
	"encoding/json"
	"math"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/golang-jwt/jwt/v5"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nikitavaulin/gophermart/internal/auth"
)

const testSigningKey = "test-signing-key-with-32-bytes-minimum"

func TestNewJWTManagerRejectsShortSigningKey(t *testing.T) {
	manager, err := auth.NewJWTManager(strings.Repeat("x", 31))
	require.Error(t, err)
	require.Nil(t, manager)
}

func TestIssueSignsJWTWithExpectedClaims(t *testing.T) {
	const userID int64 = math.MaxInt64
	manager, err := auth.NewJWTManager(testSigningKey)
	require.NoError(t, err)

	beforeIssue := time.Now()
	token, err := manager.Issue(userID)
	require.NoError(t, err)
	afterIssue := time.Now()

	parsed, err := jwt.Parse(token, func(*jwt.Token) (any, error) {
		return []byte(testSigningKey), nil
	}, jwt.WithValidMethods([]string{"HS256"}), jwt.WithJSONNumber())
	require.NoError(t, err)
	tokenClaims := parsed.Claims.(jwt.MapClaims)
	assert.Equal(t, json.Number(strconv.FormatInt(userID, 10)), tokenClaims["user_id"])
	assert.Equal(t, "gophermart", tokenClaims["iss"])
	expiration, err := tokenClaims.GetExpirationTime()
	require.NoError(t, err)
	require.NotNil(t, expiration)
	assert.WithinRange(t, expiration.Time,
		beforeIssue.Add(time.Hour).Truncate(time.Second),
		afterIssue.Add(time.Hour).Truncate(time.Second),
	)

	gotUserID, err := manager.UserID(token)
	require.NoError(t, err)
	assert.Equal(t, userID, gotUserID)
}

func TestUserIDRejectsInvalidSignatures(t *testing.T) {
	manager, err := auth.NewJWTManager(testSigningKey)
	require.NoError(t, err)

	tests := []struct {
		name       string
		method     jwt.SigningMethod
		signingKey string
	}{
		{
			name:       "unsupported signing algorithm",
			method:     jwt.SigningMethodHS512,
			signingKey: testSigningKey,
		},
		{
			name:       "signed with a different key",
			method:     jwt.SigningMethodHS256,
			signingKey: strings.Repeat("y", 32),
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			token := signTestJWT(t, tt.method, tt.signingKey, validTestClaims())

			_, err := manager.UserID(token)
			require.ErrorIs(t, err, jwt.ErrTokenSignatureInvalid)
		})
	}
}

func TestUserIDRejectsInvalidRegisteredClaims(t *testing.T) {
	manager, err := auth.NewJWTManager(testSigningKey)
	require.NoError(t, err)

	tests := []struct {
		name         string
		changeClaims func(jwt.MapClaims)
		wantErr      error
	}{
		{
			name: "expired token",
			changeClaims: func(claims jwt.MapClaims) {
				claims["exp"] = time.Now().Add(-time.Hour).Unix()
			},
			wantErr: jwt.ErrTokenExpired,
		},
		{
			name: "missing expiration",
			changeClaims: func(claims jwt.MapClaims) {
				delete(claims, "exp")
			},
			wantErr: jwt.ErrTokenRequiredClaimMissing,
		},
		{
			name: "unexpected issuer",
			changeClaims: func(claims jwt.MapClaims) {
				claims["iss"] = "other"
			},
			wantErr: jwt.ErrTokenInvalidIssuer,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			tokenClaims := validTestClaims()
			tt.changeClaims(tokenClaims)
			token := signTestJWT(t, jwt.SigningMethodHS256, testSigningKey, tokenClaims)

			_, err := manager.UserID(token)
			require.ErrorIs(t, err, tt.wantErr)
		})
	}
}

func TestUserIDRejectsMissingUserID(t *testing.T) {
	manager, err := auth.NewJWTManager(testSigningKey)
	require.NoError(t, err)
	tokenClaims := validTestClaims()
	delete(tokenClaims, "user_id")
	token := signTestJWT(t, jwt.SigningMethodHS256, testSigningKey, tokenClaims)

	userID, err := manager.UserID(token)
	require.Error(t, err)
	require.Zero(t, userID)
}

func validTestClaims() jwt.MapClaims {
	return jwt.MapClaims{
		"user_id": 42,
		"exp":     time.Now().Add(time.Hour).Unix(),
		"iss":     "gophermart",
	}
}

func signTestJWT(t *testing.T, method jwt.SigningMethod, key string, tokenClaims jwt.MapClaims) string {
	t.Helper()
	token, err := jwt.NewWithClaims(method, tokenClaims).SignedString([]byte(key))
	require.NoError(t, err)
	return token
}
