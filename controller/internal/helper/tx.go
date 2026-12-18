package helper

import (
	"context"
	"database/sql"
	"fmt"

	db "backuperrr/controller/internal/db/sqlc"
)

// WithTx runs fn inside a transaction, committing only when fn succeeds.
func WithTx[T any](
	ctx context.Context,
	conn *sql.DB,
	queries *db.Queries,
	fn func(q *db.Queries) (T, error),
) (T, error) {
	var zero T

	tx, err := conn.BeginTx(ctx, nil)
	if err != nil {
		return zero, fmt.Errorf("begin transaction: %w", err)
	}
	// Rollback after a successful commit is a no-op.
	defer func() { _ = tx.Rollback() }()

	res, err := fn(queries.WithTx(tx))
	if err != nil {
		return zero, err
	}
	if err = tx.Commit(); err != nil {
		return zero, fmt.Errorf("commit transaction: %w", err)
	}
	return res, nil
}
