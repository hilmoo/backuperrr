package vaultwarden_test

import (
	"context"
	"database/sql"
	"os"
	"path/filepath"
	"testing"

	"backuperrr/agent/internal/driver/vaultwarden"
)

func TestPrepareAndVerifyLiveDatabase(t *testing.T) {
	t.Parallel()
	ctx := context.Background()

	data := t.TempDir()
	live, err := sql.Open("sqlite", "file:"+filepath.Join(data, "db.sqlite3")+"?_pragma=journal_mode(WAL)")
	if err != nil {
		t.Fatal(err)
	}
	defer live.Close()
	if _, err = live.ExecContext(ctx, `CREATE TABLE ciphers (id TEXT); INSERT INTO ciphers VALUES ('a')`); err != nil {
		t.Fatal(err)
	}
	if err = os.Mkdir(filepath.Join(data, "attachments"), 0o700); err != nil {
		t.Fatal(err)
	}

	d := vaultwarden.Driver{DataDir: data}
	plan, err := d.Prepare(ctx, t.TempDir())
	if err != nil {
		t.Fatalf("Prepare() error = %v", err)
	}
	if len(plan.Paths) != 2 {
		t.Fatalf("plan paths = %v, want the db copy and attachments", plan.Paths)
	}
	if err = d.Verify(ctx, plan); err != nil {
		t.Fatalf("Verify() error = %v", err)
	}
}
