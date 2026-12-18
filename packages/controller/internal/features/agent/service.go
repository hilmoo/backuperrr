package agent

import (
	"context"
	"fmt"
	"time"

	"backuperrr/pkg/token"
)

type Service interface {
	Sync(ctx context.Context, appID string, in SyncInput) (SyncResult, error)
	AppIDByAgentToken(ctx context.Context, agentToken string) (string, error)
}

type service struct {
	repo Repository
	now  func() time.Time
}

func NewService(repo Repository) Service {
	return &service{repo: repo, now: time.Now}
}

// Sync records the agent's queued runs, then hands back a newer policy, if any, and the
// pending commands, which are marked delivered.
func (s *service) Sync(ctx context.Context, appID string, in SyncInput) (SyncResult, error) {
	for _, r := range in.Runs {
		if err := validateRun(r); err != nil {
			return SyncResult{}, err
		}
	}
	return s.repo.Sync(ctx, appID, in, s.now())
}

func (s *service) AppIDByAgentToken(ctx context.Context, agentToken string) (string, error) {
	return s.repo.FindAppIDByTokenHash(ctx, token.Hash(agentToken))
}

func validateRun(r RunReport) error {
	switch r.Status {
	case RunStatusOK:
		if r.SnapshotID == nil {
			return fmt.Errorf("%w: run %s is ok but has no snapshot", ErrInvalidReport, r.ID)
		}
	case RunStatusFailed:
	default:
		return fmt.Errorf("%w: run %s has unknown status %q", ErrInvalidReport, r.ID, r.Status)
	}
	if r.FinishedAt.Before(r.StartedAt) {
		return fmt.Errorf("%w: run %s finished before it started", ErrInvalidReport, r.ID)
	}
	return nil
}
