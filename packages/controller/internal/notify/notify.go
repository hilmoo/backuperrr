package notify

import (
	"context"
	"errors"
	"fmt"
	"time"
)

type EventType string

const (
	EventOpened   EventType = "opened"
	EventResolved EventType = "resolved"
	EventReminder EventType = "reminder"
	EventTest     EventType = "test"
)

type Event struct {
	Type EventType `json:"event"`
	// Agent is nil for system-wide alerts.
	Agent   *string   `json:"agent,omitempty"`
	Kind    string    `json:"kind"`
	Message string    `json:"message"`
	URL     *string   `json:"url,omitempty"`
	At      time.Time `json:"at"`
}

type Channel interface {
	Name() string
	Send(ctx context.Context, e Event) error
}

// Notifier with no channels sends nothing.
type Notifier struct {
	channels []Channel
}

func New(channels ...Channel) *Notifier {
	return &Notifier{channels: channels}
}

func (n *Notifier) Channels() []string {
	names := make([]string, 0, len(n.channels))
	for _, c := range n.channels {
		names = append(names, c.Name())
	}
	return names
}

// Send tries every channel and joins the errors of those that failed.
func (n *Notifier) Send(ctx context.Context, e Event) error {
	var errs []error
	for _, c := range n.channels {
		if err := c.Send(ctx, e); err != nil {
			errs = append(errs, fmt.Errorf("%s: %w", c.Name(), err))
		}
	}
	return errors.Join(errs...)
}

func (e Event) subject() string {
	subject := fmt.Sprintf("[backup] %s: %s", e.Type, e.Kind)
	if e.Agent != nil {
		subject += " on " + *e.Agent
	}
	return subject
}
