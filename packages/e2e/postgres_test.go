//go:build e2e

package e2e_test

import (
	"context"
	"fmt"
	"path"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	tc "github.com/testcontainers/testcontainers-go"
	"github.com/testcontainers/testcontainers-go/wait"

	modelsv1 "proto/models/v1"

	"backuperrr/e2e/harness"
)

const (
	postgresPort   = "5432/tcp"
	postgresUser   = "app"
	postgresDB     = "app"
	postgresSource = `  - name: db
    driver: postgres
    postgres:
      host: ${PGHOST}
      user: app
      database: app
      password: ${PGPASSWORD}
`
	postgresDump     = "/staging/db/database.dump"
	postgresManifest = "/staging/.backuperrr-manifest.json"
	pgReadyLogs      = 2
	passwordBytes    = 12
)

type postgresServer struct {
	Alias     string
	Password  string
	Container *tc.DockerContainer
}

func startPostgres(t *testing.T, image, alias string) postgresServer {
	t.Helper()
	pw := randomPassword(t)
	c := stack.Start(t, harness.ContainerSpec{
		Image: image, Entrypoint: nil, Cmd: nil, Mounts: nil, User: "",
		Env: map[string]string{
			"POSTGRES_USER": postgresUser, "POSTGRES_PASSWORD": pw, "POSTGRES_DB": postgresDB,
		},
		Aliases:      []string{alias},
		ExposedPorts: []string{postgresPort},
		WaitFor: wait.ForAll(
			wait.ForLog("database system is ready to accept connections").WithOccurrence(pgReadyLogs),
			wait.ForListeningPort(postgresPort),
		),
	})
	return postgresServer{Alias: alias, Password: pw, Container: c}
}

func (p postgresServer) connect(t *testing.T) *pgx.Conn {
	t.Helper()
	host, err := p.Container.PortEndpoint(t.Context(), postgresPort, "")
	if err != nil {
		t.Fatal(err)
	}
	conn, err := pgx.Connect(t.Context(),
		fmt.Sprintf("postgres://%s:%s@%s/%s?sslmode=disable", postgresUser, p.Password, host, postgresDB))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = conn.Close(context.WithoutCancel(t.Context())) })
	return conn
}

func (p postgresServer) exec(t *testing.T, sql string) {
	t.Helper()
	if _, err := p.connect(t).Exec(t.Context(), sql); err != nil {
		t.Fatalf("%s: %v", sql, err)
	}
}

func (p postgresServer) items(t *testing.T) []string {
	t.Helper()
	rows, err := p.connect(t).Query(t.Context(), "SELECT name FROM items ORDER BY id")
	if err != nil {
		t.Fatal(err)
	}
	names, err := pgx.CollectRows(rows, pgx.RowTo[string])
	if err != nil {
		t.Fatal(err)
	}
	return names
}

func (p postgresServer) tableExists(t *testing.T, table string) bool {
	t.Helper()
	var exists bool
	if err := p.connect(t).QueryRow(t.Context(),
		"SELECT to_regclass($1) IS NOT NULL", "public."+table).Scan(&exists); err != nil {
		t.Fatal(err)
	}
	return exists
}

func (p postgresServer) assertSeed(t *testing.T, what string) {
	t.Helper()
	if got := p.items(t); !slices.Equal(got, seedItems()) {
		t.Errorf("%s items = %q, want %q", what, got, seedItems())
	}
	if !p.tableExists(t, "notes") {
		t.Errorf("%s has no notes table", what)
	}
}

func (p postgresServer) seed(t *testing.T) {
	t.Helper()
	p.exec(t, "CREATE TABLE items (id serial PRIMARY KEY, name text NOT NULL); "+
		"CREATE TABLE notes (body text NOT NULL); INSERT INTO notes VALUES ('kept')")
	for _, name := range seedItems() {
		p.exec(t, "INSERT INTO items (name) VALUES ('"+name+"')")
	}
}

func postgresAgent(t *testing.T, pg postgresServer, sources string) *harness.Agent {
	t.Helper()
	return stack.NewAgent(t, harness.AgentSpec{
		Image:  harness.AgentPostgresImage(),
		Config: agentYAML(sources),
		Env:    map[string]string{"PGHOST": pg.Alias, "PGPASSWORD": pg.Password},
		Mounts: nil,
	})
}

func TestPostgres(t *testing.T) {
	t.Parallel()
	for _, image := range []string{harness.PostgresOldest, harness.PostgresNewest} {
		t.Run(image, func(t *testing.T) {
			t.Parallel()
			testPostgres(t, image)
		})
	}
}

func testPostgres(t *testing.T, image string) {
	t.Helper()
	pg := startPostgres(t, image, "pg-"+randomPassword(t)[:8])
	pg.seed(t)
	a := postgresAgent(t, pg, postgresSource)
	var snap *modelsv1.SnapshotModelBase
	var restorePath string

	inOrder(t,
		step{"backup and UI restore", func(t *testing.T) {
			snap = a.WaitSnapshot(t, a.RunNowAndWait(t))
			restorePath = a.RestoreAndWait(t, snap.GetSnapshotId()).GetRestorePath()
			a.Exec(t, "test", "-s", path.Join(restorePath, postgresDump))
		}},
		step{"secrets stay home", func(t *testing.T) {
			assertNoPassword(t, "reported config", a.Stored(t).GetConfigJson(), pg.Password)
			assertNoPassword(
				t,
				"manifest",
				string(a.ReadFile(t, path.Join(restorePath, postgresManifest))),
				pg.Password,
			)
		}},
		step{"in-place", func(t *testing.T) {
			pg.exec(t, "DELETE FROM items; DROP TABLE notes; CREATE TABLE later (v int)")
			if code, out := a.InPlaceRestore(t, snap.GetSnapshotId()); code != 0 {
				t.Fatalf("in-place restore exited %d:\n%s", code, out)
			}
			pg.assertSeed(t, "restored database")
			if !pg.tableExists(t, "later") {
				t.Error("a table created after the backup is gone; --clean should drop only what the dump has")
			}
		}},
		step{"in-place failure rolls back", func(t *testing.T) {
			pg.exec(t, "DELETE FROM items WHERE name = 'apple'; CREATE VIEW items_view AS SELECT id, name FROM items")
			before := pg.items(t)
			if code, out := a.InPlaceRestore(t, snap.GetSnapshotId()); code == 0 {
				t.Fatalf("in-place restore over a dependent view succeeded:\n%s", out)
			}
			if got := pg.items(t); !slices.Equal(got, before) {
				t.Errorf("items after the failed restore = %q, want them unchanged (%q)", got, before)
			}
			pg.exec(t, "DROP VIEW items_view")
		}},
		step{"recover onto a new server", func(t *testing.T) {
			clean := startPostgres(t, image, "pg-clean-"+randomPassword(t)[:8])
			plan := a.Recover(t, harness.RecoverSpec{
				Snapshot: snap.GetSnapshotId(), Root: "", Env: map[string]string{"PGPASSWORD": clean.Password},
				Args: nil, Mounts: nil, User: "", Yes: false,
			})
			requireContains(t, "plan without PGHOST", plan.Output, "not set", "PGHOST")

			rec := a.Recover(t, harness.RecoverSpec{
				Snapshot: snap.GetSnapshotId(), Root: "",
				Env:  map[string]string{"PGHOST": clean.Alias, "PGPASSWORD": clean.Password},
				Args: nil, Mounts: nil, User: "", Yes: true,
			})
			if rec.Code != 0 {
				t.Fatalf("recover exited %d:\n%s", rec.Code, rec.Output)
			}
			clean.assertSeed(t, "new server")
		}},
		step{"failure: wrong password", func(t *testing.T) {
			admin := pg.connect(t)
			setPassword := func(pw string) {
				if _, err := admin.Exec(t.Context(), "ALTER USER app PASSWORD '"+pw+"'"); err != nil {
					t.Fatal(err)
				}
			}
			setPassword("not-the-one-the-agent-has")
			run := a.RunNowExpectFailure(t)
			setPassword(pg.Password)
			assertFailedAt(t, run, modelsv1.DbSchemaRunFailedStep_DB_SCHEMA_RUN_FAILED_STEP_VALIDATE, "psql")
		}},
		step{"failure: server down", func(t *testing.T) {
			if err := pg.Container.Stop(t.Context(), nil); err != nil {
				t.Fatal(err)
			}
			run := a.RunNowExpectFailure(t)
			assertFailedAt(t, run, modelsv1.DbSchemaRunFailedStep_DB_SCHEMA_RUN_FAILED_STEP_VALIDATE, "psql", "output")
		}},
	)
}

func TestPostgresTimeout(t *testing.T) {
	t.Parallel()
	pg := startPostgres(t, harness.PostgresNewest, "pg-"+randomPassword(t)[:8])
	pg.seed(t)
	a := postgresAgent(t, pg, postgresSource+"      timeout: 1s\n")

	lock := pg.connect(t)
	tx, err := lock.Begin(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	if _, err = tx.Exec(t.Context(), "LOCK TABLE items IN ACCESS EXCLUSIVE MODE"); err != nil {
		t.Fatal(err)
	}
	started := time.Now()
	run := a.RunNowExpectFailure(t)
	held := time.Since(started)
	_ = tx.Rollback(t.Context())
	assertFailedAt(t, run, modelsv1.DbSchemaRunFailedStep_DB_SCHEMA_RUN_FAILED_STEP_PREPARE, "timed out after 1s")
	if held > harness.RunTimeout {
		t.Errorf("the run took %s while the lock was held", held)
	}
}

func TestPostgresRejectsLiteralPassword(t *testing.T) {
	t.Parallel()
	spec := harness.AgentSpec{
		Image: harness.AgentPostgresImage(),
		Config: agentYAML("  - name: db\n    driver: postgres\n" +
			"    postgres: {host: db, user: app, database: app, password: hunter2}\n"),
		Env:    nil,
		Mounts: nil,
	}
	for _, cmd := range [][]string{{"check-config"}, {"run"}} {
		code, out := stack.RunOnce(t, spec, cmd...)
		if code == 0 {
			t.Errorf("backup-agent %s with a literal password exited 0:\n%s", cmd[0], out)
		}
		requireContains(t, "backup-agent "+cmd[0], out, "one ${VAR} reference")
	}
}

func assertFailedAt(t *testing.T, run *modelsv1.RunModelBase, want modelsv1.DbSchemaRunFailedStep, errorHas ...string) {
	t.Helper()
	if run.GetFailedStep() != want {
		t.Errorf("failed at %s, want %s: %s", run.GetFailedStep(), want, run.GetError())
	}
	requireContains(t, "run error", run.GetError(), errorHas...)
}

func randomPassword(t *testing.T) string {
	t.Helper()
	return harness.RandomHex(passwordBytes)
}

func assertNoPassword(t *testing.T, what, s, password string) {
	t.Helper()
	if !strings.Contains(s, "${PGPASSWORD}") || strings.Contains(s, password) {
		t.Errorf("%s should hold ${PGPASSWORD}, never the password:\n%s", what, s)
	}
}
