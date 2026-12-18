package app

import "time"

type Policy struct {
	Version  int64
	Schedule string
	MaxAge   time.Duration
}

type App struct {
	ID           string
	Name         string
	AgentVersion *string
	LastSyncAt   *time.Time
	CreatedAt    time.Time
	Policy       Policy
}

type CreateInput struct {
	Name      string
	TokenHash string
	Schedule  string
	MaxAge    time.Duration
}

type PolicyInput struct {
	Schedule string
	MaxAge   time.Duration
}
