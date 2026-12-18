package migration

import (
	"context"
	"fmt"
	"log/slog"

	"github.com/golang-migrate/migrate/v4"
	migratesqlite "github.com/golang-migrate/migrate/v4/database/sqlite"
	"github.com/golang-migrate/migrate/v4/source/iofs"

	"backuperrr/controller/internal/db/conn"
)

// NewSQLite returns a migrator reading the embedded MigrationsFS. The returned cleanup closes
// the migrator and its database and must be called exactly once; it is nil on error.
func NewSQLite(
	ctx context.Context,
	databaseURL string,
	logger *slog.Logger,
) (*migrate.Migrate, func(), error) {
	db, err := conn.Open(ctx, databaseURL)
	if err != nil {
		return nil, nil, err
	}

	srcDriver, err := iofs.New(MigrationsFS, "migrations")
	if err != nil {
		_ = db.Close()
		return nil, nil, fmt.Errorf("iofs source: %w", err)
	}

	dbDriver, err := migratesqlite.WithInstance(db, &migratesqlite.Config{
		MigrationsTable: "",
		DatabaseName:    "",
		NoTxWrap:        false,
	})
	if err != nil {
		_ = db.Close()
		return nil, nil, fmt.Errorf("sqlite migrate driver: %w", err)
	}

	m, err := migrate.NewWithInstance("iofs", srcDriver, "sqlite", dbDriver)
	if err != nil {
		_ = db.Close()
		return nil, nil, fmt.Errorf("migrate instance: %w", err)
	}

	cleanup := func() {
		srcErr, dbErr := m.Close()
		if srcErr != nil {
			logger.WarnContext(ctx, "migrate source close failed", "error", srcErr)
		}
		if dbErr != nil {
			logger.WarnContext(ctx, "migrate db close failed", "error", dbErr)
		}
	}

	return m, cleanup, nil
}
