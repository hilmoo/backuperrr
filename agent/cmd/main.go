package main

import (
	"context"
	"fmt"
	"log/slog"
	"os"
	"os/signal"
	"syscall"

	"backuperrr/agent/internal/agent"
	"backuperrr/agent/internal/config"
	"backuperrr/agent/internal/driver"
	"backuperrr/agent/internal/driver/files"
	"backuperrr/agent/internal/driver/vaultwarden"
	"backuperrr/agent/internal/manifest"
	"backuperrr/agent/internal/runner"
	"backuperrr/agent/internal/state"
	"backuperrr/agent/internal/syncer"
	"backuperrr/pkg/restic"
)

// version is set at build time with -ldflags "-X main.version=...".
var version = "dev"

func main() {
	logger := slog.New(slog.NewTextHandler(os.Stdout, nil))
	if err := run(logger); err != nil {
		logger.Error("agent stopped", "error", err)
		os.Exit(1)
	}
}

func run(logger *slog.Logger) error {
	cfg, err := config.Load()
	if err != nil {
		return err
	}
	m, err := manifest.Load(cfg.ManifestPath)
	if err != nil {
		return err
	}
	drv, err := newDriver(m)
	if err != nil {
		return err
	}
	st, err := state.Open(cfg.StateDir)
	if err != nil {
		return err
	}
	if err = os.MkdirAll(cfg.StagingDir, 0o700); err != nil {
		return fmt.Errorf("staging: %w", err)
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	logger = logger.With("app", m.App)
	logger.InfoContext(ctx, "agent starting", "version", version, "driver", m.Driver)

	a := &agent.Agent{
		Runner: &runner.Runner{
			App:        m.App,
			Driver:     drv,
			Restic:     restic.Runner{Binary: cfg.ResticBinary, Env: nil, RetryLock: cfg.RetryLock},
			StagingDir: cfg.StagingDir,
			State:      st,
			Logger:     logger,
		},
		Syncer:          syncer.New(cfg.ControllerURL, cfg.Token, m.App, version, st),
		State:           st,
		SyncInterval:    cfg.SyncInterval,
		DefaultSchedule: m.Schedule,
		Logger:          logger,
	}
	return a.Run(ctx)
}

func newDriver(m manifest.Manifest) (driver.Driver, error) {
	switch m.Driver {
	case "files":
		if m.Files == nil {
			return nil, fmt.Errorf("manifest: driver files needs a files section")
		}
		return files.Driver{Paths: m.Files.Paths, Excludes: m.Files.Excludes}, nil
	case "vaultwarden":
		if m.Vaultwarden == nil {
			return nil, fmt.Errorf("manifest: driver vaultwarden needs a vaultwarden section")
		}
		return vaultwarden.Driver{DataDir: m.Vaultwarden.DataDir}, nil
	default:
		// TODO: postgres dump and point-in-time drivers (build order steps 5 and 6).
		return nil, fmt.Errorf("manifest: unknown driver %q", m.Driver)
	}
}
