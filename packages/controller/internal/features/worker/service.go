package worker

import (
	"context"
	"fmt"
	"log/slog"
	"time"
)

type Service interface {
	Sync(ctx context.Context, in SyncInput) (SyncResult, error)
}

type service struct {
	repo   Repository
	logger *slog.Logger
	now    func() time.Time
}

func NewService(repo Repository, logger *slog.Logger) Service {
	return &service{repo: repo, logger: logger, now: time.Now}
}

// Sync stores what the worker did and found, and hands back the agents to provision. Reports
// about repos the controller does not know are skipped, not refused: the worker may also
// manage repos made by hand.
func (s *service) Sync(ctx context.Context, in SyncInput) (SyncResult, error) {
	for _, a := range in.Alerts {
		if a.Kind == "" || a.Kind == "unspecified" {
			return SyncResult{}, fmt.Errorf("%w: alert without a kind", ErrInvalidReport)
		}
	}
	for _, p := range in.Provisioned {
		if p.SealedCredentials == "" || p.SealedRecovery == "" || p.CredentialsVersion <= 0 {
			return SyncResult{}, fmt.Errorf(
				"%w: provisioned agent %s is missing credentials",
				ErrInvalidReport,
				p.AgentID,
			)
		}
	}
	res, err := s.repo.Sync(ctx, in, s.now())
	if err != nil {
		return SyncResult{}, err
	}
	for _, msg := range res.Skipped {
		s.logger.WarnContext(ctx, "worker sync: skipped", "reason", msg)
	}
	return res, nil
}
