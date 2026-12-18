package jobs

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"math/rand/v2"
	"os"
	"path/filepath"

	"backuperrr/pkg/restic"
	"backuperrr/worker/internal/board"
)

const percent = 100

// Drill restores each repo's latest snapshot into scratch space and compares what came back
// with what restic says the snapshot holds. Large snapshots restore a random sample of files.
func (j *Jobs) Drill(ctx context.Context) {
	j.mu.Lock()
	defer j.mu.Unlock()

	targets, err := j.targets(ctx)
	if err != nil {
		j.Logger.ErrorContext(ctx, "drill: list repos", "error", err)
		return
	}
	for _, t := range targets {
		if err = j.drill(ctx, t); err != nil {
			j.Board.Open(t.Name, board.CheckFailed, "restore drill: "+err.Error())
			continue
		}
		j.Logger.InfoContext(ctx, "restore drill passed", "repo", t.Name)
	}
}

func (j *Jobs) drill(ctx context.Context, t Target) error {
	r := j.runner(t.Env)
	snaps, err := r.Snapshots(ctx)
	if err != nil || len(snaps) == 0 {
		return err
	}
	scratch := filepath.Join(j.Scratch, "drill", t.Name)
	if err = os.RemoveAll(scratch); err != nil {
		return err
	}
	defer os.RemoveAll(scratch)

	stats, err := r.RestoreSize(ctx, "latest")
	if err != nil {
		return err
	}
	if stats.TotalSize <= j.Config.Drill.FullRestoreMaxBytes {
		return j.fullDrill(ctx, r, scratch, stats)
	}
	return j.sampleDrill(ctx, r, scratch)
}

func (j *Jobs) fullDrill(ctx context.Context, r restic.Runner, scratch string, want restic.Stats) error {
	if err := r.Restore(ctx, "latest", scratch); err != nil {
		return err
	}
	nodes, size, err := countNodes(scratch)
	if err != nil {
		return err
	}
	if nodes != want.TotalFileCount || size != want.TotalSize {
		return fmt.Errorf("restored %d entries, %d bytes; the snapshot has %d entries, %d bytes",
			nodes, size, want.TotalFileCount, want.TotalSize)
	}
	return nil
}

func (j *Jobs) sampleDrill(ctx context.Context, r restic.Runner, scratch string) error {
	nodes, err := r.Ls(ctx, "latest")
	if err != nil {
		return err
	}
	var sample []restic.Node
	for _, n := range nodes {
		if n.Type == "file" &&
			rand.IntN(percent) < j.Config.Drill.SamplePercent { //nolint:gosec // sampling, not security
			sample = append(sample, n)
		}
	}
	if len(sample) == 0 {
		return nil
	}
	includes := make([]string, 0, len(sample))
	for _, n := range sample {
		includes = append(includes, n.Path)
	}
	if err = r.Restore(ctx, "latest", scratch, includes...); err != nil {
		return err
	}
	for _, n := range sample {
		info, statErr := os.Stat(filepath.Join(scratch, n.Path))
		if statErr != nil {
			return fmt.Errorf("sampled file %s: %w", n.Path, statErr)
		}
		if info.Size() != n.Size {
			return fmt.Errorf("sampled file %s restored with %d bytes, want %d", n.Path, info.Size(), n.Size)
		}
	}
	return nil
}

// countNodes counts what restic's restore-size mode counts: every file, directory and link below
// root, and the bytes of regular files.
func countNodes(root string) (int64, int64, error) {
	var nodes, size int64
	err := filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if path == root {
			return nil
		}
		nodes++
		if d.Type().IsRegular() {
			info, infoErr := d.Info()
			if infoErr != nil {
				return infoErr
			}
			size += info.Size()
		}
		return nil
	})
	if errors.Is(err, fs.ErrNotExist) {
		return 0, 0, nil
	}
	return nodes, size, err
}
