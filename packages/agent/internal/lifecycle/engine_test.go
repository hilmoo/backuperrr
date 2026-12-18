package lifecycle_test

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"sync"
	"testing"

	"backuperrr/agent/internal/lifecycle"
	"backuperrr/pkg/restic"
)

type recorder struct {
	mu    sync.Mutex
	calls []string
}

func (r *recorder) add(s string) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.calls = append(r.calls, s)
}

type fakeSource struct {
	lifecycle.Base

	name    string
	rec     *recorder
	failPre bool
	path    string
}

func (f *fakeSource) PreBackup(_ context.Context, b lifecycle.Backup) (lifecycle.Plan, error) {
	f.rec.add("pre:" + f.name)
	if f.failPre {
		return lifecycle.Plan{}, errors.New("boom")
	}
	return lifecycle.Plan{Paths: []string{b.Staging}, Excludes: nil, Tags: nil}, nil
}

func (f *fakeSource) PostBackup(_ context.Context, _ lifecycle.Backup, o lifecycle.Outcome) error {
	f.rec.add("post:" + f.name + ":" + map[bool]string{true: "ok", false: "failed"}[o.OK])
	return nil
}

func (f *fakeSource) VerifyRestore(_ context.Context, r lifecycle.Restore) error {
	f.rec.add("verify_restore:" + f.name)
	if _, err := os.Stat(r.PathFor(f.path)); err != nil {
		return err
	}
	return nil
}

type fakeRestic struct {
	rec      *recorder
	fail     bool
	restored string
	backedUp []string
	includes []string
}

func (f *fakeRestic) Backup(_ context.Context, opts restic.BackupOptions) (restic.BackupSummary, error) {
	f.rec.add("restic:backup")
	f.backedUp = opts.Paths
	if f.fail {
		return restic.BackupSummary{}, errors.New("restic exited 1")
	}
	if !slices.Contains(opts.Tags, "agent:dev") {
		return restic.BackupSummary{}, errors.New("missing agent tag")
	}
	return restic.BackupSummary{
		SnapshotID:      "snap",
		DataAdded:       1,
		FilesNew:        1,
		FilesChanged:    0,
		TotalFiles:      1,
		TotalBytes:      1,
		DurationSeconds: 0,
	}, nil
}

func (f *fakeRestic) Restore(_ context.Context, _, target string, includes ...string) error {
	f.rec.add("restic:restore")
	f.includes = includes
	dst := filepath.Join(target, f.restored)
	if err := os.MkdirAll(filepath.Dir(dst), 0o700); err != nil {
		return err
	}
	return os.WriteFile(dst, []byte("x"), 0o600)
}

func hook(rec *recorder, name string, fail bool) []lifecycle.Hook {
	cmd := "true"
	if fail {
		cmd = "false"
	}
	rec.add("hook-def:" + name)
	return []lifecycle.Hook{{Run: []string{cmd}, Timeout: 0}}
}

func newEngine(t *testing.T, rec *recorder, r *fakeRestic, sources ...*fakeSource) *lifecycle.Engine {
	t.Helper()
	named := make([]lifecycle.NamedSource, 0, len(sources))
	for _, s := range sources {
		named = append(named, lifecycle.NamedSource{Name: s.name, Source: s})
	}
	return &lifecycle.Engine{
		Agent:   "dev",
		Sources: named,
		Hooks: lifecycle.Hooks{
			PreBackup: nil, PostBackup: hook(rec, "post", false), OnFailure: hook(rec, "fail", false),
			PreRestore: nil, PostRestore: nil,
		},
		Restic:       r,
		StagingDir:   t.TempDir(),
		RestoreDir:   t.TempDir(),
		KeepRestores: 1,
		Manifest:     nil,
		Root:         "",
	}
}

func TestBackupRunsPostBackupInReverseOrder(t *testing.T) {
	t.Parallel()
	rec := &recorder{mu: sync.Mutex{}, calls: nil}
	a := &fakeSource{Base: lifecycle.Base{}, name: "a", rec: rec, failPre: false, path: ""}
	b := &fakeSource{Base: lifecycle.Base{}, name: "b", rec: rec, failPre: false, path: ""}
	e := newEngine(t, rec, &fakeRestic{rec: rec, fail: false, restored: "", backedUp: nil, includes: nil}, a, b)

	res := e.Backup(t.Context(), "run-1")
	if !res.OK || res.SnapshotID != "snap" {
		t.Fatalf("Backup() = %+v", res)
	}
	want := []string{"hook-def:post", "hook-def:fail", "pre:a", "pre:b", "restic:backup", "post:b:ok", "post:a:ok"}
	if !slices.Equal(rec.calls, want) {
		t.Errorf("calls = %v, want %v", rec.calls, want)
	}
}

func TestBackupFailureStillCleansUpStartedSources(t *testing.T) {
	t.Parallel()
	rec := &recorder{mu: sync.Mutex{}, calls: nil}
	a := &fakeSource{Base: lifecycle.Base{}, name: "a", rec: rec, failPre: false, path: ""}
	b := &fakeSource{Base: lifecycle.Base{}, name: "b", rec: rec, failPre: true, path: ""}
	c := &fakeSource{Base: lifecycle.Base{}, name: "c", rec: rec, failPre: false, path: ""}
	e := newEngine(t, rec, &fakeRestic{rec: rec, fail: false, restored: "", backedUp: nil, includes: nil}, a, b, c)

	res := e.Backup(t.Context(), "run-1")
	if res.OK || res.FailedStep != lifecycle.StepPrepare {
		t.Fatalf("Backup() = %+v, want failure at prepare", res)
	}
	if slices.Contains(rec.calls, "restic:backup") || slices.Contains(rec.calls, "pre:c") {
		t.Errorf("ran past the failing source: %v", rec.calls)
	}
	tail := rec.calls[len(rec.calls)-2:]
	if !slices.Equal(tail, []string{"post:b:failed", "post:a:failed"}) {
		t.Errorf("post_backup calls = %v, want b then a with the failed outcome", tail)
	}
}

func TestBackupHookFailureIsAWarningAfterAGoodBackup(t *testing.T) {
	t.Parallel()
	rec := &recorder{mu: sync.Mutex{}, calls: nil}
	a := &fakeSource{Base: lifecycle.Base{}, name: "a", rec: rec, failPre: false, path: ""}
	e := newEngine(t, rec, &fakeRestic{rec: rec, fail: false, restored: "", backedUp: nil, includes: nil}, a)
	e.Hooks.PostBackup = hook(rec, "post", true)

	res := e.Backup(t.Context(), "run-1")
	if !res.OK || len(res.Warnings) != 1 {
		t.Fatalf("Backup() = %+v, want ok with one warning", res)
	}
}

func TestRestoreVerifiesIntoAFreshFolderAndKeepsOnlyTheNewest(t *testing.T) {
	t.Parallel()
	rec := &recorder{mu: sync.Mutex{}, calls: nil}
	a := &fakeSource{Base: lifecycle.Base{}, name: "a", rec: rec, failPre: false, path: "/data/file"}
	r := &fakeRestic{rec: rec, fail: false, restored: "/data/file", backedUp: nil, includes: nil}
	e := newEngine(t, rec, r, a)

	for _, id := range []string{"0001", "0002"} {
		res := e.Restore(
			t.Context(),
			lifecycle.RestoreRequest{RunID: id, SnapshotID: "snap", InPlace: false, Sources: nil},
		)
		if !res.OK || res.RestorePath != filepath.Join(e.RestoreDir, id) {
			t.Fatalf("Restore(%s) = %+v", id, res)
		}
	}
	entries, err := os.ReadDir(e.RestoreDir)
	if err != nil || len(entries) != 1 || entries[0].Name() != "0002" {
		t.Fatalf("restore dir = %v, %v; want only the newest restore", entries, err)
	}

	r.restored = "/elsewhere"
	res := e.Restore(
		t.Context(),
		lifecycle.RestoreRequest{RunID: "0003", SnapshotID: "snap", InPlace: false, Sources: nil},
	)
	if res.OK || res.FailedStep != lifecycle.StepVerifyRestore {
		t.Fatalf("Restore() with a missing file = %+v, want verify_restore failure", res)
	}
}

func TestOverlaps(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		a, b string
		want bool
	}{
		{"/restore", "/data", false},
		{"/data/restore", "/data", true},
		{"/data", "/data/x", true},
		{"/data2", "/data", false},
		{"/data", "/data/", true},
	} {
		if got := lifecycle.Overlaps(tc.a, tc.b); got != tc.want {
			t.Errorf("Overlaps(%q, %q) = %v, want %v", tc.a, tc.b, got, tc.want)
		}
	}
}

func TestRunArgvExpandsVarsAndTimesOut(t *testing.T) {
	t.Parallel()
	out, err := lifecycle.RunArgv(t.Context(), []string{"echo", "${BACKUP_STAGING}", "$HOME"},
		lifecycle.Vars{"BACKUP_STAGING": "/staging/db"}, 0)
	if err != nil || out != "/staging/db "+os.Getenv("HOME")+"\n" {
		t.Fatalf("RunArgv() = %q, %v", out, err)
	}
	if _, err = lifecycle.RunArgv(t.Context(), []string{"sleep", "5"}, nil, 50e6); err == nil {
		t.Error("RunArgv() did not time out")
	}
	if _, err = lifecycle.RunArgv(t.Context(), []string{"false"}, nil, 0); err == nil {
		t.Error("RunArgv() ignored a non-zero exit")
	}
}

func TestBackupWritesTheManifestIntoTheSnapshotAndRemovesItAfter(t *testing.T) {
	t.Parallel()
	rec := &recorder{mu: sync.Mutex{}, calls: nil}
	a := &fakeSource{Base: lifecycle.Base{}, name: "a", rec: rec, failPre: false, path: ""}
	r := &fakeRestic{rec: rec, fail: false, restored: "", backedUp: nil, includes: nil}
	e := newEngine(t, rec, r, a)
	e.Manifest = []byte(`{"version":1}`)

	if res := e.Backup(t.Context(), "run-1"); !res.OK {
		t.Fatalf("Backup() = %+v", res)
	}
	path := filepath.Join(e.StagingDir, lifecycle.ManifestFile)
	if !slices.Contains(r.backedUp, path) {
		t.Errorf("backed up %v, want %s among them", r.backedUp, path)
	}
	if _, err := os.Stat(path); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("manifest still in staging after the backup: %v", err)
	}
}

func noRestore() lifecycle.Restore {
	return lifecycle.Restore{RunID: "", SnapshotID: "", Restored: "", Staging: "", InPlace: false, Root: ""}
}

type livePathSource struct {
	lifecycle.Base

	live    string
	seen    lifecycle.Restore
	written string
}

func (s *livePathSource) LivePaths() []string { return []string{s.live} }

func (s *livePathSource) PostRestore(_ context.Context, r lifecycle.Restore) error {
	s.seen = r
	s.written = r.LivePath(s.live)
	return nil
}

func TestInPlaceRestoreUnderRootRestoresOnlySelectedSources(t *testing.T) {
	t.Parallel()
	rec := &recorder{mu: sync.Mutex{}, calls: nil}
	r := &fakeRestic{rec: rec, fail: false, restored: "/data/file", backedUp: nil, includes: nil}
	e := newEngine(t, rec, r)
	picked := &livePathSource{Base: lifecycle.Base{}, live: "/data", seen: noRestore(), written: ""}
	other := &livePathSource{Base: lifecycle.Base{}, live: "/other", seen: noRestore(), written: ""}
	e.Sources = []lifecycle.NamedSource{{Name: "picked", Source: picked}, {Name: "other", Source: other}}
	e.Root = t.TempDir()
	out := filepath.Join(t.TempDir(), "root")
	e.Hooks.PostRestore = []lifecycle.Hook{{Run: []string{"sh", "-c", `printf %s "$BACKUP_ROOT" > ` + out}, Timeout: 0}}

	res := e.Restore(t.Context(), lifecycle.RestoreRequest{
		RunID: "0001", SnapshotID: "snap", InPlace: true, Sources: []string{"picked"},
	})
	if !res.OK {
		t.Fatalf("Restore() = %+v", res)
	}
	if picked.written != filepath.Join(e.Root, "/data") || picked.seen.Root != e.Root {
		t.Errorf("PostRestore wrote to %s with root %q", picked.written, picked.seen.Root)
	}
	if other.written != "" {
		t.Errorf("restored the unselected source to %s", other.written)
	}
	want := []string{
		filepath.Join(e.StagingDir, lifecycle.ManifestFile),
		"/data",
		filepath.Join(e.StagingDir, "picked"),
	}
	if !slices.Equal(r.includes, want) {
		t.Errorf("includes = %v, want %v", r.includes, want)
	}
	if got, err := os.ReadFile(out); err != nil || string(got) != e.Root {
		t.Errorf("post_restore hook saw BACKUP_ROOT = %q, %v; want %s", got, err, e.Root)
	}
}
