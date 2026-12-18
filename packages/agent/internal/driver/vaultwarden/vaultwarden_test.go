package vaultwarden_test

import (
	"context"
	"database/sql"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"gopkg.in/yaml.v3"

	"backuperrr/agent/internal/driver"
	"backuperrr/agent/internal/driver/files"
	"backuperrr/agent/internal/driver/vaultwarden"
	"backuperrr/agent/internal/lifecycle"
)

func build(yamlCfg string) (lifecycle.Source, error) {
	var node yaml.Node
	if err := yaml.Unmarshal([]byte(yamlCfg), &node); err != nil {
		return nil, err
	}
	return vaultwarden.New(func(v any) error { return driver.StrictDecode(&node, v) })
}

func newSource(t *testing.T, yamlCfg string) lifecycle.Source {
	t.Helper()
	src, err := build(yamlCfg)
	if err != nil {
		t.Fatal(err)
	}
	return src
}

func livePaths(t *testing.T, src lifecycle.Source) []string {
	t.Helper()
	live, ok := src.(lifecycle.LivePaths)
	if !ok {
		t.Fatal("source does not implement LivePaths")
	}
	return live.LivePaths()
}

func TestConfigDefaultsFromDataFolder(t *testing.T) {
	t.Parallel()
	got := livePaths(t, newSource(t, "data_folder: /vw"))
	want := []string{
		"/vw/db.sqlite3", "/vw/attachments", "/vw/config.json",
		"/vw/rsa_key.pem", "/vw/rsa_key.pub.pem", "/vw/rsa_key.der", "/vw/rsa_key.pub.der",
	}
	if !slices.Equal(got, want) {
		t.Errorf("LivePaths() = %v, want %v", got, want)
	}
}

func TestConfigOverridesWin(t *testing.T) {
	t.Parallel()
	got := livePaths(t, newSource(t, `
data_folder: /vw
database_url: sqlite:///db/vault.sqlite3
attachments_folder: /files/att
sends_folder: /files/sends
rsa_key_filename: /keys/key
config_file: /etc/vw.json
include_sends: true
`))
	want := []string{
		"/db/vault.sqlite3", "/files/att", "/etc/vw.json",
		"/keys/key.pem", "/keys/key.pub.pem", "/keys/key.der", "/keys/key.pub.der", "/files/sends",
	}
	if !slices.Equal(got, want) {
		t.Errorf("LivePaths() = %v, want %v", got, want)
	}
}

func TestConfigAcceptsBareDatabasePath(t *testing.T) {
	t.Parallel()
	got := livePaths(t, newSource(t, "{data_folder: /vw, database_url: /db/vault.sqlite3}"))
	if got[0] != "/db/vault.sqlite3" {
		t.Errorf("database = %s, want /db/vault.sqlite3", got[0])
	}
}

func TestConfigRejects(t *testing.T) {
	t.Parallel()
	for name, tc := range map[string]struct{ cfg, want string }{
		"missing data_folder":  {"include_sends: true", "data_folder is required"},
		"relative data_folder": {"data_folder: data", `data_folder "data" must be an absolute path`},
		"relative override":    {"{data_folder: /vw, attachments_folder: att}", "attachments_folder"},
		"relative sqlite url":  {"{data_folder: /vw, database_url: 'sqlite://data/db.sqlite3'}", "database_url"},
		"postgres":             {"{data_folder: /vw, database_url: 'postgres://u:secret@db/vw'}", "postgres driver"},
		"postgresql":           {"{data_folder: /vw, database_url: 'postgresql://db/vw'}", "postgres driver"},
		"mysql":                {"{data_folder: /vw, database_url: 'mysql://db/vw'}", "only SQLite"},
		"unknown field":        {"{data_folder: /vw, data_dir: /vw}", "data_dir"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			_, err := build(tc.cfg)
			if err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("New() error = %v, want it to mention %q", err, tc.want)
			}
			if strings.Contains(err.Error(), "secret") {
				t.Errorf("New() error %v leaks the database password", err)
			}
		})
	}
}

type attachment struct{ cipher, id string }

func createDB(t *testing.T, path string, attachments ...attachment) {
	t.Helper()
	db, err := sql.Open("sqlite", "file:"+path+"?_pragma=journal_mode(WAL)")
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	ctx := context.Background()
	if _, err = db.ExecContext(ctx, `CREATE TABLE attachments (
		id TEXT PRIMARY KEY, cipher_uuid TEXT NOT NULL, file_name TEXT NOT NULL,
		file_size BIGINT NOT NULL, akey TEXT)`); err != nil {
		t.Fatal(err)
	}
	for _, a := range attachments {
		if _, err = db.ExecContext(
			ctx,
			`INSERT INTO attachments VALUES (?, ?, 'f', 1, NULL)`,
			a.id,
			a.cipher,
		); err != nil {
			t.Fatal(err)
		}
	}
}

func writeFile(t *testing.T, path, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
}

func dataFolder(t *testing.T, attachments ...attachment) string {
	t.Helper()
	data := t.TempDir()
	createDB(t, filepath.Join(data, "db.sqlite3"), attachments...)
	for _, a := range attachments {
		writeFile(t, filepath.Join(data, "attachments", a.cipher, a.id), "bytes of "+a.id)
	}
	return data
}

func TestPreBackupSkipsAbsentOptionalPaths(t *testing.T) {
	t.Parallel()
	data := dataFolder(t)
	writeFile(t, filepath.Join(data, "rsa_key.pem"), "private")
	writeFile(t, filepath.Join(data, "rsa_key.pub.pem"), "public")
	writeFile(t, filepath.Join(data, "sends", "s1", "f"), "send")
	writeFile(t, filepath.Join(data, "icon_cache", "x.png"), "icon")
	src := newSource(t, "data_folder: "+data)

	b := lifecycle.Backup{RunID: "r", Staging: t.TempDir()}
	plan, err := src.PreBackup(t.Context(), b)
	if err != nil {
		t.Fatalf("PreBackup() error = %v", err)
	}
	want := []string{
		filepath.Join(b.Staging, "db.sqlite3"),
		filepath.Join(data, "rsa_key.pem"),
		filepath.Join(data, "rsa_key.pub.pem"),
	}
	if !slices.Equal(plan.Paths, want) {
		t.Errorf("plan paths = %v, want %v", plan.Paths, want)
	}
	if err = src.Verify(t.Context(), b, plan); err != nil {
		t.Errorf("Verify() error = %v", err)
	}
}

func TestPreBackupIncludesSendsWhenEnabled(t *testing.T) {
	t.Parallel()
	data := dataFolder(t, attachment{"c1", "a1"})
	writeFile(t, filepath.Join(data, "sends", "s1", "f"), "send")
	writeFile(t, filepath.Join(data, "config.json"), "{}")
	src := newSource(t, "{include_sends: true, data_folder: "+data+"}")

	b := lifecycle.Backup{RunID: "r", Staging: t.TempDir()}
	plan, err := src.PreBackup(t.Context(), b)
	if err != nil {
		t.Fatalf("PreBackup() error = %v", err)
	}
	want := []string{
		filepath.Join(b.Staging, "db.sqlite3"),
		filepath.Join(data, "attachments"),
		filepath.Join(data, "config.json"),
		filepath.Join(data, "sends"),
	}
	if !slices.Equal(plan.Paths, want) {
		t.Errorf("plan paths = %v, want %v", plan.Paths, want)
	}
}

func TestValidate(t *testing.T) {
	t.Parallel()
	ctx := t.Context()
	if err := newSource(t, "data_folder: "+dataFolder(t)).Validate(ctx); err != nil {
		t.Errorf("Validate() error = %v", err)
	}
	if err := newSource(t, "data_folder: "+t.TempDir()).Validate(ctx); err == nil ||
		!strings.Contains(err.Error(), "database") {
		t.Errorf("Validate() without a database error = %v", err)
	}
	notDir := filepath.Join(t.TempDir(), "file")
	writeFile(t, notDir, "x")
	if err := newSource(t, "data_folder: "+notDir).Validate(ctx); err == nil ||
		!strings.Contains(err.Error(), "not a directory") {
		t.Errorf("Validate() on a file error = %v", err)
	}
	notDB := t.TempDir()
	writeFile(t, filepath.Join(notDB, "db.sqlite3"), "not a database, but long enough")
	if err := newSource(t, "data_folder: "+notDB).Validate(ctx); err == nil ||
		!strings.Contains(err.Error(), "not a SQLite database") {
		t.Errorf("Validate() on a non-database error = %v", err)
	}
}

func TestStoppedVaultwardenOnReadOnlyFolder(t *testing.T) {
	t.Parallel()
	data := dataFolder(t, attachment{"c1", "a1"})
	if err := os.Chmod(data, 0o555); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(data, 0o700) })
	src := newSource(t, "data_folder: "+data)
	if err := src.Validate(t.Context()); err != nil {
		t.Fatalf("Validate() error = %v", err)
	}
	r := backupAndRestore(t, src)
	if err := src.VerifyRestore(t.Context(), r); err != nil {
		t.Errorf("VerifyRestore() error = %v", err)
	}
}

// backupAndRestore backs data up and copies the plan into a fake restore folder, the way restic
// restores absolute paths under the target.
func backupAndRestore(t *testing.T, src lifecycle.Source) lifecycle.Restore {
	t.Helper()
	b := lifecycle.Backup{RunID: "r", Staging: t.TempDir()}
	plan, err := src.PreBackup(t.Context(), b)
	if err != nil {
		t.Fatalf("PreBackup() error = %v", err)
	}
	restored := t.TempDir()
	for _, p := range plan.Paths {
		to := filepath.Join(restored, p)
		if err = os.MkdirAll(filepath.Dir(to), 0o700); err != nil {
			t.Fatal(err)
		}
		if err = files.CopyTree(p, to); err != nil {
			t.Fatal(err)
		}
	}
	return lifecycle.Restore{
		RunID: "r2", SnapshotID: "s", Restored: restored, Staging: b.Staging, InPlace: false, Root: "",
	}
}

func TestVerifyRestore(t *testing.T) {
	t.Parallel()
	ctx := t.Context()

	t.Run("all attachments present", func(t *testing.T) {
		t.Parallel()
		data := dataFolder(t, attachment{"c1", "a1"}, attachment{"c1", "a2"}, attachment{"c2", "a3"})
		src := newSource(t, "data_folder: "+data)
		if err := src.VerifyRestore(ctx, backupAndRestore(t, src)); err != nil {
			t.Errorf("VerifyRestore() error = %v", err)
		}
	})

	t.Run("missing attachment", func(t *testing.T) {
		t.Parallel()
		data := dataFolder(t, attachment{"c1", "a1"}, attachment{"c2", "gone"})
		if err := os.Remove(filepath.Join(data, "attachments", "c2", "gone")); err != nil {
			t.Fatal(err)
		}
		src := newSource(t, "data_folder: "+data)
		err := src.VerifyRestore(ctx, backupAndRestore(t, src))
		if err == nil || !strings.Contains(err.Error(), "gone") || strings.Contains(err.Error(), "a1") {
			t.Errorf("VerifyRestore() error = %v, want it to name only gone", err)
		}
	})

	t.Run("no attachments", func(t *testing.T) {
		t.Parallel()
		src := newSource(t, "data_folder: "+dataFolder(t))
		if err := src.VerifyRestore(ctx, backupAndRestore(t, src)); err != nil {
			t.Errorf("VerifyRestore() error = %v", err)
		}
	})

	t.Run("corrupt database", func(t *testing.T) {
		t.Parallel()
		src := newSource(t, "data_folder: "+dataFolder(t))
		r := backupAndRestore(t, src)
		writeFile(t, r.PathFor(filepath.Join(r.Staging, "db.sqlite3")), "not a database")
		if err := src.VerifyRestore(ctx, r); err == nil {
			t.Error("VerifyRestore() on a corrupt database succeeded")
		}
	})
}

func TestPostRestoreUnderRoot(t *testing.T) {
	t.Parallel()
	data := dataFolder(t, attachment{"c1", "a1"})
	writeFile(t, filepath.Join(data, "rsa_key.pem"), "private")
	src := newSource(t, "data_folder: "+data)
	r := backupAndRestore(t, src)
	r.InPlace = true
	r.Root = t.TempDir()

	live := r.LivePath(data)
	writeFile(t, filepath.Join(live, "db.sqlite3-wal"), "stale")
	writeFile(t, filepath.Join(live, "db.sqlite3-shm"), "stale")
	writeFile(t, filepath.Join(live, "config.json"), "kept")
	writeFile(t, filepath.Join(live, "attachments", "c1", "orphan"), "dropped with the tree")

	if err := src.PostRestore(t.Context(), r); err != nil {
		t.Fatalf("PostRestore() error = %v", err)
	}

	for _, p := range []string{"db.sqlite3", "rsa_key.pem", "attachments/c1/a1"} {
		if _, err := os.Stat(filepath.Join(live, p)); err != nil {
			t.Errorf("restored %s: %v", p, err)
		}
	}
	for _, p := range []string{"db.sqlite3-wal", "db.sqlite3-shm", "attachments/c1/orphan"} {
		if _, err := os.Stat(filepath.Join(live, p)); !os.IsNotExist(err) {
			t.Errorf("%s should be gone, stat error = %v", p, err)
		}
	}
	if got, _ := os.ReadFile(filepath.Join(live, "config.json")); string(got) != "kept" {
		t.Errorf("config.json = %q, want the live file left alone", got)
	}
	entries, err := os.ReadDir(live)
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range entries {
		if strings.Contains(e.Name(), ".restore-") {
			t.Errorf("leftover %s", e.Name())
		}
	}
}

func TestDescribeRestore(t *testing.T) {
	t.Parallel()
	d, ok := newSource(t, "data_folder: /vw").(lifecycle.RestoreDescriber)
	if !ok {
		t.Fatal("source does not implement RestoreDescriber")
	}
	got := d.DescribeRestore(lifecycle.Restore{
		RunID: "", SnapshotID: "", Restored: "/restore/run", Staging: "/staging/vault", InPlace: true, Root: "/new",
	})
	want := []string{
		"Vaultwarden must be stopped",
		"replace /new/vw/db.sqlite3, remove its -wal and -shm",
		"replace /new/vw/attachments if the snapshot has it",
		"replace /new/vw/config.json if the snapshot has it",
		"replace /new/vw/rsa_key.pem if the snapshot has it",
		"replace /new/vw/rsa_key.pub.pem if the snapshot has it",
		"replace /new/vw/rsa_key.der if the snapshot has it",
		"replace /new/vw/rsa_key.pub.der if the snapshot has it",
	}
	if !slices.Equal(got, want) {
		t.Errorf("DescribeRestore() =\n%s\nwant\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
}
