package main

import (
	"bytes"
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestRunWithValidFlags(t *testing.T) {
	var stdout, stderr bytes.Buffer

	code := run([]string{"-a", ":8081", "-d", "postgres://db/gophermart", "-r", "http://accrual:8080"}, &stdout, &stderr)

	assert.Zero(t, code)
	assert.Equal(t, "Hello, Gophermart!\n", stdout.String())
	assert.Empty(t, stderr.String())
}

func TestRunWithUnknownFlag(t *testing.T) {
	var stdout, stderr bytes.Buffer

	code := run([]string{"-unknown"}, &stdout, &stderr)

	assert.Equal(t, 2, code)
	assert.Empty(t, stdout.String())
	assert.Contains(t, stderr.String(), "flag provided but not defined: -unknown")
}

func TestRunHelp(t *testing.T) {
	t.Setenv("DATABASE_URI", "postgres://user:example-password@db/gophermart")
	var stdout, stderr bytes.Buffer

	code := run([]string{"-h"}, &stdout, &stderr)

	assert.Zero(t, code)
	assert.Empty(t, stderr.String())
	assert.Contains(t, stdout.String(), "Usage of gophermart:")
	assert.Contains(t, stdout.String(), "-a string")
	assert.Contains(t, stdout.String(), "-d string")
	assert.Contains(t, stdout.String(), "-r string")
	assert.NotContains(t, stdout.String(), "example-password")
}
