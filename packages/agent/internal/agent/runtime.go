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
	"backuperrr/agent/internal/manifest"
	"backuperrr/agent/internal/state"
	"backuperrr/pkg/restic"
)

const runLock = "run.lock"

var (
	ErrBusy          = errors.New("a backup or restore is already running")
	ErrNoCredentials = errors.New("no repo credentials yet: waiting for provisioning")
)

// Runtime is safe to use from several processes sharing one state directory: runs are
// serialised by a file lock.
type Runtime struct {
	Env    config.Config
	Local  localconfig.Config
	State  *state.Store
	Logger *slog.Logger
	// Version is the agent build, recorded in each snapshot's manifest.
	Version string
}

type Repo struct {
	Agent string
	Env   []string
}

// Repo uses agentName only in manual mode, where no stored credentials carry the name.
func (rt *Runtime) Repo(agentName *string) (Repo, error) {
	cache := "RESTIC_CACHE_DIR=" + rt.State.Path("restic-cache")
	if rt.Env.Manual() {
		env := []string{"RESTIC_REPOSITORY=" + rt.Env.ManualRepository, cache}
		if rt.Env.ManualPasswordFile != "" {
			env = append(env, "RESTIC_PASSWORD_FILE="+rt.Env.ManualPasswordFile)
		} else {
			env = append(env, "RESTIC_PASSWORD="+rt.Env.ManualPassword)
		}
		if agentName == nil {
			return Repo{}, errors.New("agent name unknown: sync with the controller once first")
		}
		return Repo{Agent: *agentName, Env: env}, nil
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

func (rt *Runtime) engine(repo Repo) (*lifecycle.Engine, error) {
	m, err := manifest.Encode(manifest.New(repo.Agent, rt.Version, rt.Env.StagingDir, rt.Local.Reported))
	if err != nil {
		return nil, err
	}
	return &lifecycle.Engine{
		Agent:        repo.Agent,
		Sources:      rt.Local.Sources,
		Hooks:        rt.Local.Hooks,
		Restic:       rt.Restic(repo),
		StagingDir:   rt.Env.StagingDir,
		RestoreDir:   rt.Local.RestoreDir,
		KeepRestores: rt.Local.KeepRestores,
		Manifest:     m,
		Root:         "",
	}, nil
}

type Trigger string

const (
	TriggerSchedule Trigger = "schedule"
	TriggerManual   Trigger = "manual"
	TriggerRetry    Trigger = "retry"
)

// Backup returns ErrBusy while another run holds the run lock. A failed backup is queued as a
// report, not returned as an error.
func (rt *Runtime) Backup(ctx context.Context, repo Repo, trigger Trigger, commandID string) (state.RunReport, error) {
	unlock, err := rt.State.TryLock(runLock)
	if err != nil {
		return state.RunReport{}, toBusy(err)
	}
	defer unlock()

	engine, err := rt.engine(repo)
	if err != nil {
		return state.RunReport{}, err
	}
	report := newReport("backup", trigger, commandID)
	res := engine.Backup(ctx, report.ID)
	finish(&report, res)
	report.BytesAdded = res.Summary.DataAdded
	report.FilesNew = res.Summary.FilesNew
	report.FilesChanged = res.Summary.FilesChanged
	report.TotalFiles = res.Summary.TotalFiles
	report.TotalBytes = res.Summary.TotalBytes
	rt.log(ctx, report)
	return report, rt.State.Enqueue(report)
}

// Restore returns ErrBusy like Backup; a failed restore is queued as a report.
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

	engine, err := rt.engine(repo)
	if err != nil {
		return state.RunReport{}, err
	}
	report := newReport("restore", trigger, commandID)
	req.RunID = report.ID
	res := engine.Restore(ctx, req)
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
