// Package appadd creates everything a new app needs. Secrets are generated on the operator's
// laptop; the controller receives only the app name, policy and the agent token's hash.
package appadd

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"time"

	"golang.org/x/crypto/bcrypt"

	"backuperrr/pkg/restic"
	"backuperrr/pkg/token"
)

type Options struct {
	Name     string
	Schedule string
	MaxAge   time.Duration
	OutDir   string
	// Repository, when set, is initialised and given the three keys, e.g.
	// rclone:s3:my-backups/<name>. It needs the operator's own storage credentials.
	Repository string
	// GatewayURL is the gateway as the agent reaches it, e.g. https://backup.example.com.
	GatewayURL string
	// ControllerURL is the controller API as the agent reaches it, e.g. https://backup.example.com/api.
	ControllerURL string
	Restic        restic.Runner
}

type Secrets struct {
	AgentRepoPassword    string
	WorkerRepoPassword   string
	RecoveryRepoPassword string
	GatewayPassword      string
	ControllerToken      string
}

func Generate() (Secrets, error) {
	var s Secrets
	for _, dst := range []*string{
		&s.AgentRepoPassword, &s.WorkerRepoPassword, &s.RecoveryRepoPassword, &s.GatewayPassword, &s.ControllerToken,
	} {
		v, err := token.Generate()
		if err != nil {
			return Secrets{}, err
		}
		*dst = v
	}
	return s, nil
}

// WriteFiles writes the agent Secret, the htpasswd line and the worker and recovery password
// files into opts.OutDir/<name>, readable only by the current user.
func WriteFiles(opts Options, s Secrets) (string, error) {
	dir := filepath.Join(opts.OutDir, opts.Name)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return "", err
	}
	hash, err := bcrypt.GenerateFromPassword([]byte(s.GatewayPassword), bcrypt.DefaultCost)
	if err != nil {
		return "", fmt.Errorf("htpasswd: %w", err)
	}
	gatewayRepo := fmt.Sprintf("rest:%s/%s/", opts.GatewayURL, opts.Name)
	if u := opts.GatewayURL; len(u) > 8 && u[:8] == "https://" {
		gatewayRepo = fmt.Sprintf("rest:https://%s:%s@%s/%s/", opts.Name, s.GatewayPassword, u[8:], opts.Name)
	}

	files := map[string]string{
		"agent-secret.yaml": fmt.Sprintf(agentSecretTemplate,
			opts.Name, opts.ControllerURL, s.ControllerToken, gatewayRepo, s.AgentRepoPassword),
		"htpasswd.line":     fmt.Sprintf("%s:%s\n", opts.Name, hash),
		"worker.password":   s.WorkerRepoPassword + "\n",
		"recovery.password": s.RecoveryRepoPassword + "\n",
	}
	for name, content := range files {
		if err = os.WriteFile(filepath.Join(dir, name), []byte(content), 0o600); err != nil {
			return "", err
		}
	}
	// TODO: encrypt worker.password for the worker (age or sops) instead of writing it in clear.
	return dir, nil
}

// InitRepo creates the repository with the recovery password, then adds the agent and worker
// passwords as extra keys, so nobody shares a password.
func InitRepo(ctx context.Context, opts Options, s Secrets, dir string) error {
	recovery := filepath.Join(dir, "recovery.password")
	r := opts.Restic
	r.Env = []string{"RESTIC_REPOSITORY=" + opts.Repository, "RESTIC_PASSWORD_FILE=" + recovery}
	if err := r.Init(ctx); err != nil {
		return err
	}
	agentPw := filepath.Join(dir, "agent.password.tmp")
	if err := os.WriteFile(agentPw, []byte(s.AgentRepoPassword+"\n"), 0o600); err != nil {
		return err
	}
	defer os.Remove(agentPw)
	for _, pw := range []string{agentPw, filepath.Join(dir, "worker.password")} {
		if err := r.AddKey(ctx, pw); err != nil {
			return err
		}
	}
	return nil
}

//nolint:gosec // a template with placeholders, not a credential
const agentSecretTemplate = `apiVersion: v1
kind: Secret
metadata:
  name: backup-agent
  namespace: %[1]s
type: Opaque
stringData:
  AGENT_CONTROLLER_URL: %[2]q
  AGENT_TOKEN: %[3]q
  RESTIC_REPOSITORY: %[4]q
  RESTIC_PASSWORD: %[5]q
`
