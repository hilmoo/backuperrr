package agent_test

import (
	"context"
	"database/sql"
	"log/slog"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"

	"backuperrr/agent/internal/agent"
	"backuperrr/agent/internal/config"
	"backuperrr/agent/internal/driver"
	"backuperrr/agent/internal/driver/files"
	"backuperrr/agent/internal/driver/sqlite"
	"backuperrr/agent/internal/lifecycle"
	"backuperrr/agent/internal/localconfig"
	"backuperrr/agent/internal/manifest"
	"backuperrr/agent/internal/state"
	"backuperrr/pkg/restic"
)

func TestBackupAndRestoreWithRealRestic(t *testing.T) {
	t.Parallel()
	if _, err := exec.LookPath("restic"); err != nil {
		t.Skip("restic not installed")
	}
	ctx := t.Context()
	root := t.TempDir()
	data := filepath.Join(root, "data")
	mustWrite(t, filepath.Join(data, "uploads", "a.txt"), "hello")
	db, err := sql.Open("sqlite", "file:"+filepath.Join(data, "app.sqlite3")+"?_pragma=journal_mode(WAL)")
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if _, err = db.ExecContext(ctx, `CREATE TABLE t (v TEXT); INSERT INTO t VALUES ('a')`); err != nil {
		t.Fatal(err)
	}

	repoEnv := []string{
		"RESTIC_REPOSITORY=" + filepath.Join(root, "repo"),
		"RESTIC_PASSWORD=test",
		"RESTIC_CACHE_DIR=" + filepath.Join(root, "cache"),
	}
	if err = (restic.Runner{Binary: "", Env: repoEnv, RetryLock: 0}).Init(ctx); err != nil {
		t.Fatal(err)
	}

	yamlCfg := "schedule: '@hourly'\nrestore_dir: " + filepath.Join(root, "restore") + "\nsources:\n" +
		"  - {name: db, driver: sqlite, sqlite: {path: " + filepath.Join(data, "app.sqlite3") + "}}\n" +
		"  - {name: uploads, driver: files, files: {paths: [" + filepath.Join(data, "uploads") + "]}}\n"
	local, err := localconfig.Parse([]byte(yamlCfg), driver.Registry{"files": files.New, "sqlite": sqlite.New})
	if err != nil {
		t.Fatal(err)
	}
	st, err := state.Open(filepath.Join(root, "state"))
	if err != nil {
		t.Fatal(err)
	}
	rt := &agent.Runtime{
		Env: config.Config{
			StagingDir: filepath.Join(root, "staging"), ResticBinary: "restic", RetryLock: time.Minute,
		},
		Local:   local,
		State:   st,
		Logger:  slog.New(slog.DiscardHandler),
		Version: "test",
	}
	repo := agent.Repo{Agent: "dev", Env: repoEnv}

	first := backup(ctx, t, rt, repo)
	m, err := (restic.Runner{Binary: "", Env: repoEnv, RetryLock: 0}).Dump(
		ctx, first.SnapshotID, filepath.Join(root, "staging", manifest.FileName))
	if err != nil {
		t.Fatalf("Dump(manifest) error = %v", err)
	}
	if decoded, decodeErr := manifest.Decode(
		m,
	); decodeErr != nil || decoded.Agent != "dev" ||
		len(decoded.Sources) != 2 {
		t.Errorf("manifest = %+v, %v", decoded, decodeErr)
	}
	second := backup(ctx, t, rt, repo)
	if second.FilesNew != 0 || second.FilesChanged > 2 {
		t.Errorf(
			"second backup saw %d new and %d changed files, want 0 new and only the database copy and manifest changed",
			second.FilesNew,
			second.FilesChanged,
		)
	}

	report, err := rt.Restore(ctx, repo, lifecycle.RestoreRequest{
		RunID: "", SnapshotID: first.SnapshotID, InPlace: false, Sources: nil,
	}, agent.TriggerManual, "cmd-1")
	if err != nil || report.Status != "ok" {
		t.Fatalf("Restore() = %+v, %v", report, err)
	}
	if b, readErr := os.ReadFile(filepath.Join(report.RestorePath, data, "uploads", "a.txt")); readErr != nil ||
		string(b) != "hello" {
		t.Errorf("restored file = %q, %v", b, readErr)
	}
	queued, _ := st.Pending()
	if len(queued) != 3 || queued[2].Kind != "restore" || queued[2].CommandID != "cmd-1" {
		t.Errorf("queued reports = %+v, want 2 backups and the restore", queued)
	}
}

func backup(ctx context.Context, t *testing.T, rt *agent.Runtime, repo agent.Repo) state.RunReport {
	t.Helper()
	r, err := rt.Backup(ctx, repo, agent.TriggerSchedule, "")
	if err != nil || r.Status != "ok" {
		t.Fatalf("Backup() = %+v, %v", r, err)
	}
	return r
}

func mustWrite(t *testing.T, path, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
}
