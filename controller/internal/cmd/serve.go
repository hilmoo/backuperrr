package cmd

import (
	"context"
	"log/slog"

	"github.com/urfave/cli/v3"

	"backuperrr/controller/internal/app"
	"backuperrr/controller/internal/config"
)

func serveCommand(cfg config.Config, logger *slog.Logger) *cli.Command {
	return &cli.Command{
		Name:  "serve",
		Usage: "Run the controller server (runs `migrate up` first when MIGRATE_ON_START=true)",
		Action: func(ctx context.Context, cmd *cli.Command) error {
			if cfg.MigrateOnStart {
				if err := runMigration(ctx, cfg, logger, "up", cmd.Args()); err != nil {
					return err
				}
			}
			logger.InfoContext(ctx, "Starting controller server...")
			return app.Main(cfg, logger)
		},
	}
}
