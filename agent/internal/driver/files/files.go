// Package files is the default driver for apps with no database: it backs up paths as they are.
package files

import (
	"context"
	"fmt"
	"os"

	"backuperrr/agent/internal/driver"
)

type Driver struct {
	Paths    []string
	Excludes []string
}

var _ driver.Driver = (*Driver)(nil)

func (d Driver) Prepare(_ context.Context, _ string) (driver.Plan, error) {
	if len(d.Paths) == 0 {
		return driver.Plan{}, fmt.Errorf("files: no paths configured")
	}
	return driver.Plan{Paths: d.Paths, Excludes: d.Excludes, Tags: []string{"driver:files"}}, nil
}

func (d Driver) Verify(_ context.Context, p driver.Plan) error {
	for _, path := range p.Paths {
		if _, err := os.Stat(path); err != nil {
			return fmt.Errorf("files: %w", err)
		}
	}
	return nil
}

func (d Driver) Restore(_ context.Context, _, _ string) error {
	// TODO: copy restored paths into target for the restore Job.
	return driver.ErrNotImplemented
}
