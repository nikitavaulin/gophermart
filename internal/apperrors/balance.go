package apperrors

import "errors"

var (
	// ErrInvalidWithdrawalAmount indicates that the withdrawal amount is invalid.
	ErrInvalidWithdrawalAmount = errors.New("invalid withdrawal amount")
	// ErrInsufficientFunds indicates that the balance cannot cover a withdrawal.
	ErrInsufficientFunds = errors.New("insufficient funds")
	// ErrWithdrawalConflict indicates that the order was used for a different withdrawal.
	ErrWithdrawalConflict = errors.New("order already used for a different withdrawal")
)
