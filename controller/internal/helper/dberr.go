package helper

import (
	"database/sql"
	"errors"
	"fmt"

	"modernc.org/sqlite"
	sqlite3 "modernc.org/sqlite/lib"
)

// MapDBError turns a database error into a domain error for a repository call named op
// (e.g. "app: find app"). It returns nil for a nil err. [sql.ErrNoRows] becomes notFound
// and a unique or primary key violation becomes conflict, both matchable with [errors.Is];
// pass nil for a sentinel the call cannot produce. Anything else is wrapped with op unchanged.
// The original error stays in the chain for logs.
func MapDBError(err error, op string, notFound, conflict error) error {
	switch {
	case err == nil:
		return nil
	case notFound != nil && errors.Is(err, sql.ErrNoRows):
		return fmt.Errorf("%s: %w: %w", op, notFound, err)
	case conflict != nil && isUniqueViolation(err):
		return fmt.Errorf("%s: %w: %w", op, conflict, err)
	default:
		return fmt.Errorf("%s: %w", op, err)
	}
}

func isUniqueViolation(err error) bool {
	sqliteErr, ok := errors.AsType[*sqlite.Error](err)
	if !ok {
		return false
	}
	code := sqliteErr.Code()
	return code == sqlite3.SQLITE_CONSTRAINT_UNIQUE || code == sqlite3.SQLITE_CONSTRAINT_PRIMARYKEY
}
