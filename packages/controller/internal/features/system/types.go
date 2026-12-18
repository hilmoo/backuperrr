package system

import "time"

type Status struct {
	WorkerLastSyncAt  *time.Time
	WorkerVersion     *string
	WorkerMissing     bool
	ControllerVersion string
	NotifierChannels  []string
	PublicURL         string
	AgentImage        string
}
