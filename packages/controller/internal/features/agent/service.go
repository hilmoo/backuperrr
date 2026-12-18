package agent

import (
	"context"
	"fmt"
	"regexp"
	"time"

	"github.com/robfig/cron/v3"

	"backuperrr/pkg/token"
)

// namePattern keeps names safe as a restic repo folder and a gateway login.
var namePattern = regexp.MustCompile(`^[a-z0-9][a-z0-9-]{1,62}$`)

type Service interface {
	Create(ctx context.Context, in CreateInput) (Created, error)
	List(ctx context.Context) ([]Agent, error)
	Get(ctx context.Context, agentID string) (Agent, error)
	UpdatePolicy(ctx context.Context, agentID string, in PolicyInput) (Agent, error)
	RunNow(ctx context.Context, agentID string) (string, error)
	Cancel(ctx context.Context, agentID string) (string, error)
	Restore(ctx context.Context, agentID, snapshotID string) (string, error)
	Disable(ctx context.Context, agentID string) (Agent, error)
	Enable(ctx context.Context, agentID string) (Agent, error)
	RotateToken(ctx context.Context, agentID string) (string, error)
	ResetEnrollment(ctx context.Context, agentID string) (Agent, error)
	RecoveryKit(ctx context.Context, agentID string) (RecoveryKit, error)
	MarkRecoveryKitSaved(ctx context.Context, agentID string) error
	Delete(ctx context.Context, agentID string) error
}

type service struct {
	repo Repository
	now  func() time.Time
}

func NewService(repo Repository) Service {
	return &service{repo: repo, now: time.Now}
}

// Create registers an agent and returns its token. Only the token's hash is stored, so this is
// the only time anyone sees it.
func (s *service) Create(ctx context.Context, in CreateInput) (Created, error) {
	if !namePattern.MatchString(in.Name) {
		return Created{}, fmt.Errorf(
			"%w: %q must be 2-63 lowercase letters, digits and dashes, starting with a letter or digit",
			ErrInvalidAgentName, in.Name)
	}
	policy := PolicyInput{
		Schedule:  in.Schedule,
		MaxAge:    in.MaxAge,
		Enabled:   true,
		Retention: Retention{KeepWithin: nil, KeepDaily: nil, KeepWeekly: nil, KeepMonthly: nil},
	}
	if err := validatePolicy(policy); err != nil {
		return Created{}, err
	}
	tok, err := token.Generate()
	if err != nil {
		return Created{}, err
	}
	a, err := s.repo.Create(ctx, in.Name, token.Hash(tok), policy)
	if err != nil {
		return Created{}, err
	}
	return Created{Agent: a, Token: tok}, nil
}

func (s *service) List(ctx context.Context) ([]Agent, error) {
	return s.repo.List(ctx)
}

func (s *service) Get(ctx context.Context, agentID string) (Agent, error) {
	return s.repo.Get(ctx, agentID)
}

func (s *service) UpdatePolicy(ctx context.Context, agentID string, in PolicyInput) (Agent, error) {
	if err := validatePolicy(in); err != nil {
		return Agent{}, err
	}
	return s.repo.UpdatePolicy(ctx, agentID, in)
}

func (s *service) RunNow(ctx context.Context, agentID string) (string, error) {
	if _, err := s.activeAgent(ctx, agentID); err != nil {
		return "", err
	}
	return s.repo.QueueCommand(ctx, agentID, CommandRunNow, nil, s.now())
}

func (s *service) Cancel(ctx context.Context, agentID string) (string, error) {
	if _, err := s.activeAgent(ctx, agentID); err != nil {
		return "", err
	}
	return s.repo.QueueCommand(ctx, agentID, CommandCancel, nil, s.now())
}

// Restore queues a restore into the agent's restore directory. The agent never restores over
// live data on a controller command.
func (s *service) Restore(ctx context.Context, agentID, snapshotID string) (string, error) {
	a, err := s.activeAgent(ctx, agentID)
	if err != nil {
		return "", err
	}
	if a.Status != StatusReady {
		return "", ErrAgentNotReady
	}
	fullID, err := s.repo.FindSnapshot(ctx, agentID, snapshotID)
	if err != nil {
		return "", err
	}
	return s.repo.QueueCommand(ctx, agentID, CommandRestore, &fullID, s.now())
}

func (s *service) Disable(ctx context.Context, agentID string) (Agent, error) {
	now := s.now()
	return s.repo.SetStatus(ctx, agentID, StatusDisabled, &now)
}

func (s *service) Enable(ctx context.Context, agentID string) (Agent, error) {
	a, err := s.repo.Get(ctx, agentID)
	if err != nil {
		return Agent{}, err
	}
	if a.Status != StatusDisabled {
		return a, nil
	}
	return s.repo.SetStatus(ctx, agentID, statusAfterEnable(a.PublicKey, a.CredentialsVersion), nil)
}

func (s *service) RotateToken(ctx context.Context, agentID string) (string, error) {
	tok, err := token.Generate()
	if err != nil {
		return "", err
	}
	if err = s.repo.UpdateTokenHash(ctx, agentID, token.Hash(tok)); err != nil {
		return "", err
	}
	return tok, nil
}

func (s *service) ResetEnrollment(ctx context.Context, agentID string) (Agent, error) {
	return s.repo.ResetEnrollment(ctx, agentID, s.now())
}

func (s *service) RecoveryKit(ctx context.Context, agentID string) (RecoveryKit, error) {
	return s.repo.LatestRecoveryKit(ctx, agentID)
}

func (s *service) MarkRecoveryKitSaved(ctx context.Context, agentID string) error {
	return s.repo.MarkRecoveryKitSaved(ctx, agentID, s.now())
}

// Delete removes a disabled agent from the controller only. Its repo stays on storage, and the
// worker keeps applying its minimum retention until someone deletes it on the backup box.
func (s *service) Delete(ctx context.Context, agentID string) error {
	a, err := s.repo.Get(ctx, agentID)
	if err != nil {
		return err
	}
	if a.Status != StatusDisabled {
		return ErrAgentNotDisabled
	}
	return s.repo.Delete(ctx, agentID)
}

func (s *service) activeAgent(ctx context.Context, agentID string) (Agent, error) {
	a, err := s.repo.Get(ctx, agentID)
	if err != nil {
		return Agent{}, err
	}
	if a.Status == StatusDisabled {
		return Agent{}, ErrAgentDisabled
	}
	return a, nil
}

func statusAfterEnable(publicKey *string, credentialsVersion int64) Status {
	switch {
	case publicKey == nil:
		return StatusPending
	case credentialsVersion == 0:
		return StatusEnrolled
	default:
		return StatusReady
	}
}

func validatePolicy(in PolicyInput) error {
	if _, err := cron.ParseStandard(in.Schedule); err != nil {
		return fmt.Errorf("%w: %w", ErrInvalidSchedule, err)
	}
	if in.MaxAge <= 0 {
		return ErrInvalidMaxAge
	}
	r := in.Retention
	if r.KeepWithin != nil && *r.KeepWithin < 0 {
		return ErrInvalidRetention
	}
	for _, v := range []*int64{r.KeepDaily, r.KeepWeekly, r.KeepMonthly} {
		if v != nil && *v < 0 {
			return ErrInvalidRetention
		}
	}
	return nil
}
