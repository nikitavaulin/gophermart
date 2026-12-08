package users_repository

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"
	"github.com/nikitavaulin/gophermart/internal/apperrors"
)

// CreateUser atomically inserts a user and their zero balance, returning the user ID.
func (r *UsersRepository) CreateUser(ctx context.Context, login, passwordHash string) (int64, error) {
	ctx, cancel := context.WithTimeout(ctx, r.pool.OperationTime())
	defer cancel()

	const query = `
		WITH new_user AS (
			INSERT INTO users (login, password_hash)
			VALUES ($1, $2)
			ON CONFLICT (login) DO NOTHING
			RETURNING id
		)
		INSERT INTO balances (user_id)
		SELECT id FROM new_user
		RETURNING user_id
	`
	var id int64
	err := r.pool.QueryRow(ctx, query, login, passwordHash).Scan(&id)
	if errors.Is(err, pgx.ErrNoRows) {
		return 0, fmt.Errorf("create user: %w", apperrors.ErrLoginTaken)
	}
	if err != nil {
		return 0, fmt.Errorf("create user and balance: %w", err)
	}
	return id, nil
}
