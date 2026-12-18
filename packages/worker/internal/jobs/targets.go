package jobs

import (
	"context"
	"fmt"
	"time"

	"backuperrr/pkg/restic"
	"backuperrr/worker/internal/store"
)

// Target is one repo the jobs maintain, from the static config or provisioned by the worker.
type Target struct {
	Name       string
	Repository string
	Env        []string
	Copy       *CopyTarget
	MaxAge     time.Duration
	Disabled   bool
	// CreatedAt is when the worker provisioned the repo; zero for static repos.
	CreatedAt time.Time
}

type CopyTarget struct {
	Repository string
	Env        []string
	// FromEnv opens the main repo as restic copy's source.
	FromEnv []string
}

// targets lists static repos first, then provisioned repos whose storage exists. A provisioned
// repo with the name of a static one is skipped: the static entry wins.
func (j *Jobs) targets(ctx context.Context) ([]Target, error) {
	var out []Target
	seen := map[string]bool{}
	for _, r := range j.Config.Repos {
		t := Target{
			Name:       r.Name,
			Repository: r.Repository,
			Env:        []string{"RESTIC_REPOSITORY=" + r.Repository, "RESTIC_PASSWORD_FILE=" + r.PasswordFile},
			Copy:       nil,
			MaxAge:     r.MaxAge,
			Disabled:   false,
			CreatedAt:  time.Time{},
		}
		if r.Copy != nil {
			t.Copy = &CopyTarget{
				Repository: r.Copy.Repository,
				Env: []string{
					"RESTIC_REPOSITORY=" + r.Copy.Repository,
					"RESTIC_PASSWORD_FILE=" + r.Copy.PasswordFile,
				},
				FromEnv: []string{
					"RESTIC_FROM_REPOSITORY=" + r.Repository,
					"RESTIC_FROM_PASSWORD_FILE=" + r.PasswordFile,
				},
			}
		}
		j.applyFleet(&t)
		seen[r.Name] = true
		out = append(out, t)
	}
	repos, err := j.Store.Repos(ctx)
	if err != nil {
		return nil, err
	}
	for _, r := range repos {
		if seen[r.Name] || r.Step == store.StepInit {
			continue
		}
		t, tErr := j.provisionedTarget(r)
		if tErr != nil {
			j.Logger.ErrorContext(ctx, "skipping repo: cannot open its password", "repo", r.Name, "error", tErr)
			continue
		}
		out = append(out, t)
	}
	return out, nil
}

func (j *Jobs) provisionedTarget(r store.Repo) (Target, error) {
	pw, err := j.Vault.Open(r.Password)
	if err != nil {
		return Target{}, fmt.Errorf("open password: %w", err)
	}
	t := Target{
		Name:       r.Name,
		Repository: r.Repository,
		Env:        []string{"RESTIC_REPOSITORY=" + r.Repository, "RESTIC_PASSWORD=" + pw},
		Copy:       nil,
		MaxAge:     0,
		Disabled:   false,
		CreatedAt:  r.CreatedAt,
	}
	if r.CopyRepository != "" && r.CopyPassword != "" {
		copyPw, copyErr := j.Vault.Open(r.CopyPassword)
		if copyErr != nil {
			return Target{}, fmt.Errorf("open copy password: %w", copyErr)
		}
		t.Copy = &CopyTarget{
			Repository: r.CopyRepository,
			Env:        []string{"RESTIC_REPOSITORY=" + r.CopyRepository, "RESTIC_PASSWORD=" + copyPw},
			FromEnv:    []string{"RESTIC_FROM_REPOSITORY=" + r.Repository, "RESTIC_FROM_PASSWORD=" + pw},
		}
	}
	j.applyFleet(&t)
	return t, nil
}

func (j *Jobs) applyFleet(t *Target) {
	a, ok := j.Fleet.Agent(t.Name)
	if !ok {
		return
	}
	t.Disabled = a.Disabled
	if a.MaxAge > 0 {
		t.MaxAge = a.MaxAge
	}
}

func (j *Jobs) runner(env []string) restic.Runner {
	r := j.Restic
	r.Env = env
	return r
}
