// Package notify tells people about alerts through generic channels: a JSON webhook and SMTP.
// Vendor services (ntfy, Telegram, …) can sit behind the webhook.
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
	// Agent is empty for system-wide alerts.
	Agent   string    `json:"agent,omitempty"`
	Kind    string    `json:"kind"`
	Message string    `json:"message"`
	URL     string    `json:"url,omitempty"`
	At      time.Time `json:"at"`
}

type Channel interface {
	Name() string
	Send(ctx context.Context, e Event) error
}

// Notifier fans an event out to every channel. With no channels, Send does nothing.
type Notifier struct {
	channels []Channel
}

func New(channels ...Channel) *Notifier {
	return &Notifier{channels: channels}
}

// Channels lists the configured channel names; empty means nobody is told about failures.
func (n *Notifier) Channels() []string {
	names := make([]string, 0, len(n.channels))
	for _, c := range n.channels {
		names = append(names, c.Name())
	}
	return names
}

// Send delivers e on every channel and returns the joined errors of the ones that failed.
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
	if e.Agent != "" {
		subject += " on " + e.Agent
	}
	return subject
}
