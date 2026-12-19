package recovery_test

import (
	"bytes"
	"context"
	"database/sql"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"filippo.io/age"
	_ "modernc.org/sqlite"

	"backuperrr/agent/internal/driver"
	"backuperrr/agent/internal/driver/files"
	"backuperrr/agent/internal/driver/sqlite"
	"backuperrr/agent/internal/lifecycle"
	"backuperrr/agent/internal/localconfig"
	"backuperrr/agent/internal/manifest"
	"backuperrr/agent/internal/recovery"
	"backuperrr/pkg/restic"
	"backuperrr/pkg/seal"
)

const password = "recovery-pw"

type fixture struct {
	root, data, staging string
	repo, copyRepo      string
	identity            string
	kit                 seal.RecoveryKit
	snapshot            string
}

func drivers() driver.Registry {
	return driver.Registry{"files": files.New, "sqlite": sqlite.New, "stub": newStub}
}

func runner(root, repo string) restic.Runner {
	return restic.Runner{
		Binary: "", RetryLock: 0,
		Env: []string{
			"RESTIC_REPOSITORY=" + repo, "RESTIC_PASSWORD=" + password,
			"RESTIC_CACHE_DIR=" + filepath.Join(root, "cache"),
		},
	}
}

func agentYAML(f *fixture) string {
	return "schedule: '@hourly'\nrestore_dir: " + filepath.Join(f.root, "agent-restore") + "\nsources:\n" +
		"  - {name: db, driver: sqlite, sqlite: {path: " + filepath.Join(f.data, "app.sqlite3") + "}}\n" +
		"  - {name: uploads, driver: files, files: {paths: [" + filepath.Join(f.data, "uploads") + "]}}\n" +
		"  - {name: script, driver: stub, stub: {out: loaded.txt, arg: '${RECOVER_TEST_UNSET}'}}\n" +
		"hooks:\n  post_restore:\n    - run: [sh, -c, 'touch \"$BACKUP_ROOT/hook-ran\"']\n"
}

func newFixture(t *testing.T) *fixture {
	t.Helper()
	if _, err := exec.LookPath("restic"); err != nil {
		t.Skip("restic not installed")
	}
	ctx := t.Context()
	root := t.TempDir()
	f := &fixture{
		root: root, data: filepath.Join(root, "data"), staging: filepath.Join(root, "staging"),
		repo: filepath.Join(root, "repo"), copyRepo: filepath.Join(root, "copy"),
		identity: filepath.Join(root, "operator.key"), kit: seal.RecoveryKit{
			Agent: "", Repository: "", GatewayRepository: "", CopyRepository: "", RecoveryPassword: "",
			CredentialsVersion: 0,
		}, snapshot: "",
	}
	write(t, filepath.Join(f.data, "uploads", "a.txt"), "hello")
	db, err := sql.Open("sqlite", "file:"+filepath.Join(f.data, "app.sqlite3"))
	if err != nil {
		t.Fatal(err)
	}
	if _, err = db.ExecContext(ctx, `CREATE TABLE t (v TEXT); INSERT INTO t VALUES ('a')`); err != nil {
		t.Fatal(err)
	}
	_ = db.Close()
	if err = runner(root, f.repo).Init(ctx); err != nil {
		t.Fatal(err)
	}
	f.snapshot = f.backup(t, true)

	op, err := age.GenerateHybridIdentity()
	if err != nil {
		t.Fatal(err)
	}
	write(t, f.identity, op.String()+"\n")
	f.kit = seal.RecoveryKit{
		Agent: "dev", Repository: f.repo, GatewayRepository: "rest:http://dev:pw@gateway.invalid/dev/",
		CopyRepository:   f.copyRepo,
		RecoveryPassword: password, CredentialsVersion: 1,
	}
	return f
}

func (f *fixture) backup(t *testing.T, withManifest bool) string {
	t.Helper()
	local, err := localconfig.Parse([]byte(agentYAML(f)), drivers())
	if err != nil {
		t.Fatal(err)
	}
	var m []byte
	if withManifest {
		if m, err = manifest.Encode(manifest.New("dev", "test", f.staging, local.Reported)); err != nil {
			t.Fatal(err)
		}
	}
	if err = os.MkdirAll(f.staging, 0o700); err != nil {
		t.Fatal(err)
	}
	e := &lifecycle.Engine{
		Agent: "dev", Sources: local.Sources, Hooks: local.Hooks, Restic: runner(f.root, f.repo),
		StagingDir: f.staging, RestoreDir: filepath.Join(f.root, "agent-restore"), KeepRestores: 1,
		Manifest: m, Root: "",
	}
	res := e.Backup(t.Context(), "run")
	if !res.OK {
		t.Fatalf("Backup() = %+v", res)
	}
	return res.SnapshotID
}

func (f *fixture) kitFile(t *testing.T, kit seal.RecoveryKit) string {
	t.Helper()
	op, _, err := seal.LoadIdentity(f.identity)
	if err != nil {
		t.Fatal(err)
	}
	armored, err := seal.Seal(kit, op.(*age.HybridIdentity).Recipient().String())
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(t.TempDir(), "dev-recovery.age")
	write(t, path, armored)
	return path
}

func (f *fixture) options(t *testing.T) recovery.Options {
	t.Helper()
	return recovery.Options{
		KitPath: f.kitFile(t, f.kit), IdentityPath: f.identity, Snapshot: f.snapshot, Repo: recovery.RepoStorage,
		Sources: nil, Root: filepath.Join(t.TempDir(), "clean"), ConfigPath: "", StagingDir: "/staging",
		WorkDir: filepath.Join(t.TempDir(), "work"), List: false, Yes: true, Drivers: drivers(),
		NewRestic: recovery.DefaultRestic,
	}
}

func run(t *testing.T, opts recovery.Options, answer string) (string, error) {
	t.Helper()
	var out bytes.Buffer
	err := recovery.Run(t.Context(), opts, strings.NewReader(answer), &out)
	return out.String(), err
}

func (f *fixture) assertUploads(t *testing.T, root string) {
	t.Helper()
	b, err := os.ReadFile(filepath.Join(root, f.data, "uploads", "a.txt"))
	if err != nil || string(b) != "hello" {
		t.Errorf("restored a.txt = %q, %v", b, err)
	}
}

func (f *fixture) assertDB(t *testing.T, root string) {
	t.Helper()
	db, err := sql.Open("sqlite", "file:"+filepath.Join(root, f.data, "app.sqlite3")+"?mode=ro")
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	var v string
	if err = db.QueryRowContext(context.Background(), "SELECT v FROM t").Scan(&v); err != nil || v != "a" {
		t.Errorf("restored database row = %q, %v", v, err)
	}
}

func TestRecoverRestoresEverySourceUnderRoot(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	opts := f.options(t)

	if out, err := run(t, opts, ""); err != nil {
		t.Fatalf("Run() error = %v\n%s", err, out)
	}
	f.assertUploads(t, opts.Root)
	f.assertDB(t, opts.Root)
	for _, name := range []string{"loaded.txt", "hook-ran"} {
		if _, err := os.Stat(filepath.Join(opts.Root, name)); err != nil {
			t.Errorf("%s: %v", name, err)
		}
	}
	if b, _ := os.ReadFile(filepath.Join(opts.Root, "loaded.txt")); string(b) != "dump" {
		t.Errorf("stub restored %q, want its backed-up dump", b)
	}
}

func TestRecoverConfigReplacesASource(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	opts := f.options(t)
	opts.ConfigPath = filepath.Join(t.TempDir(), "override.yaml")
	write(t, opts.ConfigPath, "sources:\n  - {name: uploads, driver: stub, stub: {out: replaced}}\n")

	if out, err := run(t, opts, ""); err != nil {
		t.Fatalf("Run() error = %v\n%s", err, out)
	}
	if _, err := os.Stat(filepath.Join(opts.Root, "replaced")); err != nil {
		t.Errorf("override did not run: %v", err)
	}
	if _, err := os.Stat(filepath.Join(opts.Root, f.data, "uploads")); !os.IsNotExist(err) {
		t.Errorf("the replaced files source still restored: %v", err)
	}
	f.assertDB(t, opts.Root)

	write(t, opts.ConfigPath, "sources:\n  - {name: nope, driver: files, files: {paths: [/x]}}\n")
	if _, err := run(t, opts, ""); err == nil || !strings.Contains(err.Error(), `"nope"`) {
		t.Errorf("unknown override: error = %v", err)
	}
}

func TestRecoverSnapshotWithoutManifestNeedsConfig(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	opts := f.options(t)
	opts.Snapshot = f.backup(t, false)

	if _, err := run(t, opts, ""); err == nil || !strings.Contains(err.Error(), "--config") {
		t.Fatalf("no manifest, no --config: error = %v", err)
	}

	opts.ConfigPath = filepath.Join(t.TempDir(), "sources.yaml")
	opts.StagingDir = f.staging
	write(t, opts.ConfigPath, "sources:\n  - {name: uploads, driver: files, files: {paths: ["+
		filepath.Join(f.data, "uploads")+"]}}\n")
	if out, err := run(t, opts, ""); err != nil {
		t.Fatalf("Run() with --config error = %v\n%s", err, out)
	}
	f.assertUploads(t, opts.Root)
}

func TestRecoverOnlySelectedSources(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	opts := f.options(t)
	opts.Sources = []string{"db"}

	if out, err := run(t, opts, ""); err != nil {
		t.Fatalf("Run() error = %v\n%s", err, out)
	}
	f.assertDB(t, opts.Root)
	if _, err := os.Stat(filepath.Join(opts.Root, f.data, "uploads")); !os.IsNotExist(err) {
		t.Errorf("unselected uploads restored: %v", err)
	}

	opts.Sources = []string{"nope"}
	if _, err := run(t, opts, ""); err == nil || !strings.Contains(err.Error(), `"nope"`) {
		t.Errorf("unknown --source: error = %v", err)
	}
}

func TestRecoverPrintsThePlanAndChangesNothingWithoutYes(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	opts := f.options(t)
	opts.Yes = false

	out, err := run(t, opts, "no\n")
	if err == nil {
		t.Fatal("Run() without yes succeeded")
	}
	for _, want := range []string{
		f.snapshot, "repo:      storage", "RECOVER_TEST_UNSET", "remove its -wal and -shm",
		"replace " + filepath.Join(opts.Root, f.data, "uploads"), `post_restore hook: run ["sh"`, "script: stub writes " + filepath.Join(opts.Root, "loaded.txt"),
	} {
		if !strings.Contains(out, want) {
			t.Errorf("plan lacks %q:\n%s", want, out)
		}
	}
	if strings.Contains(out, f.repo) || strings.Contains(out, password) {
		t.Errorf("plan prints the repo or its password:\n%s", out)
	}
	if _, err = os.Stat(opts.Root); !os.IsNotExist(err) {
		t.Errorf("root exists after answering no: %v", err)
	}
}

func TestRecoverFromTheCopyRepoResolvesTheMainID(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	ctx := t.Context()
	from := []string{"RESTIC_FROM_REPOSITORY=" + f.repo, "RESTIC_FROM_PASSWORD=" + password}
	cp := runner(f.root, f.copyRepo)
	if err := cp.InitCopyOf(ctx, from); err != nil {
		t.Fatal(err)
	}
	if err := cp.Copy(ctx, from, 0); err != nil {
		t.Fatal(err)
	}
	opts := f.options(t)
	opts.Repo = recovery.RepoCopy

	if out, err := run(t, opts, ""); err != nil {
		t.Fatalf("Run() error = %v\n%s", err, out)
	}
	f.assertUploads(t, opts.Root)
}

func TestRecoverWithAnOldKitNamesTheFallbackRepo(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	opts := f.options(t)
	old := f.kit
	old.GatewayRepository = ""
	opts.KitPath = f.kitFile(t, old)
	opts.Repo = recovery.RepoGateway

	if _, err := run(t, opts, ""); err == nil || !strings.Contains(err.Error(), "--repo storage") {
		t.Fatalf("Run() error = %v, want it to name --repo storage", err)
	}
	opts.Repo = recovery.RepoStorage
	if out, err := run(t, opts, ""); err != nil {
		t.Fatalf("Run() with --repo storage error = %v\n%s", err, out)
	}
}

func write(t *testing.T, path, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
}

type stubConfig struct {
	Out string `yaml:"out"`
	Arg string `yaml:"arg"`
}

// stub backs up a dump.txt from its staging folder and, on restore, copies it (or nothing, if the
// snapshot has none) to Out under the restore root.
type stub struct {
	lifecycle.Base

	cfg stubConfig
}

func newStub(decode func(v any) error) (lifecycle.Source, error) {
	var cfg stubConfig
	if err := decode(&cfg); err != nil {
		return nil, err
	}
	return &stub{Base: lifecycle.Base{}, cfg: cfg}, nil
}

func (s *stub) PreBackup(_ context.Context, b lifecycle.Backup) (lifecycle.Plan, error) {
	err := os.WriteFile(filepath.Join(b.Staging, "dump.txt"), []byte("dump"), 0o600)
	return lifecycle.Plan{Paths: []string{b.Staging}, Excludes: nil, Tags: nil}, err
}

func (s *stub) PostRestore(_ context.Context, r lifecycle.Restore) error {
	dump, err := os.ReadFile(r.PathFor(filepath.Join(r.Staging, "dump.txt")))
	if err != nil && !os.IsNotExist(err) {
		return err
	}
	if err = os.MkdirAll(r.Root, 0o700); err != nil {
		return err
	}
	return os.WriteFile(filepath.Join(r.Root, s.cfg.Out), dump, 0o600)
}

func (s *stub) DescribeRestore(r lifecycle.Restore) []string {
	return []string{"stub writes " + filepath.Join(r.Root, s.cfg.Out)}
}

func TestRecoverRefusesKitRepositoriesThatRunPrograms(t *testing.T) {
	t.Parallel()
	f := newFixture(t)

	for _, tt := range []struct {
		repo string
		kind recovery.RepoKind
	}{
		{repo: `rclone::sftp,ssh="x":path`, kind: recovery.RepoStorage},
		{repo: "rclone:main,ssh=x:path", kind: recovery.RepoStorage},
		{repo: "rclone:main", kind: recovery.RepoStorage},
		{repo: "sftp:host:/x", kind: recovery.RepoCopy},
		{repo: "relative/path", kind: recovery.RepoStorage},
		{repo: "/storage/web", kind: recovery.RepoGateway},
		{repo: "rclone:main:backups/web", kind: recovery.RepoGateway},
	} {
		kit := f.kit
		kit.Repository, kit.CopyRepository, kit.GatewayRepository = tt.repo, tt.repo, tt.repo
		opts := f.options(t)
		opts.KitPath, opts.Repo = f.kitFile(t, kit), tt.kind
		opts.NewRestic = func([]string) recovery.Restic {
			t.Fatalf("--repo %s %q reached restic", tt.kind, tt.repo)
			return nil
		}
		if _, err := run(t, opts, ""); err == nil {
			t.Errorf("Run() with --repo %s %q succeeded, want an error", tt.kind, tt.repo)
		}
	}
}

func TestRecoverAcceptsKitRepositoriesOnKnownBackends(t *testing.T) {
	t.Parallel()
	f := newFixture(t)

	for _, tt := range []struct {
		repo string
		kind recovery.RepoKind
	}{
		{repo: "rclone:main:backups/web", kind: recovery.RepoStorage},
		{repo: "/storage/web", kind: recovery.RepoCopy},
		{repo: "s3:https://s3.example.com/bucket/web", kind: recovery.RepoStorage},
		{repo: "b2:bucket:web", kind: recovery.RepoStorage},
		{repo: "rest:https://u:p@backup.example.com/web/", kind: recovery.RepoGateway},
	} {
		kit := f.kit
		kit.Repository, kit.CopyRepository, kit.GatewayRepository = tt.repo, tt.repo, tt.repo
		opts := f.options(t)
		opts.KitPath, opts.Repo = f.kitFile(t, kit), tt.kind
		reached := false
		opts.NewRestic = func(env []string) recovery.Restic {
			reached = true
			return recovery.DefaultRestic(append(env, "RESTIC_REPOSITORY="+f.repo))
		}
		_, _ = run(t, opts, "")
		if !reached {
			t.Errorf("--repo %s %q did not reach restic", tt.kind, tt.repo)
		}
	}
}
