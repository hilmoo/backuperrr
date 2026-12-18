// Package vaultwarden backs up a Vaultwarden data folder following its backup guide: a
// consistent copy of db.sqlite3 first, then attachments/, sends/, config.json and rsa_key*.
package vaultwarden

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"os"
	"path/filepath"

	"modernc.org/sqlite"

	"backuperrr/agent/internal/driver"
)

const dbFile = "db.sqlite3"

type Driver struct {
	DataDir string
}

var _ driver.Driver = (*Driver)(nil)

// Prepare copies the database into staging with SQLite's online backup API, then returns the
// staging copy plus the folders that are safe to read live. Copying the database first means
// a file added afterwards is harmless, while a row without its file cannot happen.
func (d Driver) Prepare(ctx context.Context, staging string) (driver.Plan, error) {
	dst := filepath.Join(staging, dbFile)
	if err := os.MkdirAll(staging, 0o700); err != nil {
		return driver.Plan{}, fmt.Errorf("vaultwarden: staging: %w", err)
	}
	if err := backupSQLite(ctx, filepath.Join(d.DataDir, dbFile), dst); err != nil {
		// TODO: when Vaultwarden is stopped and removed its WAL, the read-only open fails;
		// copy db.sqlite3 as a plain file and confirm no -wal file appeared.
		return driver.Plan{}, err
	}
	return driver.Plan{
		Paths:    append([]string{dst}, d.liveFiles()...),
		Excludes: []string{filepath.Join(d.DataDir, "icon_cache")},
		Tags:     []string{"driver:vaultwarden"},
	}, nil
}

func (d Driver) Verify(ctx context.Context, p driver.Plan) error {
	if len(p.Paths) == 0 {
		return errors.New("vaultwarden: empty plan")
	}
	return integrityCheck(ctx, p.Paths[0])
}

func (d Driver) Restore(_ context.Context, _, _ string) error {
	// TODO: restore to a temp folder, run integrity_check, move into place and delete any
	// leftover db.sqlite3-wal and db.sqlite3-shm.
	return driver.ErrNotImplemented
}

func (d Driver) liveFiles() []string {
	var paths []string
	for _, name := range []string{"attachments", "sends", "config.json"} {
		p := filepath.Join(d.DataDir, name)
		if _, err := os.Stat(p); err == nil {
			paths = append(paths, p)
		}
	}
	keys, _ := filepath.Glob(filepath.Join(d.DataDir, "rsa_key*"))
	return append(paths, keys...)
}

func backupSQLite(ctx context.Context, src, dst string) error {
	_ = os.Remove(dst)
	db, err := sql.Open("sqlite", "file:"+src+"?mode=ro")
	if err != nil {
		return fmt.Errorf("vaultwarden: open %s: %w", src, err)
	}
	defer db.Close()

	conn, err := db.Conn(ctx)
	if err != nil {
		return fmt.Errorf("vaultwarden: open %s: %w", src, err)
	}
	defer conn.Close()

	return conn.Raw(func(driverConn any) error {
		b, ok := driverConn.(interface {
			NewBackup(dstURI string) (*sqlite.Backup, error)
		})
		if !ok {
			return errors.New("vaultwarden: sqlite driver has no backup API")
		}
		bck, backupErr := b.NewBackup(dst)
		if backupErr != nil {
			return fmt.Errorf("vaultwarden: start backup: %w", backupErr)
		}
		for more := true; more; {
			if more, backupErr = bck.Step(-1); backupErr != nil {
				_ = bck.Finish()
				return fmt.Errorf("vaultwarden: backup step: %w", backupErr)
			}
		}
		return bck.Finish()
	})
}

func integrityCheck(ctx context.Context, path string) error {
	db, err := sql.Open("sqlite", "file:"+path+"?mode=ro")
	if err != nil {
		return fmt.Errorf("vaultwarden: open copy: %w", err)
	}
	defer db.Close()
	var result string
	if err = db.QueryRowContext(ctx, "PRAGMA integrity_check").Scan(&result); err != nil {
		return fmt.Errorf("vaultwarden: integrity_check: %w", err)
	}
	if result != "ok" {
		return fmt.Errorf("vaultwarden: integrity_check: %s", result)
	}
	return nil
}
