package provision_test

import (
	"errors"
	"os"
	"strings"
	"testing"

	"filippo.io/age"

	"backuperrr/pkg/seal"
	"backuperrr/worker/internal/provision"
	"backuperrr/worker/internal/store"
	"backuperrr/worker/internal/testenv"
)

func agentKey(t *testing.T) *age.HybridIdentity {
	t.Helper()
	id, err := age.GenerateHybridIdentity()
	if err != nil {
		t.Fatal(err)
	}
	return id
}

func TestProvisionCreatesReposKeysLoginAndSealedBundles(t *testing.T) {
	t.Parallel()
	env := testenv.New(t)
	ctx := t.Context()
	agent := agentKey(t)
	p := env.Provisioner()

	req := provision.Request{AgentID: "a1", Name: "dev", PublicKey: agent.Recipient().String(), CredentialsVersion: 1}
	if err := p.Provision(ctx, req); err != nil {
		t.Fatalf("Provision() error = %v", err)
	}
	r, err := env.Store.Repo(ctx, "dev")
	if err != nil || r.Step != store.StepSealed {
		t.Fatalf("repo = %+v, %v", r, err)
	}
	for _, sealed := range []string{r.Password, r.AgentPassword, r.RecoveryPassword} {
		if strings.Contains(sealed, "AGE ENCRYPTED") == false {
			t.Fatal("a stored password is not encrypted")
		}
	}

	var creds seal.AgentCredentials
	if err = seal.Open(r.SealedCredentials, &creds, agent); err != nil {
		t.Fatalf("agent cannot open its credentials: %v", err)
	}
	if !strings.HasPrefix(creds.Repository, "rest:https://dev:") ||
		!strings.HasSuffix(creds.Repository, "/restic/dev/") {
		t.Errorf("agent repository = %q", creds.Repository)
	}
	if _, err = env.Runner(r.Repository, creds.Password).Snapshots(ctx); err != nil {
		t.Errorf("agent password does not open the main repo: %v", err)
	}

	var kit seal.RecoveryKit
	if err = seal.Open(r.SealedRecovery, &kit, env.Operator); err != nil {
		t.Fatalf("operator cannot open the recovery kit: %v", err)
	}
	if kit.GatewayRepository != creds.Repository {
		t.Errorf("kit gateway repository = %q, want the agent's %q", kit.GatewayRepository, creds.Repository)
	}
	for _, repo := range []string{kit.Repository, kit.CopyRepository} {
		if _, err = env.Runner(repo, kit.RecoveryPassword).Snapshots(ctx); err != nil {
			t.Errorf("recovery password does not open %s: %v", repo, err)
		}
	}
	login, _ := os.ReadFile(env.Config.GatewayHtpasswd)
	if !strings.HasPrefix(string(login), "dev:$2") {
		t.Errorf("htpasswd = %q", login)
	}

	if err = p.Provision(ctx, req); err != nil {
		t.Errorf("repeating Provision() = %v, want a no-op", err)
	}
}

func TestProvisionRefusesAnUnknownExistingRepo(t *testing.T) {
	t.Parallel()
	env := testenv.New(t)
	ctx := t.Context()
	if err := env.Runner(env.Config.StorageRoot+"/legacy", "someone-elses").Init(ctx); err != nil {
		t.Fatal(err)
	}
	err := env.Provisioner().Provision(ctx, provision.Request{
		AgentID: "a1", Name: "legacy", PublicKey: agentKey(t).Recipient().String(), CredentialsVersion: 1,
	})
	if !errors.Is(err, provision.ErrRepoExists) {
		t.Fatalf("Provision() = %v, want ErrRepoExists", err)
	}
}

func TestReprovisionAddsAKeyForTheNewAgentKey(t *testing.T) {
	t.Parallel()
	env := testenv.New(t)
	ctx := t.Context()
	p := env.Provisioner()
	first := provision.Request{
		AgentID:            "a1",
		Name:               "dev",
		PublicKey:          agentKey(t).Recipient().String(),
		CredentialsVersion: 1,
	}
	if err := p.Provision(ctx, first); err != nil {
		t.Fatal(err)
	}
	if err := p.MarkReported(ctx, "dev"); err != nil {
		t.Fatal(err)
	}

	newKey := agentKey(t)
	second := provision.Request{
		AgentID:            "a1",
		Name:               "dev",
		PublicKey:          newKey.Recipient().String(),
		CredentialsVersion: 2,
	}
	if err := p.Provision(ctx, second); err != nil {
		t.Fatalf("re-provision: %v", err)
	}
	r, _ := env.Store.Repo(ctx, "dev")
	var creds seal.AgentCredentials
	if err := seal.Open(r.SealedCredentials, &creds, newKey); err != nil || creds.Version != 2 {
		t.Fatalf("new credentials = %+v, %v", creds, err)
	}
	if _, err := env.Runner(r.Repository, creds.Password).Snapshots(ctx); err != nil {
		t.Errorf("new agent password does not open the repo: %v", err)
	}
}
