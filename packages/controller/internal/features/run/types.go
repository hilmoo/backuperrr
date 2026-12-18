package run

import "time"

type Run struct {
	ID           string
	AgentID      string
	Kind         string
	Trigger      string
	CommandID    *string
	Status       string
	FailedStep   *string
	SnapshotID   *string
	BytesAdded   *int64
	FilesNew     *int64
	FilesChanged *int64
	TotalFiles   *int64
	TotalBytes   *int64
	DurationMs   *int64
	RestorePath  *string
	Error        *string
	Warnings     *string
	StartedAt    time.Time
	FinishedAt   time.Time
	ReceivedAt   time.Time
}

type ListInput struct {
	AgentID string
	// Kind filters by run kind; nil lists every kind.
	Kind  *string
	Limit int
}
