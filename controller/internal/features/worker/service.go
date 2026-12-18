package worker

import (
	"context"
	"fmt"
)

type Service interface {
	Report(ctx context.Context, in ReportInput) error
}

type service struct {
	repo Repository
}

func NewService(repo Repository) Service {
	return &service{repo: repo}
}

// Report stores first-seen snapshots and opens worker alerts. Resending a snapshot is harmless.
func (s *service) Report(ctx context.Context, in ReportInput) error {
	for _, a := range in.Alerts {
		if a.Kind == "" || a.Kind == "unspecified" {
			return fmt.Errorf("%w: alert without a kind", ErrInvalidReport)
		}
	}
	return s.repo.SaveReport(ctx, in)
}
