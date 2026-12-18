package agentsync

import "time"

type (
	AgentStatus   string
	RunKind       string
	RunTrigger    string
	RunStatus     string
	CommandType   string
	CommandStatus string
)

const (
	AgentStatusPending  AgentStatus = "pending"
	AgentStatusEnrolled AgentStatus = "enrolled"
	AgentStatusReady    AgentStatus = "ready"
	AgentStatusDisabled AgentStatus = "disabled"

	RunKindBackup  RunKind = "backup"
	RunKindRestore RunKind = "restore"

	RunStatusOK     RunStatus = "ok"
	RunStatusFailed RunStatus = "failed"

	CommandStatusDone   CommandStatus = "done"
	CommandStatusFailed CommandStatus = "failed"
)

type Agent struct {
	ID                 string
	Name               string
	Status             AgentStatus
	PublicKey          *string
	EnrollmentResetAt  *time.Time
	CredentialsVersion int64
	SealedCredentials  *string
	ConfigHash         *string
}

type EnrollInput struct {
	PublicKey    string
	Hostname     string
	AgentVersion string
}

type EnrollResult struct {
	AgentName      string
	KeyFingerprint string
	Status         AgentStatus
}

type RunReport struct {
	ID           string
	Kind         RunKind
	Trigger      RunTrigger
	CommandID    *string
	Status       RunStatus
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
}

type CommandResult struct {
	ID     string
	Status CommandStatus
	Result *string
}

type SyncInput struct {
	AgentVersion       string
	Hostname           string
	PolicyVersion      int64
	CredentialsVersion int64
	ConfigHash         string
	ConfigJSON         *string
	Runs               []RunReport
	CommandResults     []CommandResult
}

type Policy struct {
	Version  int64
	Schedule string
	MaxAge   time.Duration
	Enabled  bool
}

type Credentials struct {
	Version int64
	Sealed  string
}

type Command struct {
	ID         string
	Type       CommandType
	SnapshotID *string
}

type SyncResult struct {
	AgentName    string
	Policy       *Policy
	Credentials  *Credentials
	ConfigWanted bool
	Commands     []Command
}

// SyncOutcome is a stored sync: the reply for the agent plus the runs seen for the first time.
type SyncOutcome struct {
	Result  SyncResult
	NewRuns []RunReport
}

type AlertChange struct {
	Kind    string
	Open    bool
	Message string
}

// AnomalyThresholds decide when a backup changed suspiciously much compared with the median of
// the agent's recent ok backups.
type AnomalyThresholds struct {
	// History is how many earlier ok backups form the baseline.
	History int
	// MinHistory is the fewest earlier ok backups needed before judging.
	MinHistory int
	// ChangedRatio is the share of total files that may change before it is suspicious.
	ChangedRatio float64
	// ChangedFactor is how many times the median number of changed files is suspicious.
	ChangedFactor float64
	// AddedFactor is how many times the median of data added is suspicious.
	AddedFactor float64
	// AddedMinBytes is the least data added that can count as suspicious.
	AddedMinBytes int64
}
