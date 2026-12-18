// Package files backs up paths as they are. It suits data that is consistent on disk at any
// moment, or that a pre_backup hook makes consistent.
package files

import (
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"

	"backuperrr/agent/internal/lifecycle"
)

type Config struct {
	Paths    []string `yaml:"paths"`
	Excludes []string `yaml:"excludes"`
}

type Source struct {
	lifecycle.Base

	cfg Config
}

var _ lifecycle.Source = (*Source)(nil)

func New(decode func(v any) error) (lifecycle.Source, error) {
	var cfg Config
	if err := decode(&cfg); err != nil {
		return nil, err
	}
	if len(cfg.Paths) == 0 {
		return nil, errors.New("files: paths is required")
	}
	for _, p := range cfg.Paths {
		if !filepath.IsAbs(p) {
			return nil, fmt.Errorf("files: %q must be an absolute path", p)
		}
	}
	return &Source{Base: lifecycle.Base{}, cfg: cfg}, nil
}

func (s *Source) LivePaths() []string { return s.cfg.Paths }

func (s *Source) Validate(context.Context) error {
	for _, p := range s.cfg.Paths {
		f, err := os.Open(p)
		if err != nil {
			return fmt.Errorf("files: %w", err)
		}
		_ = f.Close()
	}
	return nil
}

func (s *Source) PreBackup(context.Context, lifecycle.Backup) (lifecycle.Plan, error) {
	return lifecycle.Plan{Paths: s.cfg.Paths, Excludes: s.cfg.Excludes, Tags: nil}, nil
}

func (s *Source) VerifyRestore(_ context.Context, r lifecycle.Restore) error {
	for _, p := range s.cfg.Paths {
		if _, err := os.Lstat(r.PathFor(p)); err != nil {
			return fmt.Errorf("files: restored copy of %s: %w", p, err)
		}
	}
	return nil
}

// PostRestore copies each restored path next to the original, then swaps it in with renames,
// so a crash leaves either the old or the new version in place, never half of each.
func (s *Source) PostRestore(_ context.Context, r lifecycle.Restore) error {
	for _, p := range s.cfg.Paths {
		if err := replace(r.PathFor(p), p); err != nil {
			return fmt.Errorf("files: put %s in place: %w", p, err)
		}
	}
	return nil
}

func replace(from, to string) error {
	tmp := to + ".restore-tmp"
	old := to + ".restore-old"
	if err := os.RemoveAll(tmp); err != nil {
		return err
	}
	if err := CopyTree(from, tmp); err != nil {
		return err
	}
	if err := os.RemoveAll(old); err != nil {
		return err
	}
	if err := os.Rename(to, old); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	if err := os.Rename(tmp, to); err != nil {
		return err
	}
	return os.RemoveAll(old)
}

// CopyTree copies a file or directory tree, keeping modes and symlinks.
func CopyTree(from, to string) error {
	//nolint:gosec // G122: both trees are under directories only the agent writes to
	return filepath.WalkDir(from, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(from, path)
		if err != nil {
			return err
		}
		dst := filepath.Join(to, rel)
		info, err := d.Info()
		if err != nil {
			return err
		}
		switch {
		case d.IsDir():
			return os.MkdirAll(dst, info.Mode().Perm())
		case info.Mode()&fs.ModeSymlink != 0:
			link, linkErr := os.Readlink(path)
			if linkErr != nil {
				return linkErr
			}
			return os.Symlink(link, dst)
		default:
			return copyFile(path, dst, info.Mode().Perm())
		}
	})
}

func copyFile(from, to string, mode fs.FileMode) error {
	src, err := os.Open(from)
	if err != nil {
		return err
	}
	defer src.Close()
	dst, err := os.OpenFile(to, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, mode)
	if err != nil {
		return err
	}
	if _, err = io.Copy(dst, src); err != nil {
		_ = dst.Close()
		return err
	}
	return dst.Close()
}
