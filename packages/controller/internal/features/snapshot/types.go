package snapshot

import "time"

type Snapshot struct {
	ID          string
	AgentID     string
	SnapshotID  string
	TakenAt     time.Time
	FirstSeenAt time.Time
	Paths       []string
	Tags        []string
	CreatedAt   time.Time
}
