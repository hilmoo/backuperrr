package sqlite

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"time"

	"modernc.org/sqlite"
	sqlite3 "modernc.org/sqlite/lib"

	"backuperrr/agent/internal/driver/files"
	"backuperrr/agent/internal/lifecycle"
)

type Config struct {
	Path string `yaml:"path"`
}

type Source struct {
	lifecycle.Base

	cfg Config
}

var (
	_ lifecycle.Source           = (*Source)(nil)
	_ lifecycle.RestoreDescriber = (*Source)(nil)
)

func New(decode func(v any) error) (lifecycle.Source, error) {
	var cfg Config
	if err := decode(&cfg); err != nil {
		return nil, err
	}
	if !filepath.IsAbs(cfg.Path) {
		return nil, fmt.Errorf("sqlite: path %q must be absolute", cfg.Path)
	}
	return &Source{Base: lifecycle.Base{}, cfg: cfg}, nil
}

func (s *Source) LivePaths() []string { return []string{s.cfg.Path} }

func (s *Source) Validate(context.Context) error {
	if _, err := os.Stat(s.cfg.Path); err != nil {
		return fmt.Errorf("sqlite: %w", err)
	}
	return nil
}

func (s *Source) PreBackup(ctx context.Context, b lifecycle.Backup) (lifecycle.Plan, error) {
	dst := s.copyIn(b.Staging)
	if err := Copy(ctx, s.cfg.Path, dst); err != nil {
		return lifecycle.Plan{}, err
	}
	return lifecycle.Plan{Paths: []string{dst}, Excludes: nil, Tags: nil}, nil
}

func (s *Source) Verify(ctx context.Context, b lifecycle.Backup, _ lifecycle.Plan) error {
	return IntegrityCheck(ctx, s.copyIn(b.Staging))
}

func (s *Source) VerifyRestore(ctx context.Context, r lifecycle.Restore) error {
	return IntegrityCheck(ctx, r.PathFor(s.copyIn(r.Staging)))
}

func (s *Source) PostRestore(_ context.Context, r lifecycle.Restore) error {
	live := r.LivePath(s.cfg.Path)
	//nolint:gosec // G301: parents of live paths must stay readable by the apps that own them
	if err := os.MkdirAll(filepath.Dir(live), 0o755); err != nil {
		return fmt.Errorf("sqlite: %w", err)
	}
	return SwapIn(r.PathFor(s.copyIn(r.Staging)), live)
}

func (s *Source) DescribeRestore(r lifecycle.Restore) []string {
	return []string{fmt.Sprintf("replace %s, remove its -wal and -shm", r.LivePath(s.cfg.Path))}
}

func (s *Source) copyIn(staging string) string {
	return filepath.Join(staging, filepath.Base(s.cfg.Path))
}

// Copy writes a consistent copy of the database src to dst, replacing dst. It falls back to a
// plain copy because SQLite cannot open a database read-only once a stopped app removed its WAL.
// The plain copy is rejected if a WAL file appears meanwhile.
func Copy(ctx context.Context, src, dst string) error {
	if err := onlineBackup(ctx, src, dst); err != nil {
		if fallbackErr := plainCopy(src, dst); fallbackErr != nil {
			return fmt.Errorf("sqlite: online backup: %w; plain copy: %w", err, fallbackErr)
		}
	}
	return nil
}

// SwapIn replaces the database live with a copy of from and removes live's -wal and -shm, which
// SQLite would otherwise replay into the restored file. The parent of live must exist.
func SwapIn(from, live string) error {
	tmp := live + ".restore-tmp"
	if err := os.RemoveAll(tmp); err != nil {
		return fmt.Errorf("sqlite: %w", err)
	}
	if err := files.CopyTree(from, tmp); err != nil {
		return fmt.Errorf("sqlite: %w", err)
	}
	for _, suffix := range []string{"-wal", "-shm"} {
		if err := os.Remove(live + suffix); err != nil && !errors.Is(err, fs.ErrNotExist) {
			return fmt.Errorf("sqlite: %w", err)
		}
	}
	if err := os.Rename(tmp, live); err != nil {
		return fmt.Errorf("sqlite: %w", err)
	}
	return nil
}

func onlineBackup(ctx context.Context, src, dst string) error {
	_ = os.Remove(dst)
	db, err := sql.Open("sqlite", "file:"+src+"?mode=ro")
	if err != nil {
		return err
	}
	defer db.Close()

	conn, err := db.Conn(ctx)
	if err != nil {
		return err
	}
	defer conn.Close()

	return conn.Raw(func(driverConn any) error {
		b, ok := driverConn.(interface {
			NewBackup(dstURI string) (*sqlite.Backup, error)
		})
		if !ok {
			return errors.New("sqlite driver has no backup API")
		}
		bck, bErr := b.NewBackup(dst)
		if bErr != nil {
			return fmt.Errorf("start backup: %w", bErr)
		}
		if bErr = stepRetryingBusy(ctx, bck); bErr != nil {
			_ = bck.Finish()
			return fmt.Errorf("backup step: %w", bErr)
		}
		return bck.Finish()
	})
}

const (
	busyRetryFor   = 30 * time.Second
	busyRetryPause = 50 * time.Millisecond
	primaryRCMask  = 0xff
)

// stepRetryingBusy copies every page. SQLite reports BUSY or LOCKED from a step while a writer
// holds the database, and documents both as safe to retry.
func stepRetryingBusy(ctx context.Context, bck *sqlite.Backup) error {
	deadline := time.Now().Add(busyRetryFor)
	for {
		more, err := bck.Step(-1)
		if err == nil && !more {
			return nil
		}
		if err != nil && (!isBusy(err) || time.Now().After(deadline)) {
			return err
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(busyRetryPause):
		}
	}
}

func isBusy(err error) bool {
	var se *sqlite.Error
	if !errors.As(err, &se) {
		return false
	}
	primary := se.Code() & primaryRCMask
	return primary == sqlite3.SQLITE_BUSY || primary == sqlite3.SQLITE_LOCKED
}

func plainCopy(src, dst string) error {
	if walExists(src) {
		return errors.New("database has a WAL file; it is in use but cannot be opened read-only")
	}
	_ = os.Remove(dst)
	if err := files.CopyTree(src, dst); err != nil {
		return err
	}
	if walExists(src) {
		return errors.New("a WAL file appeared during the copy; the app wrote to the database")
	}
	return nil
}

func walExists(db string) bool {
	_, err := os.Stat(db + "-wal")
	return err == nil
}

func IntegrityCheck(ctx context.Context, path string) error {
	db, err := sql.Open("sqlite", "file:"+path+"?mode=ro")
	if err != nil {
		return fmt.Errorf("sqlite: open copy: %w", err)
	}
	defer db.Close()
	var result string
	if err = db.QueryRowContext(ctx, "PRAGMA integrity_check").Scan(&result); err != nil {
		return fmt.Errorf("sqlite: integrity_check: %w", err)
	}
	if result != "ok" {
		return fmt.Errorf("sqlite: integrity_check: %s", result)
	}
	return nil
}
