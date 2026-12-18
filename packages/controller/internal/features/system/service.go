package system

import (
	"context"
	"fmt"
	"time"

	"backuperrr/controller/internal/notify"
)

type Notifier interface {
	Channels() []string
	Send(ctx context.Context, e notify.Event) error
}

type Service interface {
	Status(ctx context.Context) (Status, error)
	NotificationTest(ctx context.Context) error
}

type Settings struct {
	Version            string
	PublicURL          string
	AgentImage         string
	WorkerMissingAfter time.Duration
}

type service struct {
	repo     Repository
	notifier Notifier
	settings Settings
	now      func() time.Time
}

func NewService(repo Repository, notifier Notifier, settings Settings) Service {
	return &service{repo: repo, notifier: notifier, settings: settings, now: time.Now}
}

func (s *service) Status(ctx context.Context) (Status, error) {
	st := Status{
		WorkerLastSyncAt:  nil,
		WorkerVersion:     nil,
		ControllerVersion: s.settings.Version,
		NotifierChannels:  s.notifier.Channels(),
		PublicURL:         s.settings.PublicURL,
		AgentImage:        s.settings.AgentImage,
		WorkerMissing:     true,
	}
	lastSync, version, found, err := s.repo.WorkerState(ctx)
	if err != nil {
		return Status{}, err
	}
	if found {
		st.WorkerLastSyncAt = &lastSync
		st.WorkerVersion = &version
		st.WorkerMissing = s.now().Sub(lastSync) > s.settings.WorkerMissingAfter
	}
	return st, nil
}

func (s *service) NotificationTest(ctx context.Context) error {
	if len(s.notifier.Channels()) == 0 {
		return ErrNoNotifier
	}
	err := s.notifier.Send(ctx, notify.Event{
		Type:    notify.EventTest,
		Agent:   nil,
		Kind:    "test",
		Message: "Test notification from the backup controller. If you can read this, alerts reach you.",
		URL:     new(s.settings.PublicURL + "/system"),
		At:      s.now().UTC(),
	})
	if err != nil {
		return fmt.Errorf("%w: %w", ErrNotificationSend, err)
	}
	return nil
}
