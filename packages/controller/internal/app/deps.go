package app

import (
	"context"
	"fmt"
	"log/slog"

	"backuperrr/controller/internal/config"
	db "backuperrr/controller/internal/db/sqlc"
	"backuperrr/controller/internal/helper"
	"backuperrr/controller/internal/notify"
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
		Notifier: newNotifier(cfg),
	}
	if len(deps.Notifier.Channels()) == 0 {
		logger.WarnContext(ctx, "no notification channel configured: failures will only show in the UI")
	}

	cleanup := func() {
		deps.Logger.InfoContext(ctx, "Cleaning up resources...")
		_ = sqlDB.Close()
	}

	return deps, cleanup, nil
}

func newNotifier(cfg config.Config) *notify.Notifier {
	var channels []notify.Channel
	if cfg.Notify.WebhookURL != "" {
		channels = append(channels, notify.NewWebhook(cfg.Notify.WebhookURL))
	}
	if cfg.SMTP.Host != "" && len(cfg.SMTP.To) > 0 {
		channels = append(channels, &notify.SMTP{
			Host:     cfg.SMTP.Host,
			Port:     cfg.SMTP.Port,
			Username: cfg.SMTP.Username,
			Password: cfg.SMTP.Password,
			From:     cfg.SMTP.From,
			To:       cfg.SMTP.To,
		})
	}
	return notify.New(channels...)
}
