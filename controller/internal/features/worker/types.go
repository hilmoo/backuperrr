package worker

import "time"

type SnapshotReport struct {
	App         string
	SnapshotID  string
	TakenAt     time.Time
	FirstSeenAt time.Time
}

type AlertReport struct {
	// App is empty for system-wide alerts.
	App     string
	Kind    string
	Message string
}

type ReportInput struct {
	Snapshots []SnapshotReport
	Alerts    []AlertReport
}
