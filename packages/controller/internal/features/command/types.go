package command

import "time"

type Command struct {
	ID          string
	AgentID     string
	Type        string
	SnapshotID  *string
	Status      string
	Result      *string
	DeliveredAt *time.Time
	FinishedAt  *time.Time
	CreatedAt   time.Time
}
