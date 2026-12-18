// Package agent runs backups and restores and, as a daemon, owns the schedule: it runs its own
// cron from the cached policy, so a controller outage only delays reports.
package agent

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"time"

	"github.com/google/uuid"

	"backuperrr/agent/internal/config"
	"backuperrr/agent/internal/lifecycle"
	"backuperrr/agent/internal/localconfig"
	"backuperrr/agent/internal/state"
	"backuperrr/pkg/restic"
)

const runLock = "run.lock"

var (
	ErrBusy          = errors.New("a backup or restore is already running")
	ErrNoCredentials = errors.New("no repo credentials yet: waiting for provisioning")
)

// Runtime runs one backup or restore at a time across every process sharing the state
// directory, and queues the report for the next sync.
type Runtime struct {
	Env    config.Config
	Local  localconfig.Config
	State  *state.Store
	Logger *slog.Logger
}

// Repo is where and how to reach the agent's repository.
type Repo struct {
	Agent string
	Env   []string
}

// Repo returns the repository from the environment (manual mode) or from the stored
// credentials. agentName is used in manual mode, where no credentials name the agent.
func (rt *Runtime) Repo(agentName string) (Repo, error) {
	cache := "RESTIC_CACHE_DIR=" + rt.State.Path("restic-cache")
	if rt.Env.Manual() {
		env := []string{"RESTIC_REPOSITORY=" + rt.Env.ManualRepository, cache}
		if rt.Env.ManualPasswordFile != "" {
			env = append(env, "RESTIC_PASSWORD_FILE="+rt.Env.ManualPasswordFile)
		} else {
			env = append(env, "RESTIC_PASSWORD="+rt.Env.ManualPassword)
		}
		if agentName == "" {
			return Repo{}, errors.New("agent name unknown: sync with the controller once first")
		}
		return Repo{Agent: agentName, Env: env}, nil
	}
	creds, ok, err := rt.State.Credentials()
	if err != nil {
		return Repo{}, err
	}
	if !ok {
		return Repo{}, ErrNoCredentials
	}
	return Repo{
		Agent: creds.Agent,
		Env:   []string{"RESTIC_REPOSITORY=" + creds.Repository, "RESTIC_PASSWORD=" + creds.Password, cache},
	}, nil
}

func (rt *Runtime) Restic(repo Repo) restic.Runner {
	return restic.Runner{Binary: rt.Env.ResticBinary, Env: repo.Env, RetryLock: rt.Env.RetryLock}
}

func (rt *Runtime) engine(repo Repo) *lifecycle.Engine {
	return &lifecycle.Engine{
		Agent:        repo.Agent,
		Sources:      rt.Local.Sources,
		Hooks:        rt.Local.Hooks,
		Restic:       rt.Restic(repo),
		StagingDir:   rt.Env.StagingDir,
		RestoreDir:   rt.Local.RestoreDir,
		KeepRestores: rt.Local.KeepRestores,
	}
}

// Trigger says what started a run; the values match the controller's enum.
type Trigger string

const (
	TriggerSchedule Trigger = "schedule"
	TriggerManual   Trigger = "manual"
	TriggerRetry    Trigger = "retry"
)

// Backup runs one backup and queues its report. It returns ErrBusy without doing anything while
// another run holds the run lock; a failed backup is reported, not returned.
func (rt *Runtime) Backup(ctx context.Context, repo Repo, trigger Trigger, commandID string) (state.RunReport, error) {
	unlock, err := rt.State.TryLock(runLock)
	if err != nil {
		return state.RunReport{}, toBusy(err)
	}
	defer unlock()

	report := newReport("backup", trigger, commandID)
	res := rt.engine(repo).Backup(ctx, report.ID)
	finish(&report, res)
	report.BytesAdded = res.Summary.DataAdded
	report.FilesNew = res.Summary.FilesNew
	report.FilesChanged = res.Summary.FilesChanged
	report.TotalFiles = res.Summary.TotalFiles
	report.TotalBytes = res.Summary.TotalBytes
	rt.log(ctx, report)
	return report, rt.State.Enqueue(report)
}

// Restore restores into the restore directory, verifies, and with req.InPlace puts the data
// back into its live locations. The report is queued like a backup's.
func (rt *Runtime) Restore(
	ctx context.Context,
	repo Repo,
	req lifecycle.RestoreRequest,
	trigger Trigger,
	commandID string,
) (state.RunReport, error) {
	unlock, err := rt.State.TryLock(runLock)
	if err != nil {
		return state.RunReport{}, toBusy(err)
	}
	defer unlock()

	report := newReport("restore", trigger, commandID)
	req.RunID = report.ID
	res := rt.engine(repo).Restore(ctx, req)
	finish(&report, res)
	report.RestorePath = res.RestorePath
	rt.log(ctx, report)
	return report, rt.State.Enqueue(report)
}

func (rt *Runtime) log(ctx context.Context, r state.RunReport) {
	attrs := []any{"run", r.ID, "kind", r.Kind, "trigger", r.Trigger, "snapshot", r.SnapshotID}
	if r.Status == "ok" {
		rt.Logger.InfoContext(
			ctx,
			r.Kind+" finished",
			append(attrs, "bytes_added", r.BytesAdded, "warnings", r.Warnings)...)
		return
	}
	rt.Logger.ErrorContext(ctx, r.Kind+" failed", append(attrs, "step", r.FailedStep, "error", r.Error)...)
}

func newReport(kind string, trigger Trigger, commandID string) state.RunReport {
	return state.RunReport{
		ID: uuid.Must(uuid.NewV7()).String(), Kind: kind, Trigger: string(trigger), CommandID: commandID,
		Status: "failed", FailedStep: "", SnapshotID: "", BytesAdded: 0, FilesNew: 0, FilesChanged: 0,
		TotalFiles: 0, TotalBytes: 0, DurationMs: 0, RestorePath: "", Error: "", Warnings: "",
		StartedAt: time.Now().UTC(), FinishedAt: time.Time{},
	}
}

func finish(r *state.RunReport, res lifecycle.Result) {
	r.FinishedAt = time.Now().UTC()
	r.DurationMs = r.FinishedAt.Sub(r.StartedAt).Milliseconds()
	r.SnapshotID = res.SnapshotID
	r.Warnings = strings.Join(res.Warnings, "\n")
	if res.OK {
		r.Status = "ok"
		return
	}
	r.FailedStep = string(res.FailedStep)
	if res.Err != nil {
		r.Error = res.Err.Error()
	}
}

func toBusy(err error) error {
	if errors.Is(err, state.ErrLocked) {
		return ErrBusy
	}
	return fmt.Errorf("run lock: %w", err)
}
