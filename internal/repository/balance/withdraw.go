package balance

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/nikitavaulin/gophermart/internal/apperrors"
)

// Withdraw debits a balance and records the withdrawal in one transaction.
// An identical retry succeeds without debiting the balance again.
func (r *Repository) Withdraw(ctx context.Context, userID int64, order string, amount pgtype.Numeric) error {
	ctx, cancel := context.WithTimeout(ctx, r.pool.OperationTime())
	defer cancel()

	err := pgx.BeginTxFunc(ctx, r.pool, pgx.TxOptions{IsoLevel: pgx.ReadCommitted}, func(tx pgx.Tx) error {
		if err := lockBalance(ctx, tx, userID); err != nil {
			return err
		}

		retry, err := checkWithdrawalRetry(ctx, tx, userID, order, amount)
		if err != nil || retry {
			return err
		}

		if err := debitBalance(ctx, tx, userID, amount); err != nil {
			return err
		}
		return recordWithdrawal(ctx, tx, userID, order, amount)
	})
	if err != nil {
		return fmt.Errorf("withdraw from balance for user %d: %w", userID, err)
	}
	return nil
}

func lockBalance(ctx context.Context, tx pgx.Tx, userID int64) error {
	// Serialize withdrawals for this balance before checking for an identical retry.
	const query = `SELECT user_id FROM balances WHERE user_id = $1 FOR UPDATE`
	var lockedUserID int64
	if err := tx.QueryRow(ctx, query, userID).Scan(&lockedUserID); err != nil {
		return fmt.Errorf("lock balance: %w", err)
	}
	return nil
}

func checkWithdrawalRetry(ctx context.Context, tx pgx.Tx, userID int64, order string, amount pgtype.Numeric) (bool, error) {
	const query = `
		SELECT user_id = $2 AND sum = $3 FROM withdrawals WHERE order_number = $1
	`
	var identical bool
	err := tx.QueryRow(ctx, query, order, userID, amount).Scan(&identical)
	switch {
	case err == nil && identical:
		return true, nil
	case err == nil:
		return false, apperrors.ErrWithdrawalConflict
	case errors.Is(err, pgx.ErrNoRows):
		return false, nil
	default:
		return false, fmt.Errorf("look up withdrawal: %w", err)
	}
}

func debitBalance(ctx context.Context, tx pgx.Tx, userID int64, amount pgtype.Numeric) error {
	const query = `
		UPDATE balances
		SET current = current - $2, withdrawn = withdrawn + $2
		WHERE user_id = $1 AND current >= $2
	`
	debit, err := tx.Exec(ctx, query, userID, amount)
	if err != nil {
		return fmt.Errorf("debit balance: %w", err)
	}
	// The balance row is locked, so zero rows means current < amount.
	if debit.RowsAffected() == 0 {
		return apperrors.ErrInsufficientFunds
	}
	return nil
}

func recordWithdrawal(ctx context.Context, tx pgx.Tx, userID int64, order string, amount pgtype.Numeric) error {
	const query = `
		INSERT INTO withdrawals (order_number, user_id, sum)
		VALUES ($1, $2, $3)
		ON CONFLICT ON CONSTRAINT withdrawals_order_number_excl DO NOTHING
	`
	record, err := tx.Exec(ctx, query, order, userID, amount)
	if err != nil {
		return fmt.Errorf("record withdrawal: %w", err)
	}
	if record.RowsAffected() == 0 {
		// A competing transaction for another balance recorded the order first.
		return apperrors.ErrWithdrawalConflict
	}
	return nil
}
