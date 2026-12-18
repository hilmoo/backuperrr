package run

import "context"

type Service interface {
	List(ctx context.Context, appID string, limit int) ([]Run, error)
}

type service struct {
	repo Repository
}

func NewService(repo Repository) Service {
	return &service{repo: repo}
}

func (s *service) List(ctx context.Context, appID string, limit int) ([]Run, error) {
	return s.repo.ListByApp(ctx, appID, limit)
}
