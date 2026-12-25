package config_test

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/nikitavaulin/gophermart/internal/config"
)

func TestLoadWithEnvFile(t *testing.T) {
	path := writeEnvFile(t, "\ufeff# Local configuration\n\nJWT_SECRET='local-secret==' # signing key\nCOOKIE_SECURE=false\nRUN_ADDRESS=:8081\n")

	cfg, err := config.LoadWithEnvFile(nil, path, noEnv)

	require.NoError(t, err)
	require.Equal(t, "local-secret==", cfg.JWTSecret)
	require.False(t, cfg.CookieSecure)
	require.Equal(t, ":8081", cfg.RunAddress)
}

func TestLoadWithEnvFilePrefersFlagsAndEnvironment(t *testing.T) {
	path := writeEnvFile(t, "JWT_SECRET=file-secret\nRUN_ADDRESS=:8081\nCOOKIE_SECURE=false\n")
	env := map[string]string{
		"JWT_SECRET":    "",
		"RUN_ADDRESS":   ":8082",
		"COOKIE_SECURE": "true",
	}
	lookupEnv := func(key string) (string, bool) {
		value, ok := env[key]
		return value, ok
	}

	cfg, err := config.LoadWithEnvFile([]string{"-a", ":8083"}, path, lookupEnv)

	require.NoError(t, err)
	require.GreaterOrEqual(t, len(cfg.JWTSecret), 32)
	require.NotEqual(t, "file-secret", cfg.JWTSecret)
	require.True(t, cfg.CookieSecure)
	require.Equal(t, ":8083", cfg.RunAddress)
}

func TestLoadWithEnvFileAllowsMissingFile(t *testing.T) {
	path := filepath.Join(t.TempDir(), ".env")

	cfg, err := config.LoadWithEnvFile(nil, path, noEnv)

	require.NoError(t, err)
	require.False(t, cfg.CookieSecure)
	require.Equal(t, ":8080", cfg.RunAddress)
}

func TestLoadWithEnvFileRejectsMalformedLine(t *testing.T) {
	path := writeEnvFile(t, "# Comment\nJWT_SECRET='private-value-without-closing-quote\n")

	_, err := config.LoadWithEnvFile(nil, path, noEnv)

	require.Error(t, err)
	require.NotContains(t, err.Error(), "private-value-without-closing-quote")
}

func writeEnvFile(t *testing.T, content string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), ".env")
	require.NoError(t, os.WriteFile(path, []byte(content), 0o600))
	return path
}
