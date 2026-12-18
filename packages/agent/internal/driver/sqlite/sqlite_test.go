package sqlite_test

import (
	"context"
	"database/sql"
	"os"
	"path/filepath"
	"testing"

	"gopkg.in/yaml.v3"

	"backuperrr/agent/internal/driver"
	"backuperrr/agent/internal/driver/sqlite"
	"backuperrr/agent/internal/lifecycle"
)

func newSource(t *testing.T, path string) lifecycle.Source {
	t.Helper()
	var node yaml.Node
	if err := yaml.Unmarshal([]byte("path: "+path), &node); err != nil {
		t.Fatal(err)
	}
	src, err := sqlite.New(func(v any) error { return driver.StrictDecode(&node, v) })
	if err != nil {
		t.Fatal(err)
	}
	return src
}

func createDB(t *testing.T, path string, wal bool) *sql.DB {
	t.Helper()
	dsn := "file:" + path
	if wal {
		dsn += "?_pragma=journal_mode(WAL)"
	}
	db, err := sql.Open("sqlite", dsn)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = db.ExecContext(
		context.Background(),
		`CREATE TABLE t (v TEXT); INSERT INTO t VALUES ('a')`,
	); err != nil {
		t.Fatal(err)
	}
	return db
}

func TestLiveDatabaseCopyVerifiesAndRestores(t *testing.T) {
	t.Parallel()
	ctx := t.Context()
	path := filepath.Join(t.TempDir(), "app.sqlite3")
	live := createDB(t, path, true)
	defer live.Close()

	src := newSource(t, path)
	b := lifecycle.Backup{RunID: "r", Staging: t.TempDir()}
	plan, err := src.PreBackup(ctx, b)
	if err != nil {
		t.Fatalf("PreBackup() error = %v", err)
	}
	if err = src.Verify(ctx, b, plan); err != nil {
		t.Fatalf("Verify() error = %v", err)
	}

	restored := t.TempDir()
	copyTo := filepath.Join(restored, plan.Paths[0])
	if err = os.MkdirAll(filepath.Dir(copyTo), 0o700); err != nil {
		t.Fatal(err)
	}
	data, _ := os.ReadFile(plan.Paths[0])
	if err = os.WriteFile(copyTo, data, 0o600); err != nil {
		t.Fatal(err)
	}
	r := lifecycle.Restore{RunID: "r2", SnapshotID: "s", Restored: restored, Staging: b.Staging, InPlace: false}
	if err = src.VerifyRestore(ctx, r); err != nil {
		t.Fatalf("VerifyRestore() error = %v", err)
	}
}

func TestStoppedDatabaseFallsBackToPlainCopy(t *testing.T) {
	t.Parallel()
	ctx := t.Context()
	dir := t.TempDir()
	path := filepath.Join(dir, "app.sqlite3")
	createDB(t, path, false).Close()
	if err := os.Chmod(dir, 0o500); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(dir, 0o700) })

	src := newSource(t, path)
	b := lifecycle.Backup{RunID: "r", Staging: t.TempDir()}
	plan, err := src.PreBackup(ctx, b)
	if err != nil {
		t.Fatalf("PreBackup() error = %v", err)
	}
	if err = src.Verify(ctx, b, plan); err != nil {
		t.Fatalf("Verify() error = %v", err)
	}
}

func TestCorruptCopyFailsVerify(t *testing.T) {
	t.Parallel()
	staging := t.TempDir()
	if err := os.WriteFile(filepath.Join(staging, "app.sqlite3"), []byte("not a database at all"), 0o600); err != nil {
		t.Fatal(err)
	}
	src := newSource(t, "/data/app.sqlite3")
	b := lifecycle.Backup{RunID: "r", Staging: staging}
	if err := src.Verify(t.Context(), b, lifecycle.Plan{Paths: nil, Excludes: nil, Tags: nil}); err == nil {
		t.Error("Verify() accepted a corrupt copy")
	}
}
