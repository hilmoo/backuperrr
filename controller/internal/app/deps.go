package app

import (
	"context"
	"fmt"
	"log/slog"

	"backuperrr/controller/internal/config"
	db "backuperrr/controller/internal/db/sqlc"
	"backuperrr/controller/internal/helper"
	"backuperrr/controller/internal/x/validx"
)

func setupDependencies(
	ctx context.Context,
	cfg config.Config,
	logger *slog.Logger,
) (*helper.HandlerParams, func(), error) {
	sqlDB, err := initDB(ctx, cfg)
	if err != nil {
		return nil, nil, fmt.Errorf("failed to initialize database: %w", err)
	}

	deps := &helper.HandlerParams{
		Validate: validx.NewValidator(),
		DB:       sqlDB,
		Queries:  db.New(sqlDB),
		Config:   cfg,
		Logger:   logger,
	}

	cleanup := func() {
		deps.Logger.InfoContext(ctx, "Cleaning up resources...")
		_ = sqlDB.Close()
	}

	return deps, cleanup, nil
}
