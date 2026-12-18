package agent

import "time"

type (
	Status      string
	CommandType string
)

const (
	StatusPending  Status = "pending"
	StatusEnrolled Status = "enrolled"
	StatusReady    Status = "ready"
	StatusDisabled Status = "disabled"

	CommandRunNow  CommandType = "run_now"
	CommandCancel  CommandType = "cancel"
	CommandRestore CommandType = "restore"
)

// Retention is what the agent's policy asks the worker to keep. Nil fields ask for nothing
// beyond the worker's minimum.
type Retention struct {
	KeepWithin  *time.Duration
	KeepDaily   *int64
	KeepWeekly  *int64
	KeepMonthly *int64
}

type Policy struct {
	Version   int64
	Schedule  string
	MaxAge    time.Duration
	Enabled   bool
	Retention Retention
}

type LastBackup struct {
	RunID      string
	Status     string
	SnapshotID *string
	FinishedAt time.Time
}

type Agent struct {
	ID                 string
	Name               string
	Status             Status
	PublicKey          *string
	KeyFingerprint     *string
	EnrollmentResetAt  *time.Time
	CredentialsVersion int64
	Hostname           *string
	AgentVersion       *string
	ConfigJSON         *string
	ConfigHash         *string
	ConfigChangedAt    *time.Time
	LastSyncAt         *time.Time
	DisabledAt         *time.Time
	CreatedAt          time.Time
	Policy             Policy
	LastBackup         *LastBackup
	OpenAlerts         int64
	RecoveryKitPending bool
}

type CreateInput struct {
	Name     string
	Schedule string
	MaxAge   time.Duration
}

type Created struct {
	Agent Agent
	Token string
}

type PolicyInput struct {
	Schedule  string
	MaxAge    time.Duration
	Enabled   bool
	Retention Retention
}

type RecoveryKit struct {
	AgentName          string
	Ciphertext         string
	CredentialsVersion int64
	DownloadedAt       *time.Time
	CreatedAt          time.Time
}
