package jobs_test

import (
	"log/slog"
	"os/exec"
	"slices"
	"strings"
	"testing"
	"time"

	"filippo.io/age"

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
		Scratch: env.Root + "/scratch",
		Now:     func() time.Time { return time.Now().UTC() },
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
