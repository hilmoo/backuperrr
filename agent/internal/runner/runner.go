// Package runner performs one backup run: prepare, verify, restic backup, clean up, report.
package runner

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"sync"
	"time"

	"github.com/google/uuid"

	"backuperrr/agent/internal/driver"
	"backuperrr/agent/internal/state"
	"backuperrr/pkg/restic"
)

var ErrBusy = errors.New("runner: a backup is already running")

type Runner struct {
	App        string
	Driver     driver.Driver
	Restic     restic.Runner
	StagingDir string
	State      *state.Store
	Logger     *slog.Logger

	running  sync.Mutex
	cancelMu sync.Mutex
	cancel   context.CancelFunc
}

// Run performs one backup and queues its report. It returns ErrBusy without doing anything
// when a run is already in progress; a failed backup is reported, not returned.
func (r *Runner) Run(ctx context.Context) error {
	if !r.running.TryLock() {
		return ErrBusy
	}
	defer r.running.Unlock()

	ctx, cancel := context.WithCancel(ctx)
	r.setCancel(cancel)
	defer func() {
		r.setCancel(nil)
		cancel()
	}()

	id, err := uuid.NewV7()
	if err != nil {
		return err
	}
	report := state.RunReport{
		ID:         id.String(),
		Status:     state.RunStatusFailed,
		SnapshotID: "",
		BytesAdded: 0,
		Error:      "",
		StartedAt:  time.Now().UTC(),
		FinishedAt: time.Time{},
	}

	summary, runErr := r.backup(ctx)
	report.FinishedAt = time.Now().UTC()
	if runErr != nil {
		report.Status = state.RunStatusFailed
		report.Error = runErr.Error()
		r.Logger.ErrorContext(ctx, "backup failed", "run", report.ID, "error", runErr)
	} else {
		report.Status = state.RunStatusOK
		report.SnapshotID = summary.SnapshotID
		report.BytesAdded = summary.DataAdded
		r.Logger.InfoContext(ctx, "backup finished", "run", report.ID, "snapshot", summary.SnapshotID,
			"bytes_added", summary.DataAdded)
	}
	return r.State.Enqueue(report)
}

// Cancel stops the run in progress, if any.
func (r *Runner) Cancel() {
	r.cancelMu.Lock()
	defer r.cancelMu.Unlock()
	if r.cancel != nil {
		r.cancel()
	}
}

func (r *Runner) setCancel(cancel context.CancelFunc) {
	r.cancelMu.Lock()
	defer r.cancelMu.Unlock()
	r.cancel = cancel
}

func (r *Runner) backup(ctx context.Context) (restic.BackupSummary, error) {
	staging, err := os.MkdirTemp(r.StagingDir, "run-")
	if err != nil {
		return restic.BackupSummary{}, fmt.Errorf("staging: %w", err)
	}
	defer os.RemoveAll(staging)

	plan, err := r.Driver.Prepare(ctx, staging)
	if err != nil {
		return restic.BackupSummary{}, fmt.Errorf("prepare: %w", err)
	}
	if err = r.Driver.Verify(ctx, plan); err != nil {
		return restic.BackupSummary{}, fmt.Errorf("verify: %w", err)
	}
	return r.Restic.Backup(ctx, restic.BackupOptions{
		Paths:    plan.Paths,
		Excludes: plan.Excludes,
		Tags:     append([]string{"app:" + r.App}, plan.Tags...),
		Host:     r.App,
	})
}
