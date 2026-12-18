package alert

import "time"

type Alert struct {
	ID         string
	AgentID    *string
	AgentName  *string
	Source     string
	Kind       string
	Message    string
	Count      int64
	LastSeenAt time.Time
	ResolvedAt *time.Time
	CreatedAt  time.Time
}

type ListInput struct {
	OpenOnly bool
	// AgentID filters by agent; nil lists alerts about every agent and the system.
	AgentID *string
}
