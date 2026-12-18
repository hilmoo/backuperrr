package agent

import "time"

type RunStatus string

const (
	RunStatusOK     RunStatus = "ok"
	RunStatusFailed RunStatus = "failed"
)

type CommandType string

type RunReport struct {
	ID         string
	Status     RunStatus
	SnapshotID *string
	BytesAdded *int64
	Error      *string
	StartedAt  time.Time
	FinishedAt time.Time
}

type SyncInput struct {
	App          string
	AgentVersion string
	// PolicyVersion is the version the agent has cached; 0 when it has none.
	PolicyVersion int64
	Runs          []RunReport
}

type Policy struct {
	Version  int64
	Schedule string
	MaxAge   time.Duration
}

type Command struct {
	ID   string
	Type CommandType
}

type SyncResult struct {
	// Policy is set only when the controller has a newer version than the agent.
	Policy   *Policy
	Commands []Command
}
