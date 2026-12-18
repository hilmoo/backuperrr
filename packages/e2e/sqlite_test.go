//go:build e2e

package e2e_test

import (
	"database/sql"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	_ "modernc.org/sqlite"

	modelsv1 "proto/models/v1"

	"backuperrr/e2e/harness"
)

const (
	sqliteSource = `  - name: db
    driver: sqlite
    sqlite: { path: /data/app.sqlite3 }
`
	sqliteLive    = "/data/app.sqlite3"
	sqliteStaging = "/staging/db/app.sqlite3"
)

func seedItems() []string { return []string{"apple", "banana", "cherry"} }

// walDatabase builds app.sqlite3 in WAL mode with seedItems. Closing it removes -wal and -shm,
// like an app that stopped cleanly.
func walDatabase(t *testing.T) []byte {
	t.Helper()
	file := filepath.Join(t.TempDir(), "app.sqlite3")
	db, err := sql.Open("sqlite", "file:"+file)
	if err != nil {
		t.Fatal(err)
	}
	stmts := []string{
		"PRAGMA journal_mode=WAL",
		"CREATE TABLE items (id INTEGER PRIMARY KEY, name TEXT NOT NULL)",
	}
	for _, name := range seedItems() {
		stmts = append(stmts, "INSERT INTO items (name) VALUES ('"+name+"')")
	}
	for _, s := range stmts {
		if _, err = db.ExecContext(t.Context(), s); err != nil {
			t.Fatalf("%s: %v", s, err)
		}
	}
	if err = db.Close(); err != nil {
		t.Fatal(err)
	}
	b, err := os.ReadFile(file)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

// sqliteItems opens a copy of a database and returns its items after an integrity check.
func sqliteItems(t *testing.T, content []byte) []string {
	t.Helper()
	file := filepath.Join(t.TempDir(), "copy.sqlite3")
	if err := os.WriteFile(file, content, 0o600); err != nil {
		t.Fatal(err)
	}
	db, err := sql.Open("sqlite", "file:"+file+"?mode=ro")
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	var check string
	if err = db.QueryRowContext(t.Context(), "PRAGMA integrity_check").Scan(&check); err != nil || check != "ok" {
		t.Fatalf("integrity_check = %q, %v", check, err)
	}
	rows, err := db.QueryContext(t.Context(), "SELECT name FROM items ORDER BY id")
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	var names []string
	for rows.Next() {
		var n string
		if err = rows.Scan(&n); err != nil {
			t.Fatal(err)
		}
		names = append(names, n)
	}
	if err = rows.Err(); err != nil {
		t.Fatal(err)
	}
	return names
}

func assertSeedItems(t *testing.T, what string, content []byte) {
	t.Helper()
	if got := sqliteItems(t, content); !slices.Equal(got, seedItems()) {
		t.Errorf("%s items = %q, want %q", what, got, seedItems())
	}
}

// sqlite3 runs SQL against the database in vol with the sqlite3 CLI as the app's user.
func sqlite3(t *testing.T, vol, statement string) {
	t.Helper()
	stack.Script(t, harness.ContainerSpec{
		Image: harness.SQLiteWriterImage(), Entrypoint: nil, Cmd: nil, Env: nil,
		Mounts: []harness.Mount{{Volume: vol, Target: "/data", ReadOnly: false}},
		User:   "", Aliases: nil, ExposedPorts: nil, WaitFor: nil,
	}, "sqlite3 -cmd '.timeout 5000' "+sqliteLive+" \""+statement+"\"")
}

func newSQLiteAgent(t *testing.T, readOnly bool, seed harness.Seed) (*harness.Agent, string) {
	t.Helper()
	vol := stack.NewVolume(t, "sqlite")
	stack.SeedVolume(t, vol, seed)
	return stack.NewAgent(t, harness.AgentSpec{
		Image:  harness.AgentImage(),
		Config: agentYAML(sqliteSource),
		Env:    nil,
		Mounts: []harness.Mount{{Volume: vol, Target: "/data", ReadOnly: readOnly}},
	}), vol
}

func dbSeed(t *testing.T) harness.Seed {
	t.Helper()
	return harness.Seed{
		Files:  []harness.File{{Path: "app.sqlite3", Content: walDatabase(t), Mode: plainMode}},
		Script: "",
	}
}

func TestSQLite(t *testing.T) {
	t.Parallel()
	a, vol := newSQLiteAgent(t, false, dbSeed(t))
	var snap *modelsv1.SnapshotModelBase

	inOrder(t,
		step{"backup and UI restore", func(t *testing.T) {
			snap = a.WaitSnapshot(t, a.RunNowAndWait(t))
			restore := a.RestoreAndWait(t, snap.GetSnapshotId())
			assertSeedItems(t, "restored copy", a.ReadFile(t, path.Join(restore.GetRestorePath(), sqliteStaging)))
		}},
		step{"live writer", func(t *testing.T) {
			stack.Start(t, harness.ContainerSpec{
				Image: harness.SQLiteWriterImage(), Entrypoint: nil, Cmd: []string{sqliteLive}, Env: nil,
				Mounts: []harness.Mount{{Volume: vol, Target: "/data", ReadOnly: false}},
				User:   "", Aliases: nil, ExposedPorts: nil, WaitFor: nil,
			})
			harness.Until(t, harness.RunTimeout, "the writer to open the WAL", func() (bool, error) {
				code, _ := a.ExecCode(t, "test", "-f", sqliteLive+"-wal")
				return code == 0, nil
			})
			restore := a.RestoreAndWait(t, a.WaitSnapshot(t, a.RunNowAndWait(t)).GetSnapshotId())
			got := sqliteItems(t, a.ReadFile(t, path.Join(restore.GetRestorePath(), sqliteStaging)))
			if len(got) < len(seedItems()) || !slices.Equal(got[:len(seedItems())], seedItems()) {
				t.Errorf("restored items = %q, want the seed followed by live rows", got)
			}
		}},
		step{"in-place", func(t *testing.T) {
			sqlite3(t, vol, "DROP TABLE items")
			a.Exec(t, "sh", "-c", "echo stale > "+sqliteLive+"-wal && echo stale > "+sqliteLive+"-shm")
			if code, out := a.InPlaceRestore(t, snap.GetSnapshotId()); code != 0 {
				t.Fatalf("in-place restore exited %d:\n%s", code, out)
			}
			assertSeedItems(t, "live database", a.ReadFile(t, sqliteLive))
			live := a.Tree(t, "/data")
			for _, leftover := range []string{"app.sqlite3-wal", "app.sqlite3-shm"} {
				if _, ok := live[leftover]; ok {
					t.Errorf("in-place restore left %s", leftover)
				}
			}
			assertNoSwapLeftovers(t, live, "app.sqlite3")
		}},
		step{"recover", func(t *testing.T) {
			rec := a.Recover(t, harness.RecoverSpec{
				Snapshot: snap.GetSnapshotId(), Root: "/clean", Env: nil, Args: nil, Mounts: nil, User: "", Yes: true,
			})
			if rec.Code != 0 {
				t.Fatalf("recover exited %d:\n%s", rec.Code, rec.Output)
			}
			b, err := harness.ReadFile(t.Context(), rec.Container, "/clean"+sqliteLive)
			if err != nil {
				t.Fatal(err)
			}
			assertSeedItems(t, "recovered database", b)
		}},
	)
}

func TestSQLiteReadOnly(t *testing.T) {
	t.Parallel()
	a, vol := newSQLiteAgent(t, true, dbSeed(t))

	inOrder(t,
		step{"stopped app falls back to a plain copy", func(t *testing.T) {
			restore := a.RestoreAndWait(t, a.WaitSnapshot(t, a.RunNowAndWait(t)).GetSnapshotId())
			assertSeedItems(t, "restored copy", a.ReadFile(t, path.Join(restore.GetRestorePath(), sqliteStaging)))
		}},
		step{"failure: leftover WAL", func(t *testing.T) {
			stack.SeedVolume(t, vol, harness.Seed{Files: nil, Script: "echo leftover > app.sqlite3-wal"})
			run := a.RunNowExpectFailure(t)
			if !strings.Contains(run.GetError(), "WAL") {
				t.Errorf("error %q does not name the WAL", run.GetError())
			}
		}},
	)
}

func TestSQLiteFailures(t *testing.T) {
	t.Parallel()
	a, vol := newSQLiteAgent(t, false, dbSeed(t))

	inOrder(t,
		step{"missing file", func(t *testing.T) {
			stack.SeedVolume(t, vol, harness.Seed{Files: nil, Script: "rm app.sqlite3"})
			run := a.RunNowExpectFailure(t)
			if run.GetFailedStep() != modelsv1.DbSchemaRunFailedStep_DB_SCHEMA_RUN_FAILED_STEP_VALIDATE {
				t.Errorf("failed at %s, want validate: %s", run.GetFailedStep(), run.GetError())
			}
		}},
		step{"corrupt file", func(t *testing.T) {
			stack.SeedVolume(t, vol, harness.Seed{Files: nil, Script: "head -c 8192 /dev/urandom > app.sqlite3"})
			run := a.RunNowExpectFailure(t)
			if run.GetFailedStep() != modelsv1.DbSchemaRunFailedStep_DB_SCHEMA_RUN_FAILED_STEP_VERIFY {
				t.Errorf("failed at %s, want verify: %s", run.GetFailedStep(), run.GetError())
			}
		}},
	)
}
