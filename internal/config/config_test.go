package config_test

import (
	"flag"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nikitavaulin/gophermart/internal/config"
)

func TestLoad(t *testing.T) {
	runTests := []struct {
		name        string
		args        []string
		env         map[string]string
		runAddress  string
		databaseURI string
		accrualURL  string
	}{
		{
			name:       "no flags or environment variables",
			runAddress: ":8080",
		},
		{
			name: "environment only",
			env: map[string]string{
				"RUN_ADDRESS":            ":8080",
				"DATABASE_URI":           "postgres://env-db/gophermart",
				"ACCRUAL_SYSTEM_ADDRESS": "http://env-accrual:8080",
			},
			runAddress:  ":8080",
			databaseURI: "postgres://env-db/gophermart",
			accrualURL:  "http://env-accrual:8080",
		},
		{
			name:        "flags only",
			args:        []string{"-a", ":8081", "-d", "postgres://flag-db/gophermart", "-r", "http://flag-accrual:8081"},
			runAddress:  ":8081",
			databaseURI: "postgres://flag-db/gophermart",
			accrualURL:  "http://flag-accrual:8081",
		},
		{
			name: "flags override environment",
			args: []string{"-a", ":8081", "-d", "postgres://flag-db/gophermart", "-r", "http://flag-accrual:8081"},
			env: map[string]string{
				"RUN_ADDRESS":            ":8080",
				"DATABASE_URI":           "postgres://env-db/gophermart",
				"ACCRUAL_SYSTEM_ADDRESS": "http://env-accrual:8080",
			},
			runAddress:  ":8081",
			databaseURI: "postgres://flag-db/gophermart",
			accrualURL:  "http://flag-accrual:8081",
		},
		{
			name: "sources can be mixed",
			args: []string{"-d", "postgres://flag-db/gophermart"},
			env: map[string]string{
				"RUN_ADDRESS":            ":8080",
				"DATABASE_URI":           "postgres://env-db/gophermart",
				"ACCRUAL_SYSTEM_ADDRESS": "http://env-accrual:8080",
			},
			runAddress:  ":8080",
			databaseURI: "postgres://flag-db/gophermart",
			accrualURL:  "http://env-accrual:8080",
		},
		{
			name: "explicit empty flag overrides environment",
			args: []string{"-d="},
			env: map[string]string{
				"DATABASE_URI": "postgres://env-db/gophermart",
			},
			runAddress: ":8080",
		},
	}

	for _, tt := range runTests {
		t.Run(tt.name, func(t *testing.T) {
			lookupEnv := func(key string) (string, bool) {
				value, ok := tt.env[key]
				return value, ok
			}

			got, err := config.Load(tt.args, lookupEnv)
			require.NoError(t, err)
			assert.Equal(t, tt.runAddress, got.RunAddress, "RunAddress")
			assert.Equal(t, tt.databaseURI, got.DatabaseURI, "DatabaseURI")
			assert.Equal(t, tt.accrualURL, got.AccrualSystemAddress, "AccrualSystemAddress")
		})
	}
}

func TestLoadRejectsInvalidArguments(t *testing.T) {
	tests := []struct {
		name string
		args []string
	}{
		{
			name: "unknown flag",
			args: []string{"-unknown"},
		},
		{
			name: "missing flag value",
			args: []string{"-a"},
		},
		{
			name: "positional argument",
			args: []string{"unexpected", "-a", ":8081"},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := config.Load(tt.args, noEnv)
			require.ErrorIs(t, err, config.ErrInvalidArguments)
		})
	}
}

func TestLoadHelp(t *testing.T) {
	_, err := config.Load([]string{"-h"}, noEnv)
	require.ErrorIs(t, err, flag.ErrHelp)
}

func TestLoadCookieSettings(t *testing.T) {
	for _, tt := range []struct {
		name   string
		env    map[string]string
		secure bool
	}{
		{name: "secure by default", secure: true},
		{name: "explicit local HTTP", env: map[string]string{
			"COOKIE_SECURE": "false",
			"JWT_SECRET":    "local-secret",
		}},
	} {
		t.Run(tt.name, func(t *testing.T) {
			cfg, err := config.Load(nil, func(key string) (string, bool) {
				value, ok := tt.env[key]
				return value, ok
			})
			require.NoError(t, err)
			assert.Equal(t, tt.secure, cfg.CookieSecure)
			assert.Equal(t, tt.env["JWT_SECRET"], cfg.JWTSecret)
		})
	}

	_, err := config.Load(nil, func(key string) (string, bool) {
		return "invalid", key == "COOKIE_SECURE"
	})
	require.ErrorIs(t, err, config.ErrInvalidArguments)
}

func noEnv(string) (string, bool) {
	return "", false
}
