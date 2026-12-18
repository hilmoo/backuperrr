package worker

import "time"

type Provisioned struct {
	AgentID            string
	CredentialsVersion int64
	SealedCredentials  string
	SealedRecovery     string
}

type ProvisionFailure struct {
	AgentID string
	Message string
}

type SnapshotReport struct {
	Agent       string
	SnapshotID  string
	TakenAt     time.Time
	FirstSeenAt time.Time
	Paths       []string
	Tags        []string
}

type AlertReport struct {
	// Agent is empty for system-wide alerts.
	Agent   string
	Kind    string
	Message string
	Open    bool
}

type SyncInput struct {
	Version         string
	Provisioned     []Provisioned
	ProvisionFailed []ProvisionFailure
	Snapshots       []SnapshotReport
	Alerts          []AlertReport
}

type ProvisionRequest struct {
	AgentID            string
	Name               string
	PublicKey          string
	CredentialsVersion int64
}

type AgentRef struct {
	AgentID string
	Name    string
	Status  string
	MaxAge  time.Duration
}

type RetentionRequest struct {
	Name              string
	KeepWithinSeconds *int64
	KeepDaily         *int64
	KeepWeekly        *int64
	KeepMonthly       *int64
}

type SyncResult struct {
	Provision []ProvisionRequest
	Agents    []AgentRef
	Retention []RetentionRequest
	// Skipped explains parts of the report that were ignored, e.g. snapshots of repos the
	// controller does not know.
	Skipped []string
}
