package alert

import (
	"context"
	"time"
)

type Service interface {
	List(ctx context.Context, in ListInput) ([]Alert, error)
	Resolve(ctx context.Context, alertID string) error
}

type service struct {
	repo Repository
	now  func() time.Time
}

func NewService(repo Repository) Service {
	return &service{repo: repo, now: time.Now}
}

func (s *service) List(ctx context.Context, in ListInput) ([]Alert, error) {
	return s.repo.List(ctx, in)
}

func (s *service) Resolve(ctx context.Context, alertID string) error {
	return s.repo.Resolve(ctx, alertID, s.now())
}
