// Package lifecycle is the contract every source driver implements and the engine that runs
// backups and restores in a fixed order. Drivers only say how to make and check a consistent
// copy; scheduling, hooks, restic and reporting are the same for every source.
package lifecycle

import (
	"context"
	"path/filepath"
)

// Source is one thing an agent backs up. Embed Base and override only what you need.
type Source interface {
	// Validate runs at start-up and before every run: tools present, paths readable.
	Validate(ctx context.Context) error
	// PreBackup writes a consistent copy into b.Staging (if needed) and returns what restic reads.
	PreBackup(ctx context.Context, b Backup) (Plan, error)
	// Verify checks the prepared copy before upload.
	Verify(ctx context.Context, b Backup, p Plan) error
	// PostBackup always runs once PreBackup was called, with the outcome. Cleanup goes here.
	PostBackup(ctx context.Context, b Backup, o Outcome) error

	// PreRestore runs before anything is written to the live location (in-place only).
	PreRestore(ctx context.Context, r Restore) error
	// VerifyRestore checks the restored copy under r.Restored, e.g. integrity_check.
	VerifyRestore(ctx context.Context, r Restore) error
	// PostRestore puts r.Restored into the live location (in-place only).
	PostRestore(ctx context.Context, r Restore) error
}

// LivePaths is implemented by sources that read live data, so the agent can refuse a restore
// directory that overlaps it.
type LivePaths interface {
	LivePaths() []string
}

// Base has no-op implementations of every Source method.
type Base struct{}

func (Base) Validate(context.Context) error { return nil }
func (Base) PreBackup(context.Context, Backup) (Plan, error) {
	return Plan{Paths: nil, Excludes: nil, Tags: nil}, nil
}
func (Base) Verify(context.Context, Backup, Plan) error        { return nil }
func (Base) PostBackup(context.Context, Backup, Outcome) error { return nil }
func (Base) PreRestore(context.Context, Restore) error         { return nil }
func (Base) VerifyRestore(context.Context, Restore) error      { return nil }
func (Base) PostRestore(context.Context, Restore) error        { return nil }

type Backup struct {
	RunID string
	// Staging is <staging>/<source name>: a fixed path, emptied before and after each run, so
	// restic finds the parent snapshot and change counts stay meaningful.
	Staging string
}

type Plan struct {
	Paths, Excludes, Tags []string
}

type Outcome struct {
	OK         bool
	Err        error
	SnapshotID string
}

type Restore struct {
	RunID      string
	SnapshotID string
	// Restored is the root of this run's restore under the restore directory.
	Restored string
	// Staging is the source's staging path at backup time; staged copies are restored below it.
	Staging string
	InPlace bool
}

// PathFor maps an original absolute path to where restic restored it.
func (r Restore) PathFor(original string) string {
	return filepath.Join(r.Restored, original)
}
