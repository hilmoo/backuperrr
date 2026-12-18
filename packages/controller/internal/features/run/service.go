package run

import "context"

type Service interface {
	List(ctx context.Context, in ListInput) ([]Run, error)
	Get(ctx context.Context, runID string) (Run, error)
}

type service struct {
	repo Repository
}

func NewService(repo Repository) Service {
	return &service{repo: repo}
}

func (s *service) List(ctx context.Context, in ListInput) ([]Run, error) {
	return s.repo.ListByAgent(ctx, in)
}

func (s *service) Get(ctx context.Context, runID string) (Run, error) {
	return s.repo.FindByID(ctx, runID)
}
