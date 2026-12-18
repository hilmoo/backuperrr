package alert

import "context"

type Service interface {
	ListOpen(ctx context.Context) ([]Alert, error)
}

type service struct {
	repo Repository
}

func NewService(repo Repository) Service {
	return &service{repo: repo}
}

func (s *service) ListOpen(ctx context.Context) ([]Alert, error) {
	return s.repo.FindOpen(ctx)
}
