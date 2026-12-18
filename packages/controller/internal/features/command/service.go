package command

import "context"

type Service interface {
	List(ctx context.Context, agentID string, limit int) ([]Command, error)
}

type service struct {
	repo Repository
}

func NewService(repo Repository) Service {
	return &service{repo: repo}
}

func (s *service) List(ctx context.Context, agentID string, limit int) ([]Command, error) {
	return s.repo.ListByAgent(ctx, agentID, limit)
}
