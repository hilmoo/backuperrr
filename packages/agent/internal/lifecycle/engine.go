package lifecycle

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"backuperrr/pkg/restic"
)

type Step string

const (
	StepValidate      Step = "validate"
	StepPreBackup     Step = "pre_backup"
	StepPrepare       Step = "prepare"
	StepVerify        Step = "verify"
	StepBackup        Step = "backup"
	StepRestore       Step = "restore"
	StepVerifyRestore Step = "verify_restore"
	StepInPlace       Step = "in_place"
)

type NamedSource struct {
	Name   string
	Source Source
}

type Hooks struct {
	PreBackup   []Hook
	PostBackup  []Hook
	OnFailure   []Hook
	PreRestore  []Hook
	PostRestore []Hook
}

type Restic interface {
	Backup(ctx context.Context, opts restic.BackupOptions) (restic.BackupSummary, error)
	Restore(ctx context.Context, snapshot, target string, includes ...string) error
}

type Engine struct {
	// Agent becomes the restic host name and an agent:<name> tag.
	Agent        string
	Sources      []NamedSource
	Hooks        Hooks
	Restic       Restic
	StagingDir   string
	RestoreDir   string
	KeepRestores int
	// Manifest is written into every snapshot as ManifestFile under StagingDir; nil writes none.
	Manifest []byte
	// Root prefixes the live paths of in-place restores, see Restore.Root.
	Root string
}

// ManifestFile cannot collide with a source staging folder: source names start with [a-z0-9].
const ManifestFile = ".backuperrr-manifest.json"

type Result struct {
	OK          bool
	FailedStep  Step
	Err         error
	Warnings    []string
	Summary     restic.BackupSummary
	SnapshotID  string
	RestorePath string
}

// RestoreRequest with no Sources verifies and restores every source.
type RestoreRequest struct {
	RunID      string
	SnapshotID string
	InPlace    bool
	Sources    []string
}

// Backup reports errors after the backup step as Result.Warnings; they never fail the run.
func (e *Engine) Backup(ctx context.Context, runID string) Result {
	vars := Vars{"BACKUP_RUN_ID": runID, "BACKUP_STAGING_ROOT": e.StagingDir}
	var res Result
	var started []int
	res.Summary, started, res.FailedStep, res.Err = e.backup(ctx, runID, vars)
	res.OK = res.Err == nil
	res.SnapshotID = res.Summary.SnapshotID

	outcome := Outcome{OK: res.OK, Err: res.Err, SnapshotID: res.SnapshotID}
	for _, i := range slices.Backward(started) {
		s := e.Sources[i]
		if err := s.Source.PostBackup(ctx, e.backupFor(runID, s.Name), outcome); err != nil {
			res.Warnings = append(res.Warnings, fmt.Sprintf("post_backup %s: %v", s.Name, err))
		}
	}
	if err := RunHooks(ctx, e.Hooks.PostBackup, vars); err != nil {
		res.Warnings = append(res.Warnings, fmt.Sprintf("post_backup hook: %v", err))
	}
	if !res.OK {
		if err := RunHooks(ctx, e.Hooks.OnFailure, vars); err != nil {
			res.Warnings = append(res.Warnings, fmt.Sprintf("on_failure hook: %v", err))
		}
	}
	for _, s := range e.Sources {
		if err := resetDir(e.stagingFor(s.Name)); err != nil {
			res.Warnings = append(res.Warnings, fmt.Sprintf("empty staging %s: %v", s.Name, err))
		}
	}
	if err := os.Remove(e.manifestPath()); err != nil && !errors.Is(err, fs.ErrNotExist) {
		res.Warnings = append(res.Warnings, fmt.Sprintf("remove manifest: %v", err))
	}
	return res
}

func (e *Engine) backup(ctx context.Context, runID string, vars Vars) (restic.BackupSummary, []int, Step, error) {
	var none restic.BackupSummary
	if err := e.validate(ctx); err != nil {
		return none, nil, StepValidate, err
	}
	if err := RunHooks(ctx, e.Hooks.PreBackup, vars); err != nil {
		return none, nil, StepPreBackup, fmt.Errorf("pre_backup hook: %w", err)
	}
	plan, started, step, err := e.prepare(ctx, runID)
	if err != nil {
		return none, started, step, err
	}
	summary, err := e.Restic.Backup(ctx, restic.BackupOptions{
		Paths:    plan.Paths,
		Excludes: plan.Excludes,
		Tags:     e.tags(runID, plan.Tags),
		Host:     e.Agent,
	})
	if err != nil {
		return none, started, StepBackup, err
	}
	return summary, started, "", nil
}

func (e *Engine) validate(ctx context.Context) error {
	var errs []error
	for _, s := range e.Sources {
		if err := s.Source.Validate(ctx); err != nil {
			errs = append(errs, fmt.Errorf("%s: %w", s.Name, err))
		}
	}
	return errors.Join(errs...)
}

func (e *Engine) prepare(ctx context.Context, runID string) (Plan, []int, Step, error) {
	var plan Plan
	var started []int
	for i, s := range e.Sources {
		b := e.backupFor(runID, s.Name)
		if err := resetDir(b.Staging); err != nil {
			return plan, started, StepPrepare, fmt.Errorf("%s: staging: %w", s.Name, err)
		}
		started = append(started, i)
		p, err := s.Source.PreBackup(ctx, b)
		if err != nil {
			return plan, started, StepPrepare, fmt.Errorf("%s: %w", s.Name, err)
		}
		if err = s.Source.Verify(ctx, b, p); err != nil {
			return plan, started, StepVerify, fmt.Errorf("%s: %w", s.Name, err)
		}
		plan.Paths = append(plan.Paths, p.Paths...)
		plan.Excludes = append(plan.Excludes, p.Excludes...)
		plan.Tags = append(plan.Tags, p.Tags...)
	}
	if len(plan.Paths) == 0 {
		return plan, started, StepPrepare, errors.New("no source returned anything to back up")
	}
	if e.Manifest != nil {
		if err := os.WriteFile(e.manifestPath(), e.Manifest, 0o600); err != nil {
			return plan, started, StepPrepare, fmt.Errorf("manifest: %w", err)
		}
		plan.Paths = append(plan.Paths, e.manifestPath())
	}
	return plan, started, "", nil
}

func (e *Engine) Restore(ctx context.Context, req RestoreRequest) Result {
	target := filepath.Join(e.RestoreDir, req.RunID)
	vars := Vars{
		"BACKUP_RUN_ID":      req.RunID,
		"BACKUP_SNAPSHOT_ID": req.SnapshotID,
		"BACKUP_RESTORED":    target,
		"BACKUP_ROOT":        e.Root,
	}
	var res Result
	res.SnapshotID = req.SnapshotID
	res.RestorePath = target
	sources, err := e.selectSources(req.Sources)
	if err != nil {
		res.FailedStep, res.Err = StepValidate, err
		return res
	}
	res.FailedStep, res.Err = e.restore(ctx, req, target, sources, vars)
	res.OK = res.Err == nil
	if err = e.pruneRestores(); err != nil {
		res.Warnings = append(res.Warnings, fmt.Sprintf("remove old restores: %v", err))
	}
	return res
}

func (e *Engine) restore(
	ctx context.Context,
	req RestoreRequest,
	target string,
	sources []NamedSource,
	vars Vars,
) (Step, error) {
	if err := os.MkdirAll(target, 0o700); err != nil {
		return StepRestore, err
	}
	if err := e.Restic.Restore(ctx, req.SnapshotID, target, e.includes(sources)...); err != nil {
		return StepRestore, err
	}
	for _, s := range sources {
		if err := s.Source.VerifyRestore(ctx, e.restoreFor(req, target, s.Name)); err != nil {
			return StepVerifyRestore, fmt.Errorf("%s: %w", s.Name, err)
		}
	}
	if !req.InPlace {
		return "", nil
	}
	if err := RunHooks(ctx, e.Hooks.PreRestore, vars); err != nil {
		return StepInPlace, fmt.Errorf("pre_restore hook: %w", err)
	}
	for _, s := range sources {
		r := e.restoreFor(req, target, s.Name)
		if err := s.Source.PreRestore(ctx, r); err != nil {
			return StepInPlace, fmt.Errorf("%s: pre_restore: %w", s.Name, err)
		}
		if err := s.Source.PostRestore(ctx, r); err != nil {
			return StepInPlace, fmt.Errorf("%s: post_restore: %w", s.Name, err)
		}
	}
	if err := RunHooks(ctx, e.Hooks.PostRestore, vars); err != nil {
		return StepInPlace, fmt.Errorf("post_restore hook: %w", err)
	}
	return "", nil
}

func (e *Engine) selectSources(names []string) ([]NamedSource, error) {
	if len(names) == 0 {
		return e.Sources, nil
	}
	var out []NamedSource
	for _, name := range names {
		i := slices.IndexFunc(e.Sources, func(s NamedSource) bool { return s.Name == name })
		if i < 0 {
			return nil, fmt.Errorf("no source named %q", name)
		}
		out = append(out, e.Sources[i])
	}
	return out, nil
}

// Run IDs are UUIDv7, so restore folder names sort by time.
func (e *Engine) pruneRestores() error {
	entries, err := os.ReadDir(e.RestoreDir)
	if err != nil {
		return err
	}
	var dirs []string
	for _, entry := range entries {
		if entry.IsDir() {
			dirs = append(dirs, entry.Name())
		}
	}
	slices.Sort(dirs)
	keep := max(e.KeepRestores, 1)
	var errs []error
	for _, d := range dirs[:max(len(dirs)-keep, 0)] {
		errs = append(errs, os.RemoveAll(filepath.Join(e.RestoreDir, d)))
	}
	return errors.Join(errs...)
}

func (e *Engine) tags(runID string, extra []string) []string {
	tags := []string{"agent:" + e.Agent, "run:" + runID}
	for _, s := range e.Sources {
		tags = append(tags, "source:"+s.Name)
	}
	return append(tags, extra...)
}

// includes assumes a source without LivePaths backs up only its staging folder.
func (e *Engine) includes(sources []NamedSource) []string {
	paths := []string{e.manifestPath()}
	for _, s := range sources {
		if live, ok := s.Source.(LivePaths); ok {
			paths = append(paths, live.LivePaths()...)
		}
		paths = append(paths, e.stagingFor(s.Name))
	}
	return paths
}

func (e *Engine) manifestPath() string {
	return filepath.Join(e.StagingDir, ManifestFile)
}

func (e *Engine) stagingFor(source string) string {
	return filepath.Join(e.StagingDir, source)
}

func (e *Engine) backupFor(runID, source string) Backup {
	return Backup{RunID: runID, Staging: e.stagingFor(source)}
}

func (e *Engine) restoreFor(req RestoreRequest, target, source string) Restore {
	return Restore{
		RunID:      req.RunID,
		SnapshotID: req.SnapshotID,
		Restored:   target,
		Staging:    e.stagingFor(source),
		InPlace:    req.InPlace,
		Root:       e.Root,
	}
}

func resetDir(dir string) error {
	if err := os.RemoveAll(dir); err != nil {
		return err
	}
	return os.MkdirAll(dir, 0o700)
}

func Overlaps(a, b string) bool {
	a, b = filepath.Clean(a), filepath.Clean(b)
	within := func(child, parent string) bool {
		rel, err := filepath.Rel(parent, child)
		return err == nil && rel != ".." && !strings.HasPrefix(rel, "../")
	}
	return within(a, b) || within(b, a)
}
