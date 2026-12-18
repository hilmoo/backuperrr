//go:build e2e

package e2e_test

import (
	"path"
	"testing"

	modelsv1 "proto/models/v1"

	"backuperrr/e2e/harness"
)

const (
	filesSource = `  - name: data
    driver: files
    files:
      paths: [/data/app]
      excludes: ["*.tmp"]
`
	manifestRewrittenEveryRun = 1
	secretMode                = 0o600
	plainMode                 = 0o644
)

func appSeed() harness.Seed {
	return harness.Seed{
		Files: []harness.File{
			{Path: "app/a.txt", Content: []byte("alpha\n"), Mode: plainMode},
			{Path: "app/nested/deep/b.txt", Content: []byte("beta\n"), Mode: plainMode},
			{Path: "app/secret.txt", Content: []byte("s3cret\n"), Mode: secretMode},
			{Path: "app/cache/x.tmp", Content: []byte("scratch\n"), Mode: plainMode},
		},
		Script: "ln -s nested/deep/b.txt app/link",
	}
}

func newFilesAgent(t *testing.T, readOnly bool) *harness.Agent {
	t.Helper()
	vol := stack.NewVolume(t, "files")
	stack.SeedVolume(t, vol, appSeed())
	return stack.NewAgent(t, harness.AgentSpec{
		Image:  harness.AgentImage(),
		Config: agentYAML(filesSource),
		Env:    nil,
		Mounts: []harness.Mount{{Volume: vol, Target: "/data", ReadOnly: readOnly}},
	})
}

func TestFiles(t *testing.T) {
	t.Parallel()
	a := newFilesAgent(t, false)
	seed := a.Tree(t, "/data/app")
	if seed["link"].Link != "nested/deep/b.txt" || seed["secret.txt"].Mode.Perm() != secretMode {
		t.Fatalf("seed tree = %+v", seed)
	}
	inSnapshot := without(seed, "cache/x.tmp")
	var snap *modelsv1.SnapshotModelBase

	inOrder(t,
		step{"backup", func(t *testing.T) {
			snap = a.WaitSnapshot(t, a.RunNowAndWait(t))
			assertTags(t, snap, "agent:"+a.Name, "source:data")
		}},
		step{"unchanged second backup", func(t *testing.T) {
			run := a.RunNowAndWait(t)
			if n := run.GetFilesNew() + run.GetFilesChanged(); n != manifestRewrittenEveryRun {
				t.Errorf("unchanged backup saw %d new or changed files, want only the manifest", n)
			}
		}},
		step{"UI restore", func(t *testing.T) {
			restore := a.RestoreAndWait(t, snap.GetSnapshotId())
			assertTree(t, "restored tree", a.Tree(t, path.Join(restore.GetRestorePath(), "data/app")), inSnapshot)
			assertTree(t, "live tree", a.Tree(t, "/data/app"), seed)
		}},
		step{"in-place", func(t *testing.T) {
			a.Exec(
				t,
				"sh",
				"-c",
				"rm -r /data/app/nested && echo changed > /data/app/a.txt && echo x > /data/app/stray",
			)
			if code, out := a.InPlaceRestore(t, snap.GetSnapshotId()); code != 0 {
				t.Fatalf("in-place restore exited %d:\n%s", code, out)
			}
			assertTree(t, "live tree", a.Tree(t, "/data/app"), inSnapshot)
			assertNoSwapLeftovers(t, a.Tree(t, "/data"), "app")
		}},
		step{"recover", func(t *testing.T) {
			rec := a.Recover(t, harness.RecoverSpec{
				Snapshot: snap.GetSnapshotId(), Root: "/clean", Env: nil, Args: nil, Mounts: nil, User: "", Yes: true,
			})
			if rec.Code != 0 {
				t.Fatalf("recover exited %d:\n%s", rec.Code, rec.Output)
			}
			assertTree(t, "recovered tree", copyTree(t, rec, "/clean/data/app"), inSnapshot)
			if state := copyTree(t, rec, "/state"); len(state) != 1 {
				t.Errorf("recover wrote into the state dir: %v", state)
			}
		}},
		step{"failure: missing path", func(t *testing.T) {
			a.Exec(t, "mv", "/data/app", "/data/app-moved")
			run := a.RunNowExpectFailure(t)
			if run.GetFailedStep() != modelsv1.DbSchemaRunFailedStep_DB_SCHEMA_RUN_FAILED_STEP_VALIDATE {
				t.Errorf("failed at %s, want validate: %s", run.GetFailedStep(), run.GetError())
			}
			a.WaitAlert(t, modelsv1.DbSchemaAlertKind_DB_SCHEMA_ALERT_KIND_RUN_FAILED)

			a.Exec(t, "mv", "/data/app-moved", "/data/app")
			a.RunNowAndWait(t)
			a.WaitAlertResolved(t, modelsv1.DbSchemaAlertKind_DB_SCHEMA_ALERT_KIND_RUN_FAILED)
		}},
	)
}

func TestFilesReadOnlySource(t *testing.T) {
	t.Parallel()
	a := newFilesAgent(t, true)
	a.WaitSnapshot(t, a.RunNowAndWait(t))
}

func copyTree(t *testing.T, rec harness.Recovered, dir string) harness.Tree {
	t.Helper()
	tree, err := harness.CopyTree(t.Context(), rec.Container, dir)
	if err != nil {
		t.Fatal(err)
	}
	return tree
}
