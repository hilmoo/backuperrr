package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"
)

// Step is how far provisioning got; each step is saved so a crash resumes instead of starting over.
type Step string

const (
	StepInit     Step = "init"
	StepKeys     Step = "keys"
	StepGateway  Step = "gateway"
	StepSealed   Step = "sealed"
	StepReported Step = "reported"
	// StepAdopted marks a repo made by hand and adopted with the CLI.
	StepAdopted Step = "adopted"
)

var ErrRepoNotFound = errors.New("store: repo not found")

// Repo is a repo the worker manages. Password fields hold age ciphertext sealed to the worker's
// own identity, never plain text.
type Repo struct {
	Name               string
	AgentID            string
	Repository         string
	CopyRepository     string
	Password           string
	CopyPassword       string
	AgentPassword      string
	RecoveryPassword   string
	GatewayPassword    string
	PublicKey          string
	CredentialsVersion int64
	Step               Step
	SealedCredentials  string
	SealedRecovery     string
	CreatedAt          time.Time
}

const repoColumns = `name, agent_id, repository, copy_repository, password, copy_password, agent_password,
	recovery_password, gateway_password, public_key, credentials_version, step, sealed_credentials,
	sealed_recovery, created_at`

func (s *Store) SaveRepo(ctx context.Context, r Repo) error {
	_, err := s.db.ExecContext(ctx, `INSERT INTO repos (`+repoColumns+`)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
		ON CONFLICT (name) DO UPDATE SET agent_id = excluded.agent_id, repository = excluded.repository,
			copy_repository = excluded.copy_repository, password = excluded.password,
			copy_password = excluded.copy_password, agent_password = excluded.agent_password,
			recovery_password = excluded.recovery_password, gateway_password = excluded.gateway_password,
			public_key = excluded.public_key, credentials_version = excluded.credentials_version,
			step = excluded.step, sealed_credentials = excluded.sealed_credentials,
			sealed_recovery = excluded.sealed_recovery`,
		r.Name, r.AgentID, r.Repository, r.CopyRepository, r.Password, r.CopyPassword, r.AgentPassword,
		r.RecoveryPassword, r.GatewayPassword, r.PublicKey, r.CredentialsVersion, string(r.Step),
		r.SealedCredentials, r.SealedRecovery, r.CreatedAt.Unix())
	if err != nil {
		return fmt.Errorf("store: save repo %s: %w", r.Name, err)
	}
	return nil
}

func (s *Store) Repo(ctx context.Context, name string) (Repo, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT `+repoColumns+` FROM repos WHERE name = ?`, name)
	if err != nil {
		return Repo{}, fmt.Errorf("store: read repo: %w", err)
	}
	repos, err := scanRepos(rows)
	if err != nil {
		return Repo{}, err
	}
	if len(repos) == 0 {
		return Repo{}, fmt.Errorf("%w: %s", ErrRepoNotFound, name)
	}
	return repos[0], nil
}

func (s *Store) Repos(ctx context.Context) ([]Repo, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT `+repoColumns+` FROM repos ORDER BY name`)
	if err != nil {
		return nil, fmt.Errorf("store: list repos: %w", err)
	}
	return scanRepos(rows)
}

// DeleteRepo forgets everything about a repo. It does not touch storage.
func (s *Store) DeleteRepo(ctx context.Context, name string) error {
	for _, q := range []string{
		`DELETE FROM repos WHERE name = ?`, `DELETE FROM seen_snapshots WHERE repo = ?`,
		`DELETE FROM copy_snapshots WHERE repo = ?`, `DELETE FROM listings WHERE repo = ?`,
		`DELETE FROM holds WHERE repo = ?`,
	} {
		if _, err := s.db.ExecContext(ctx, q, name); err != nil {
			return fmt.Errorf("store: delete repo: %w", err)
		}
	}
	return nil
}

func scanRepos(rows *sql.Rows) ([]Repo, error) {
	defer rows.Close()
	var out []Repo
	for rows.Next() {
		var r Repo
		var step string
		var created int64
		if err := rows.Scan(&r.Name, &r.AgentID, &r.Repository, &r.CopyRepository, &r.Password, &r.CopyPassword,
			&r.AgentPassword, &r.RecoveryPassword, &r.GatewayPassword, &r.PublicKey, &r.CredentialsVersion, &step,
			&r.SealedCredentials, &r.SealedRecovery, &created); err != nil {
			return nil, fmt.Errorf("store: %w", err)
		}
		r.Step, r.CreatedAt = Step(step), time.Unix(created, 0).UTC()
		out = append(out, r)
	}
	return out, rows.Err()
}
