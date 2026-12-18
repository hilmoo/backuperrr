package app

import (
	"context"
	"fmt"
	"regexp"

	"github.com/robfig/cron/v3"
)

// appNamePattern keeps names safe as a restic repo folder, gateway login and k8s label.
var appNamePattern = regexp.MustCompile(`^[a-z0-9]([a-z0-9-]{0,61}[a-z0-9])?$`)

type Service interface {
	Create(ctx context.Context, in CreateInput) (App, error)
	List(ctx context.Context) ([]App, error)
	UpdatePolicy(ctx context.Context, appID string, in PolicyInput) (App, error)
	RunNow(ctx context.Context, appID string) error
}

type service struct {
	repo Repository
}

func NewService(repo Repository) Service {
	return &service{repo: repo}
}

func (s *service) Create(ctx context.Context, in CreateInput) (App, error) {
	if !appNamePattern.MatchString(in.Name) {
		return App{}, fmt.Errorf("%w: %q must be lowercase letters, digits and dashes", ErrInvalidAppName, in.Name)
	}
	if err := validatePolicy(PolicyInput{Schedule: in.Schedule, MaxAge: in.MaxAge}); err != nil {
		return App{}, err
	}
	return s.repo.Create(ctx, in)
}

func (s *service) List(ctx context.Context) ([]App, error) {
	return s.repo.List(ctx)
}

func (s *service) UpdatePolicy(ctx context.Context, appID string, in PolicyInput) (App, error) {
	if err := validatePolicy(in); err != nil {
		return App{}, err
	}
	return s.repo.UpdatePolicy(ctx, appID, in)
}

func (s *service) RunNow(ctx context.Context, appID string) error {
	return s.repo.QueueRunNow(ctx, appID)
}

func validatePolicy(in PolicyInput) error {
	if _, err := cron.ParseStandard(in.Schedule); err != nil {
		return fmt.Errorf("%w: %w", ErrInvalidSchedule, err)
	}
	if in.MaxAge <= 0 {
		return ErrInvalidMaxAge
	}
	return nil
}
