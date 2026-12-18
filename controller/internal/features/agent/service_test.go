package agent //nolint:testpackage // exercises unexported validation

import (
	"errors"
	"testing"
	"time"
)

func TestValidateRun(t *testing.T) {
	t.Parallel()

	start := time.Date(2026, 12, 18, 3, 15, 0, 0, time.UTC)
	snap := "0330d98e"
	run := func(status RunStatus, snapshot *string, finished time.Time) RunReport {
		return RunReport{
			ID:         "r",
			Status:     status,
			SnapshotID: snapshot,
			BytesAdded: nil,
			Error:      nil,
			StartedAt:  start,
			FinishedAt: finished,
		}
	}

	tests := []struct {
		name string
		run  RunReport
		want error
	}{
		{"ok with snapshot", run(RunStatusOK, &snap, start.Add(time.Minute)), nil},
		{"failed without snapshot", run(RunStatusFailed, nil, start), nil},
		{"ok without snapshot", run(RunStatusOK, nil, start), ErrInvalidReport},
		{"unspecified status", run("unspecified", nil, start), ErrInvalidReport},
		{"finished before start", run(RunStatusFailed, nil, start.Add(-time.Second)), ErrInvalidReport},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			if err := validateRun(tt.run); !errors.Is(err, tt.want) {
				t.Errorf("validateRun() = %v, want %v", err, tt.want)
			}
		})
	}
}
