package app

import (
	"context"
	"database/sql"

	"backuperrr/controller/internal/config"
	"backuperrr/controller/internal/db/conn"
)

func initDB(ctx context.Context, cfg config.Config) (*sql.DB, error) {
	return conn.Open(ctx, cfg.DatabaseURL)
}
