// Package provision creates an agent's repo and credentials. The worker is the key authority: it
// generates every password, keeps its own encrypted, and hands the agent and the operator their
// share sealed to their public keys, so the controller only ever relays ciphertext.
package provision

import (
	"context"
	"errors"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"time"

	"filippo.io/age"

	"backuperrr/pkg/restic"
	"backuperrr/pkg/seal"
	"backuperrr/pkg/token"
	"backuperrr/worker/internal/config"
	"backuperrr/worker/internal/htpasswd"
	"backuperrr/worker/internal/store"
)

// StepRekey adds a new agent key to an existing repo after the agent enrolled with a new key.
const StepRekey store.Step = "rekey"

var ErrRepoExists = errors.New("repo exists; adopt it with backup-worker adopt")

type Request struct {
	AgentID            string
	Name               string
	PublicKey          string
	CredentialsVersion int64
}

// Vault encrypts the worker's copies of repo passwords to the worker's own identity.
type Vault struct {
	Identity  age.Identity
	Recipient string
}

func (v Vault) Seal(secret string) (string, error) { return seal.Seal(secret, v.Recipient) }

func (v Vault) Open(sealed string) (string, error) {
	var s string
	err := seal.Open(sealed, &s, v.Identity)
	return s, err
}

type Provisioner struct {
	Config  config.Config
	Store   *store.Store
	Vault   Vault
	Restic  restic.Runner
	Scratch string
	Now     func() time.Time
}

// Provision runs the remaining steps for req and saves progress after each, so a crash resumes.
// It ends with the sealed credentials stored and waiting to be reported.
func (p *Provisioner) Provision(ctx context.Context, req Request) error {
	if err := p.Config.CanProvision(); err != nil {
		return err
	}
	if _, err := seal.ParseRecipient(req.PublicKey); err != nil {
		return err
	}
	r, err := p.start(ctx, req)
	if err != nil {
		return err
	}
	for r.Step != store.StepSealed && r.Step != store.StepReported && r.Step != store.StepAdopted {
		next, stepErr := p.step(ctx, &r)
		if stepErr != nil {
			return fmt.Errorf("%s: %w", r.Step, stepErr)
		}
		r.Step = next
		if err = p.Store.SaveRepo(ctx, r); err != nil {
			return err
		}
	}
	return nil
}

func (p *Provisioner) start(ctx context.Context, req Request) (store.Repo, error) {
	r, err := p.Store.Repo(ctx, req.Name)
	if errors.Is(err, store.ErrRepoNotFound) {
		return p.newRepo(ctx, req)
	}
	if err != nil {
		return store.Repo{}, err
	}
	finished := r.Step == store.StepReported || r.Step == store.StepSealed || r.Step == store.StepAdopted
	if finished && req.CredentialsVersion <= r.CredentialsVersion && r.PublicKey == req.PublicKey {
		return r, nil
	}
	if finished {
		agentPw, genErr := p.sealedSecret()
		if genErr != nil {
			return store.Repo{}, genErr
		}
		gatewayPw, genErr := p.sealedSecret()
		if genErr != nil {
			return store.Repo{}, genErr
		}
		r.AgentPassword, r.GatewayPassword, r.Step = agentPw, gatewayPw, StepRekey
	}
	r.AgentID, r.PublicKey, r.CredentialsVersion = req.AgentID, req.PublicKey, req.CredentialsVersion
	return r, p.Store.SaveRepo(ctx, r)
}

func (p *Provisioner) newRepo(ctx context.Context, req Request) (store.Repo, error) {
	repository := joinRepo(p.Config.StorageRoot, req.Name)
	probe := p.Restic
	probe.Env = []string{"RESTIC_REPOSITORY=" + repository, "RESTIC_PASSWORD=probe-for-an-existing-repo"}
	if _, err := probe.Exists(ctx); restic.ExitCode(err) != restic.ExitRepoNotFound {
		if err == nil || restic.ExitCode(err) == restic.ExitWrongPassword {
			return store.Repo{}, ErrRepoExists
		}
		return store.Repo{}, fmt.Errorf("probe %s: %w", repository, err)
	}
	r := store.Repo{
		Name: req.Name, AgentID: req.AgentID, Repository: repository, CopyRepository: "",
		Password: "", CopyPassword: "", AgentPassword: "", RecoveryPassword: "", GatewayPassword: "",
		PublicKey: req.PublicKey, CredentialsVersion: req.CredentialsVersion, Step: store.StepInit,
		SealedCredentials: "", SealedRecovery: "", CreatedAt: p.Now(),
	}
	if p.Config.CopyRoot != "" {
		r.CopyRepository = joinRepo(p.Config.CopyRoot, req.Name)
	}
	for _, dst := range []*string{&r.Password, &r.CopyPassword, &r.AgentPassword, &r.RecoveryPassword, &r.GatewayPassword} {
		s, err := p.sealedSecret()
		if err != nil {
			return store.Repo{}, err
		}
		*dst = s
	}
	return r, p.Store.SaveRepo(ctx, r)
}

func (p *Provisioner) step(ctx context.Context, r *store.Repo) (store.Step, error) {
	switch r.Step {
	case store.StepInit:
		return store.StepKeys, p.initRepo(ctx, *r)
	case store.StepKeys:
		return store.StepGateway, p.addKeys(ctx, *r)
	case StepRekey:
		main, err := p.runner(r.Repository, r.Password)
		if err != nil {
			return "", err
		}
		return store.StepGateway, p.addKey(ctx, main, r.AgentPassword)
	case store.StepGateway:
		pw, err := p.Vault.Open(r.GatewayPassword)
		if err != nil {
			return "", err
		}
		if err = htpasswd.Set(p.Config.GatewayHtpasswd, r.Name, pw); err != nil {
			return "", err
		}
		return store.StepSealed, p.seal(r)
	case store.StepSealed, store.StepReported, store.StepAdopted:
		return r.Step, nil
	}
	return "", fmt.Errorf("unknown step %q", r.Step)
}

// seal makes the agent's and the operator's bundles from the stored passwords.
func (p *Provisioner) seal(r *store.Repo) error {
	agentPw, err := p.Vault.Open(r.AgentPassword)
	if err != nil {
		return err
	}
	gatewayPw, err := p.Vault.Open(r.GatewayPassword)
	if err != nil {
		return err
	}
	gatewayRepo, err := gatewayRepository(p.Config.GatewayURL, r.Name, gatewayPw)
	if err != nil {
		return err
	}
	r.SealedCredentials, err = seal.Seal(seal.AgentCredentials{
		Version: r.CredentialsVersion, Agent: r.Name, Repository: gatewayRepo, Password: agentPw,
	}, r.PublicKey)
	if err != nil {
		return err
	}
	recoveryPw := ""
	if r.RecoveryPassword != "" {
		if recoveryPw, err = p.Vault.Open(r.RecoveryPassword); err != nil {
			return err
		}
	}
	r.SealedRecovery, err = seal.Seal(seal.RecoveryKit{
		Agent: r.Name, Repository: r.Repository, CopyRepository: r.CopyRepository,
		RecoveryPassword: recoveryPw, CredentialsVersion: r.CredentialsVersion,
	}, p.Config.RecoveryRecipients...)
	return err
}

// MarkReported records that the controller accepted the sealed bundles.
func (p *Provisioner) MarkReported(ctx context.Context, name string) error {
	r, err := p.Store.Repo(ctx, name)
	if err != nil {
		return err
	}
	r.Step = store.StepReported
	return p.Store.SaveRepo(ctx, r)
}

func (p *Provisioner) initRepo(ctx context.Context, r store.Repo) error {
	main, err := p.runner(r.Repository, r.Password)
	if err != nil {
		return err
	}
	if err = main.Init(ctx); err != nil {
		if ok, _ := main.Exists(ctx); !ok {
			return err
		}
	}
	return nil
}

func (p *Provisioner) addKeys(ctx context.Context, r store.Repo) error {
	main, err := p.runner(r.Repository, r.Password)
	if err != nil {
		return err
	}
	if err = p.addKey(ctx, main, r.AgentPassword); err != nil {
		return err
	}
	if err = p.addKey(ctx, main, r.RecoveryPassword); err != nil {
		return err
	}
	if r.CopyRepository == "" {
		return nil
	}
	mainPw, err := p.Vault.Open(r.Password)
	if err != nil {
		return err
	}
	copyRepo, err := p.runner(r.CopyRepository, r.CopyPassword)
	if err != nil {
		return err
	}
	from := []string{"RESTIC_FROM_REPOSITORY=" + r.Repository, "RESTIC_FROM_PASSWORD=" + mainPw}
	if err = copyRepo.InitCopyOf(ctx, from); err != nil {
		if ok, _ := copyRepo.Exists(ctx); !ok {
			return fmt.Errorf("init copy repo: %w", err)
		}
	}
	return p.addKey(ctx, copyRepo, r.RecoveryPassword)
}

func (p *Provisioner) addKey(ctx context.Context, repo restic.Runner, sealedPassword string) error {
	pw, err := p.Vault.Open(sealedPassword)
	if err != nil {
		return err
	}
	if err = os.MkdirAll(p.Scratch, 0o700); err != nil {
		return err
	}
	f, err := os.CreateTemp(p.Scratch, "key-*")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	if _, err = f.WriteString(pw); err != nil {
		_ = f.Close()
		return err
	}
	if err = f.Close(); err != nil {
		return err
	}
	return repo.AddKey(ctx, filepath.Clean(f.Name()))
}

// runner opens a repo with the worker's own password for it.
func (p *Provisioner) runner(repository, sealedPassword string) (restic.Runner, error) {
	r := p.Restic
	pw, err := p.Vault.Open(sealedPassword)
	if err != nil {
		return r, err
	}
	r.Env = []string{"RESTIC_REPOSITORY=" + repository, "RESTIC_PASSWORD=" + pw}
	return r, nil
}

func (p *Provisioner) sealedSecret() (string, error) {
	s, err := token.Generate()
	if err != nil {
		return "", err
	}
	return p.Vault.Seal(s)
}

func joinRepo(root, name string) string {
	return strings.TrimRight(root, "/") + "/" + name
}

// gatewayRepository is the restic repository string an agent uses: the gateway URL with the
// agent's login, pointing at its private repo folder.
func gatewayRepository(gatewayURL, name, password string) (string, error) {
	u, err := url.Parse(gatewayURL)
	if err != nil {
		return "", fmt.Errorf("gateway_url: %w", err)
	}
	u.User = url.UserPassword(name, password)
	u.Path = strings.TrimRight(u.Path, "/") + "/" + name + "/"
	return "rest:" + u.String(), nil
}
