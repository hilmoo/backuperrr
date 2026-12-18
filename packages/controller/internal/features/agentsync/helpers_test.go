package agentsync //nolint:testpackage // shared helpers for the internal tests

import "time"

func noAnomaly() AnomalyThresholds {
	return AnomalyThresholds{
		History: 0, MinHistory: 0, ChangedRatio: 0, ChangedFactor: 0, AddedFactor: 0, AddedMinBytes: 0,
	}
}

func syncInput(runs ...RunReport) SyncInput {
	return SyncInput{
		AgentVersion:       "1",
		Hostname:           "h",
		PolicyVersion:      0,
		CredentialsVersion: 0,
		ConfigHash:         "x",
		ConfigJSON:         nil,
		Runs:               runs,
		CommandResults:     nil,
	}
}

func runReport(id string, kind RunKind, status RunStatus, at time.Time) RunReport {
	r := RunReport{
		ID:           id,
		Kind:         kind,
		Trigger:      "schedule",
		CommandID:    nil,
		Status:       status,
		FailedStep:   nil,
		SnapshotID:   nil,
		BytesAdded:   nil,
		FilesNew:     nil,
		FilesChanged: nil,
		TotalFiles:   nil,
		TotalBytes:   nil,
		DurationMs:   nil,
		RestorePath:  nil,
		Error:        nil,
		Warnings:     nil,
		StartedAt:    at,
		FinishedAt:   at,
	}
	if status == RunStatusOK {
		r.SnapshotID = new("snap-" + id)
	} else {
		r.Error = new("restic exited 1")
	}
	return r
}
