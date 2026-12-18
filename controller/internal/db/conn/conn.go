// Package conn opens the controller's SQLite database.
package conn

import (
	"context"
	"database/sql"
	"fmt"
	"strings"

	_ "modernc.org/sqlite" // registers the "sqlite" database/sql driver
)

// Pragmas applied to every connection. _txlock=immediate takes the write lock at BEGIN, so
// two transactions that read then write cannot deadlock on lock upgrade.
const pragmas = "_pragma=foreign_keys(1)&_pragma=journal_mode(WAL)&_pragma=busy_timeout(5000)&_txlock=immediate"

// DSN turns DATABASE_URL (file:./x.db, sqlite:./x.db or a plain path) into a modernc DSN.
func DSN(databaseURL string) string {
	dsn := strings.TrimPrefix(databaseURL, "sqlite:")
	if !strings.HasPrefix(dsn, "file:") {
		dsn = "file:" + dsn
	}
	sep := "?"
	if strings.Contains(dsn, "?") {
		sep = "&"
	}
	return dsn + sep + pragmas
}

func Open(ctx context.Context, databaseURL string) (*sql.DB, error) {
	db, err := sql.Open("sqlite", DSN(databaseURL))
	if err != nil {
		return nil, fmt.Errorf("open sqlite: %w", err)
	}
	if err = db.PingContext(ctx); err != nil {
		_ = db.Close()
		return nil, fmt.Errorf("ping sqlite: %w", err)
	}
	return db, nil
}
