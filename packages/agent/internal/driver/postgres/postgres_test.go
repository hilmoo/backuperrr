package postgres_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"gopkg.in/yaml.v3"

	"backuperrr/agent/internal/driver"
	"backuperrr/agent/internal/driver/postgres"
	"backuperrr/agent/internal/lifecycle"
)

const fakeTool = `#!/bin/sh
log="$FAKE_PG_LOG"
entry=$(
  printf '%s' "$(basename "$0")"
  for a in "$@"; do printf ' %s' "$a"; done
  printf '\n'
  env | grep '^PG' | sort | sed 's/^/  /'
)
printf '%s\n' "$entry" >> "$log"
case "$(basename "$0")" in
  pg_dump)
    for a in "$@"; do case "$a" in --file=*) echo dump > "${a#--file=}";; esac; done ;;
  pg_restore)
    case "$*" in
      --list*) printf ';\n; Archive created\n;\n215; 1259 16385 TABLE public t app\n' ;;
      *--file=-*) printf 'SET statement_timeout = 0;\nSET transaction_timeout = 0;\nCREATE TABLE t ();\n' ;;
    esac ;;
  psql)
    case "$*" in
      *server_version_num*) echo "${FAKE_PG_VERSION:-170000}" ;;
      *--file=-*) cat > "$log.sql" ;;
    esac ;;
esac
exit "${FAKE_PG_EXIT:-0}"
`

func build(t *testing.T, cfg string) (lifecycle.Source, error) {
	t.Helper()
	var node yaml.Node
	if err := yaml.Unmarshal([]byte(cfg), &node); err != nil {
		t.Fatal(err)
	}
	return postgres.New(func(v any) error { return driver.StrictDecode(&node, v) })
}

func mustBuild(t *testing.T, cfg string) lifecycle.Source {
	t.Helper()
	src, err := build(t, cfg)
	if err != nil {
		t.Fatalf("New() error = %v", err)
	}
	return src
}

// fakeTools puts recording pg_dump, pg_restore and psql first on PATH and returns their log.
func fakeTools(t *testing.T) string {
	t.Helper()
	bin := t.TempDir()
	for _, name := range []string{"pg_dump", "pg_restore", "psql"} {
		if err := os.WriteFile(filepath.Join(bin, name), []byte(fakeTool), 0o700); err != nil {
			t.Fatal(err)
		}
	}
	log := filepath.Join(t.TempDir(), "calls.log")
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	t.Setenv("FAKE_PG_LOG", log)
	return log
}

func calls(t *testing.T, log string) string {
	t.Helper()
	b, err := os.ReadFile(log)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func TestNewRejects(t *testing.T) {
	t.Parallel()
	for name, tc := range map[string]struct{ cfg, want string }{
		"no host":          {`{user: app, database: app}`, "host is required"},
		"no user":          {`{host: db, database: app}`, "user is required"},
		"no database":      {`{host: db, user: app}`, "database is required"},
		"literal password": {`{host: db, user: app, database: app, password: hunter2}`, "one ${VAR} reference"},
		"password with text around the reference": {
			`{host: db, user: app, database: app, password: "x${PGPASSWORD}"}`, "one ${VAR} reference",
		},
		"both password options": {
			`{host: db, user: app, database: app, password: "${PGPASSWORD}", password_file: /run/pg}`, "not both",
		},
		"relative password_file": {`{host: db, user: app, database: app, password_file: pg}`, "absolute"},
		"unknown field":          {`{host: db, user: app, database: app, dbname: x}`, "field dbname not found"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			if _, err := build(t, tc.cfg); err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Errorf("New() error = %v, want it to contain %q", err, tc.want)
			}
		})
	}
}

func TestStepsRunTheToolsWithTheConfigInEnvOnly(t *testing.T) {
	log := fakeTools(t)
	t.Setenv("TEST_PGHOST", "db.internal")
	t.Setenv("TEST_PGPASSWORD", "s3cret")
	t.Setenv("PGSERVICE", "inherited")
	t.Setenv("PGPASSFILE", "/inherited")
	src := mustBuild(t,
		`{host: "${TEST_PGHOST}", user: app, database: app, password: "${TEST_PGPASSWORD}", sslmode: require}`)

	ctx := t.Context()
	staging := t.TempDir()
	b := lifecycle.Backup{RunID: "r", Staging: staging}
	if err := src.Validate(ctx); err != nil {
		t.Fatalf("Validate() error = %v", err)
	}
	plan, err := src.PreBackup(ctx, b)
	if err != nil {
		t.Fatalf("PreBackup() error = %v", err)
	}
	if len(plan.Paths) != 1 || plan.Paths[0] != staging {
		t.Errorf("PreBackup() paths = %q, want the staging folder", plan.Paths)
	}
	if err = src.Verify(ctx, b, plan); err != nil {
		t.Fatalf("Verify() error = %v", err)
	}
	restored := t.TempDir()
	r := lifecycle.Restore{RunID: "r2", SnapshotID: "s", Restored: restored, Staging: staging,
		InPlace: true, Root: "/ignored",
	}
	if err = src.PostRestore(ctx, r); err != nil {
		t.Fatalf("PostRestore() error = %v", err)
	}

	got := calls(t, log)
	env := "  PGDATABASE=app\n  PGHOST=db.internal\n  PGPASSWORD=s3cret\n  PGPORT=5432\n  PGSSLMODE=require\n  PGUSER=app\n"
	for _, want := range []string{
		"psql -X -A -t -c SELECT 1\n" + env,
		"pg_dump --format=custom --compress=0 --file=" + filepath.Join(staging, "database.dump") + "\n" + env,
		"pg_restore --list " + filepath.Join(staging, "database.dump") + "\n" + env,
		"psql -X -A -t -c SHOW server_version_num\n" + env,
		"pg_restore --clean --if-exists --file=- " + filepath.Join(restored, staging, "database.dump") + "\n" + env,
		"psql -X --quiet --single-transaction --set=ON_ERROR_STOP=1 --file=-\n" + env,
	} {
		if !strings.Contains(got, want) {
			t.Errorf("calls lack\n%s\ngot:\n%s", want, got)
		}
	}
	if strings.Contains(got, "PGSERVICE") || strings.Contains(got, "PGPASSFILE") {
		t.Errorf("inherited PG* variables reached the tools:\n%s", got)
	}
	for line := range strings.Lines(got) {
		if !strings.HasPrefix(line, "  ") && strings.Contains(line, "s3cret") {
			t.Errorf("password in argv: %s", line)
		}
	}
}

func TestPasswordFileAndFailures(t *testing.T) {
	log := fakeTools(t)
	pwFile := filepath.Join(t.TempDir(), "pg")
	if err := os.WriteFile(pwFile, []byte("from-file\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	src := mustBuild(t, `{host: db, port: 6543, user: app, database: app, password_file: `+pwFile+`}`)
	if err := src.Validate(t.Context()); err != nil {
		t.Fatalf("Validate() error = %v", err)
	}
	if got := calls(
		t,
		log,
	); !strings.Contains(got, "PGPASSWORD=from-file\n") ||
		!strings.Contains(got, "PGPORT=6543\n") {
		t.Errorf("calls = %s", got)
	}

	t.Setenv("FAKE_PG_EXIT", "2")
	if err := src.Validate(t.Context()); err == nil || !strings.Contains(err.Error(), "psql") {
		t.Errorf("Validate() with a failing psql: error = %v", err)
	}

	unset := mustBuild(t, `{host: "${TEST_UNSET_HOST}", user: app, database: app}`)
	if err := unset.Validate(t.Context()); err == nil || !strings.Contains(err.Error(), "TEST_UNSET_HOST") {
		t.Errorf("Validate() with an unset host: error = %v", err)
	}
}

func TestDescribeRestoreExpandsWhatIsSet(t *testing.T) {
	t.Setenv("TEST_DESCRIBE_HOST", "db")
	src := mustBuild(t, `{host: "${TEST_DESCRIBE_HOST}", user: "${TEST_DESCRIBE_UNSET}", database: app}`)
	lines := src.(lifecycle.RestoreDescriber).DescribeRestore(lifecycle.Restore{
		RunID: "", SnapshotID: "", Restored: "/restore", Staging: "/staging/db", InPlace: true, Root: "",
	})
	want := "restore database app on db:5432 as ${TEST_DESCRIBE_UNSET}: drop and recreate the objects in the dump"
	if len(lines) != 1 || lines[0] != want {
		t.Errorf("DescribeRestore() = %q, want %q", lines, want)
	}
}

func TestPostRestoreDropsTransactionTimeoutOnlyForOldServers(t *testing.T) {
	log := fakeTools(t)
	t.Setenv("FAKE_PG_VERSION", "")
	for version, wantSet := range map[string]bool{"150004": false, "170000": true} {
		t.Setenv("FAKE_PG_VERSION", version)
		src := mustBuild(t, `{host: db, user: app, database: app}`)
		staging := t.TempDir()
		r := lifecycle.Restore{
			RunID: "r", SnapshotID: "s", Restored: t.TempDir(), Staging: staging, InPlace: true, Root: "",
		}
		if err := src.PostRestore(t.Context(), r); err != nil {
			t.Fatalf("server %s: PostRestore() error = %v", version, err)
		}
		sql, err := os.ReadFile(log + ".sql")
		if err != nil {
			t.Fatal(err)
		}
		if got := strings.Contains(string(sql), "transaction_timeout"); got != wantSet {
			t.Errorf("server %s: SQL sent to psql =\n%s", version, sql)
		}
		if !strings.Contains(string(sql), "CREATE TABLE t ();\n") {
			t.Errorf("server %s: the dump's statements were not sent:\n%s", version, sql)
		}
	}
}
