package alert

import "time"

type Alert struct {
	ID         string
	AppID      *string
	Source     string
	Kind       string
	Message    string
	ResolvedAt *time.Time
	CreatedAt  time.Time
}
