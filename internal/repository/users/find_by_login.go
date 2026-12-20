package users_repository

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"

	"github.com/nikitavaulin/gophermart/internal/apperrors"
)

// FindByLogin returns the user's ID and password hash.
func (r *UsersRepository) FindByLogin(ctx context.Context, login string) (int64, string, error) {
	ctx, cancel := context.WithTimeout(ctx, r.pool.OperationTime())
	defer cancel()

	const query = `
		SELECT id, password_hash
		FROM users
		WHERE login = $1
	`
	var id int64
	var hash string
	err := r.pool.QueryRow(ctx, query, login).Scan(&id, &hash)
	if errors.Is(err, pgx.ErrNoRows) {
		return 0, "", fmt.Errorf("find user by login: %w", apperrors.ErrUserNotFound)
	}
	if err != nil {
		return 0, "", fmt.Errorf("find user by login: %w", err)
	}
	return id, hash, nil
}
