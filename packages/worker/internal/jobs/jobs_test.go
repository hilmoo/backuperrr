package jobs_test

import (
	"bytes"
	"io/fs"
	"log/slog"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"filippo.io/age"

	"backuperrr/pkg/restic"
	"backuperrr/pkg/seal"
	"backuperrr/worker/internal/board"
	"backuperrr/worker/internal/fleet"
	"backuperrr/worker/internal/jobs"
	"backuperrr/worker/internal/provision"
	"backuperrr/worker/internal/testenv"
)

func newJobs(env *testenv.Env, b *board.Board) *jobs.Jobs {
	return &jobs.Jobs{
		Config: env.Config,
		Restic: env.Restic,
		Store:  env.Store,
		Vault:  env.Vault,
		Board:  b,
		Fleet:  fleet.New(),
		Logger: slog.New(
			slog.DiscardHandler,
		),
		Scratch:     env.Root + "/scratch",
		Now:         func() time.Time { return time.Now().UTC() },
		LoginSettle: 0,
	}
}

func provisionDev(t *testing.T, env *testenv.Env) seal.AgentCredentials {
	t.Helper()
	agent, err := age.GenerateHybridIdentity()
	if err != nil {
		t.Fatal(err)
	}
	p := env.Provisioner()
	req := provision.Request{AgentID: "a1", Name: "dev", PublicKey: agent.Recipient().String(), CredentialsVersion: 1}
	if err = p.Provision(t.Context(), req); err != nil {
		t.Fatal(err)
	}
	r, err := env.Store.Repo(t.Context(), "dev")
	if err != nil {
		t.Fatal(err)
	}
	var creds seal.AgentCredentials
	if err = seal.Open(r.SealedCredentials, &creds, agent); err != nil {
		t.Fatal(err)
	}
	creds.Repository = r.Repository
	return creds
}

func backup(t *testing.T, env *testenv.Env, creds seal.AgentCredentials, path string, extra ...string) {
	t.Helper()
	args := append([]string{"backup", "--json", "--host", "dev"}, extra...)
	cmd := exec.CommandContext(t.Context(), "restic", append(args, path)...)
	cmd.Env = append(cmd.Environ(), env.Runner(creds.Repository, creds.Password).Env...)
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("restic backup: %v: %s", err, out)
	}
}

func TestBackdatedJunkStopsPruningAndForgetsNothingReal(t *testing.T) {
	t.Parallel()
	env := testenv.New(t)
	ctx := t.Context()
	creds := provisionDev(t, env)
	b := board.New()
	j := newJobs(env, b)

	backup(t, env, creds, env.WriteFile(t, "data/real.txt", "real"))
	j.Freshness(ctx)
	if held, _ := env.Store.Held(ctx, "dev"); held {
		t.Fatal("a fresh backup put the repo on hold")
	}

	junk := env.WriteFile(t, "data/junk.txt", "junk")
	for days := 1; days <= 5; days++ {
		dated := time.Now().AddDate(0, 0, -days).Format("2006-01-02") + " 23:59:00"
		backup(t, env, creds, junk, "--time", dated)
	}
	j.Freshness(ctx)
	if held, _ := env.Store.Held(ctx, "dev"); !held {
		t.Fatal("backdated junk did not put the repo on hold")
	}
	alerts := b.Pending()
	if !slices.ContainsFunc(alerts, func(a board.Alert) bool {
		return a.Kind == board.SnapshotDateMismatch && a.Open && strings.Contains(a.Message, "hold clear dev")
	}) {
		t.Errorf("no open snapshot_date_mismatch alert: %+v", alerts)
	}

	j.Prune(ctx)
	snaps, err := env.Runner(creds.Repository, creds.Password).Snapshots(ctx)
	if err != nil || len(snaps) != 6 {
		t.Fatalf("snapshots after prune = %d, %v; want all 6 kept while on hold", len(snaps), err)
	}
}

func TestCopyAndDrill(t *testing.T) {
	t.Parallel()
	env := testenv.New(t)
	ctx := t.Context()
	creds := provisionDev(t, env)
	b := board.New()
	j := newJobs(env, b)
	backup(t, env, creds, env.WriteFile(t, "data/a.txt", "hello"))
	env.WriteFile(t, "data/sub/b.txt", "world")
	backup(t, env, creds, env.Root+"/data")
	j.Freshness(ctx)

	j.Copy(ctx)
	j.Drill(ctx)
	for _, a := range b.Pending() {
		if a.Open {
			t.Errorf("open alert after copy and drill: %+v", a)
		}
	}
	r, _ := env.Store.Repo(ctx, "dev")
	copyPw, err := env.Vault.Open(r.CopyPassword)
	if err != nil {
		t.Fatal(err)
	}
	copied, err := env.Runner(r.CopyRepository, copyPw).Snapshots(ctx)
	if err != nil || len(copied) != 2 || copied[0].Original == "" {
		t.Fatalf("copy repo snapshots = %+v, %v", copied, err)
	}
}

// twoSnapshotsOneToForget leaves dev with two snapshots and j.Now late enough that retention
// forgets the older one; it returns the IDs oldest first.
func twoSnapshotsOneToForget(t *testing.T, env *testenv.Env, j *jobs.Jobs, creds seal.AgentCredentials) []string {
	t.Helper()
	ctx := t.Context()
	base := time.Now().UTC().Truncate(24 * time.Hour).Add(12 * time.Hour)
	for i, content := range []string{"first", "second"} {
		taken := base.Add(time.Duration(2*i) * time.Minute)
		backup(t, env, creds, env.WriteFile(t, "data/"+content+".txt", content),
			"--time", taken.In(time.Local).Format(time.DateTime))
		j.Now = func() time.Time { return taken.Add(time.Minute) }
		j.Freshness(ctx)
	}
	snaps, err := env.Runner(creds.Repository, creds.Password).Snapshots(ctx)
	if err != nil || len(snaps) != 2 {
		t.Fatalf("snapshots = %d, %v; want 2", len(snaps), err)
	}
	slices.SortFunc(snaps, func(a, b restic.Snapshot) int { return a.Time.Compare(b.Time) })
	j.Now = func() time.Time { return base.AddDate(0, 0, 30) }
	return []string{snaps[0].ID, snaps[1].ID}
}

func largestPack(t *testing.T, repo string) string {
	t.Helper()
	var largest string
	var size int64
	err := filepath.WalkDir(filepath.Join(repo, "data"), func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		info, err := d.Info()
		if err == nil && info.Size() > size {
			largest, size = path, info.Size()
		}
		return err
	})
	if err != nil || largest == "" {
		t.Fatalf("no pack under %s: %v", repo, err)
	}
	return largest
}

func assertGatewayLogin(t *testing.T, env *testenv.Env) {
	t.Helper()
	b, err := os.ReadFile(env.Config.GatewayHtpasswd)
	if err != nil || !strings.Contains(string(b), "dev:") {
		t.Errorf("htpasswd after prune = %q, %v; want the dev login back", b, err)
	}
}

func TestPruneStopsWhenDataCheckFails(t *testing.T) {
	t.Parallel()
	env := testenv.New(t)
	ctx := t.Context()
	creds := provisionDev(t, env)
	b := board.New()
	j := newJobs(env, b)
	ids := twoSnapshotsOneToForget(t, env, j, creds)

	pack := largestPack(t, creds.Repository)
	if err := os.Chmod(pack, 0o600); err != nil {
		t.Fatal(err)
	}
	f, err := os.OpenFile(pack, os.O_WRONLY, 0)
	if err != nil {
		t.Fatal(err)
	}
	info, _ := f.Stat()
	if _, err = f.WriteAt(bytes.Repeat([]byte{0xff}, 64), info.Size()/2); err != nil {
		t.Fatal(err)
	}
	_ = f.Close()

	j.Prune(ctx)

	if !slices.ContainsFunc(b.Pending(), func(a board.Alert) bool {
		return a.Repo == "dev" && a.Kind == board.CheckFailed && a.Open
	}) {
		t.Errorf("no open check_failed alert for dev: %+v", b.Pending())
	}
	snaps, err := env.Runner(creds.Repository, creds.Password).Snapshots(ctx)
	if err != nil || len(snaps) != len(ids) {
		t.Errorf("snapshots after prune = %d, %v; want both kept", len(snaps), err)
	}
	if _, err = os.Stat(pack); err != nil {
		t.Errorf("the corrupted pack is gone: %v", err)
	}
	assertGatewayLogin(t, env)
}

func TestPruneRunsAfterCleanDataCheck(t *testing.T) {
	t.Parallel()
	env := testenv.New(t)
	ctx := t.Context()
	creds := provisionDev(t, env)
	b := board.New()
	j := newJobs(env, b)
	ids := twoSnapshotsOneToForget(t, env, j, creds)

	j.Prune(ctx)

	snaps, err := env.Runner(creds.Repository, creds.Password).Snapshots(ctx)
	if err != nil || len(snaps) != 1 || snaps[0].ID != ids[1] {
		t.Errorf("snapshots after prune = %+v, %v; want only the newer %s", snaps, err, ids[1])
	}
	if slices.ContainsFunc(b.Pending(), func(a board.Alert) bool { return a.Open }) {
		t.Errorf("open alerts after a clean prune: %+v", b.Pending())
	}
	assertGatewayLogin(t, env)
}
