package apperrors

import "errors"

var (
	// ErrInvalidOrderNumber indicates that an order number fails validation.
	ErrInvalidOrderNumber = errors.New("invalid order number")
	// ErrOrderTaken indicates that an order belongs to another user.
	ErrOrderTaken = errors.New("order already uploaded by another user")
)
