// Package driver defines the app-specific part of the agent. Scheduling, sync, restic calls,
// locking and reporting live in the agent core and are the same for every app.
package driver

import (
	"context"
	"errors"
)

var ErrNotImplemented = errors.New("driver: not implemented")

type Driver interface {
	// Prepare writes a consistent copy to staging and returns what restic should read.
	Prepare(ctx context.Context, staging string) (Plan, error)
	// Verify checks the prepared copy before upload, e.g. PRAGMA integrity_check.
	Verify(ctx context.Context, p Plan) error
	// Restore puts restored files back in place. Used only by the restore Job.
	Restore(ctx context.Context, from, target string) error
}

type Plan struct {
	// Paths are the staging folder plus live folders that are safe to read.
	Paths    []string
	Excludes []string
	Tags     []string
}
