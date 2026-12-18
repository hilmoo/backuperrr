// Package agent ties the parts together. The agent owns the clock: it runs its own cron from
// the cached policy, so a controller outage changes nothing but delays reports.
package agent

import (
	"context"
	"errors"
	"log/slog"
	"sync"
	"time"

	"github.com/robfig/cron/v3"

	"backuperrr/agent/internal/runner"
	"backuperrr/agent/internal/state"
	"backuperrr/agent/internal/syncer"
)

type Agent struct {
	Runner          *runner.Runner
	Syncer          *syncer.Syncer
	State           *state.Store
	SyncInterval    time.Duration
	DefaultSchedule string
	Logger          *slog.Logger

	cron    *cron.Cron
	entry   cron.EntryID
	runs    sync.WaitGroup
	baseCtx context.Context //nolint:containedctx // runs started by cron and commands outlive the call that started them
}

func (a *Agent) Run(ctx context.Context) error {
	a.baseCtx = ctx
	a.cron = cron.New()

	schedule := a.DefaultSchedule
	if p, ok, err := a.State.Policy(); err != nil {
		return err
	} else if ok {
		schedule = p.Schedule
	}
	if err := a.reschedule(schedule); err != nil {
		return err
	}
	a.cron.Start()
	defer func() {
		<-a.cron.Stop().Done()
		a.runs.Wait()
	}()

	ticker := time.NewTicker(a.SyncInterval)
	defer ticker.Stop()
	for {
		a.sync(ctx)
		select {
		case <-ctx.Done():
			return nil
		case <-ticker.C:
		}
	}
}

func (a *Agent) sync(ctx context.Context) {
	res, err := a.Syncer.Sync(ctx)
	if err != nil {
		a.Logger.WarnContext(ctx, "sync failed; reports stay queued", "error", err)
		return
	}
	if res.Policy != nil {
		a.Logger.InfoContext(ctx, "policy updated", "version", res.Policy.Version, "schedule", res.Policy.Schedule)
		if err = a.reschedule(res.Policy.Schedule); err != nil {
			a.Logger.ErrorContext(ctx, "invalid schedule from controller; keeping the old one", "error", err)
		}
	}
	for _, c := range res.Commands {
		a.handle(ctx, c)
	}
}

func (a *Agent) handle(ctx context.Context, c syncer.Command) {
	switch c.Type {
	case syncer.CommandRunNow:
		a.startRun()
	case syncer.CommandCancel:
		a.Runner.Cancel()
	case syncer.CommandSendInventory:
		// TODO: report restic snapshots and staging usage to the controller.
		a.Logger.InfoContext(ctx, "send_inventory is not implemented yet", "command", c.ID)
	default:
		a.Logger.WarnContext(ctx, "ignoring unknown command", "command", c.ID, "type", c.Type)
	}
}

func (a *Agent) reschedule(schedule string) error {
	id, err := a.cron.AddFunc(schedule, a.startRun)
	if err != nil {
		return err
	}
	if a.entry != 0 {
		a.cron.Remove(a.entry)
	}
	a.entry = id
	return nil
}

func (a *Agent) startRun() {
	a.runs.Go(func() {
		err := a.Runner.Run(a.baseCtx)
		if errors.Is(err, runner.ErrBusy) {
			a.Logger.Info("skipping run: previous backup still running")
		} else if err != nil {
			a.Logger.Error("could not queue run report", "error", err)
		}
	})
}
