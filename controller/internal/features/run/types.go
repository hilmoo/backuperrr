package run

import "time"

type Status string

const (
	StatusOK     Status = "ok"
	StatusFailed Status = "failed"
)

type Run struct {
	ID         string
	AppID      string
	Status     Status
	SnapshotID *string
	BytesAdded *int64
	Error      *string
	StartedAt  time.Time
	FinishedAt time.Time
	ReceivedAt time.Time
}
