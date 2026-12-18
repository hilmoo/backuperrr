package lifecycle

import (
	"context"
	"path/filepath"
)

// Source is one thing an agent backs up. Embed Base for the methods a driver does not need.
type Source interface {
	Validate(ctx context.Context) error
	PreBackup(ctx context.Context, b Backup) (Plan, error)
	Verify(ctx context.Context, b Backup, p Plan) error
	// PostBackup runs once PreBackup was called, whatever the outcome.
	PostBackup(ctx context.Context, b Backup, o Outcome) error

	// PreRestore and PostRestore run for in-place restores only.
	PreRestore(ctx context.Context, r Restore) error
	VerifyRestore(ctx context.Context, r Restore) error
	PostRestore(ctx context.Context, r Restore) error
}

type LivePaths interface {
	LivePaths() []string
}

// RestoreDescriber says, one line per action, what an in-place restore will change. Nothing runs.
type RestoreDescriber interface {
	DescribeRestore(r Restore) []string
}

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
	// Staging is the same path on every run and starts empty.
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
	Restored   string
	// Staging is the source's staging path at backup time; its restored copy is PathFor(Staging).
	Staging string
	InPlace bool
	// Root prefixes every live path an in-place restore writes to; empty means the paths as configured.
	Root string
}

func (r Restore) PathFor(original string) string {
	return filepath.Join(r.Restored, original)
}

func (r Restore) LivePath(p string) string {
	if r.Root == "" {
		return p
	}
	return filepath.Join(r.Root, p)
}
