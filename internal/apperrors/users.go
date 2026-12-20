// Package apperrors defines errors shared across application layers.
package apperrors

import "errors"

var (
	// ErrInvalidCredentials indicates that a login or password fails validation.
	ErrInvalidCredentials = errors.New("invalid login or password")
	// ErrLoginTaken indicates that a user already exists with the requested login.
	ErrLoginTaken = errors.New("login already taken")
	// ErrUserNotFound indicates that no user exists with the requested login.
	ErrUserNotFound = errors.New("user not found")
	// ErrAuthenticationFailed indicates that the login and password do not match an account.
	ErrAuthenticationFailed = errors.New("authentication failed")
)
