package main

import (
	"context"
	"fmt"
	"log/slog"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/robfig/cron/v3"

	"backuperrr/pkg/restic"
	"backuperrr/worker/internal/config"
	"backuperrr/worker/internal/firstseen"
	"backuperrr/worker/internal/jobs"
	"backuperrr/worker/internal/report"
)

func main() {
	logger := slog.New(slog.NewTextHandler(os.Stdout, nil))
	if err := run(logger); err != nil {
		logger.Error("worker stopped", "error", err)
		os.Exit(1)
	}
}

func run(logger *slog.Logger) error {
	env, err := config.LoadEnv()
	if err != nil {
		return err
	}
	cfg, err := config.Load(env.ConfigPath)
	if err != nil {
		return err
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	store, err := firstseen.Open(ctx, cfg.StateDB)
	if err != nil {
		return err
	}
	defer store.Close()

	j := &jobs.Jobs{
		Config:   cfg,
		Restic:   restic.Runner{Binary: env.ResticBinary, Env: nil, RetryLock: 0},
		Store:    store,
		Reporter: report.New(env.ControllerURL, env.Token, cfg.HealthcheckURL),
		Logger:   logger,
		Now:      func() time.Time { return time.Now().UTC() },
	}

	c := cron.New()
	for _, s := range []struct {
		name, spec string
		job        func(context.Context)
	}{
		{"freshness", cfg.Schedule.Freshness, j.Freshness},
		{"copy", cfg.Schedule.Copy, j.Copy},
		{"prune", cfg.Schedule.Prune, j.Prune},
		{"check", cfg.Schedule.Check, j.Check},
	} {
		if s.spec == "" {
			continue
		}
		if _, err = c.AddFunc(s.spec, func() { s.job(ctx) }); err != nil {
			return fmt.Errorf("schedule %s %q: %w", s.name, s.spec, err)
		}
	}

	logger.InfoContext(ctx, "worker starting", "repos", len(cfg.Repos))
	j.Freshness(ctx)
	c.Start()
	<-ctx.Done()
	<-c.Stop().Done()
	return nil
}
