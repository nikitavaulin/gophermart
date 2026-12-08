package main

import (
	"bytes"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestRunWithInvalidDatabaseURI(t *testing.T) {
	t.Setenv("JWT_SECRET", strings.Repeat("s", 32))
	t.Setenv("DATABASE_URI", "postgres://db/gophermart")
	var stdout, stderr bytes.Buffer

	code := run(t.Context(), []string{"-d", "postgres://db:invalid/gophermart"}, &stdout, &stderr)

	assert.Equal(t, 1, code)
	assert.Empty(t, stdout.String())
	assert.NotEmpty(t, stderr.String())
}

func TestRunWithUnavailableDatabase(t *testing.T) {
	t.Setenv("JWT_SECRET", strings.Repeat("s", 32))
	t.Setenv("DATABASE_URI", "postgres://user@127.0.0.1:1/gophermart?sslmode=disable&connect_timeout=1")
	var stdout, stderr bytes.Buffer

	code := run(t.Context(), nil, &stdout, &stderr)

	assert.Equal(t, 1, code)
	assert.Empty(t, stdout.String())
	assert.NotEmpty(t, stderr.String())
}

func TestRunWithUnknownFlag(t *testing.T) {
	var stdout, stderr bytes.Buffer

	code := run(t.Context(), []string{"-unknown"}, &stdout, &stderr)

	assert.Equal(t, 2, code)
	assert.Empty(t, stdout.String())
	assert.NotEmpty(t, stderr.String())
}

func TestRunHelp(t *testing.T) {
	t.Setenv("DATABASE_URI", "postgres://user:example-password@db/gophermart")
	t.Setenv("JWT_SECRET", "example-jwt-secret")
	var stdout, stderr bytes.Buffer

	code := run(t.Context(), []string{"-h"}, &stdout, &stderr)

	assert.Zero(t, code)
	assert.Empty(t, stderr.String())
	assert.Contains(t, stdout.String(), "Usage of gophermart:")
	assert.Contains(t, stdout.String(), "-a string")
	assert.Contains(t, stdout.String(), "-d string")
	assert.Contains(t, stdout.String(), "-r string")
	assert.NotContains(t, stdout.String(), "example-password")
	assert.NotContains(t, stdout.String(), "example-jwt-secret")
}

func TestRunRequiresJWTSecret(t *testing.T) {
	t.Setenv("JWT_SECRET", "")
	var stdout, stderr bytes.Buffer

	code := run(t.Context(), nil, &stdout, &stderr)

	assert.Equal(t, 2, code)
	assert.Contains(t, stderr.String(), "JWT_SECRET")
}
