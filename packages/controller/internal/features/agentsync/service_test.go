package agentsync //nolint:testpackage // exercises unexported rules

import (
	"errors"
	"slices"
	"strings"
	"testing"
	"time"

	"backuperrr/pkg/synclimit"
)

func TestValidateRun(t *testing.T) {
	t.Parallel()

	start := time.Date(2026, 12, 18, 3, 15, 0, 0, time.UTC)
	okWithoutSnapshot := runReport("r", RunKindBackup, RunStatusOK, start)
	okWithoutSnapshot.SnapshotID = nil
	finishedEarly := runReport("r", RunKindBackup, RunStatusFailed, start)
	finishedEarly.FinishedAt = start.Add(-time.Second)

	tests := []struct {
		name string
		run  RunReport
		want error
	}{
		{"ok backup", runReport("r", RunKindBackup, RunStatusOK, start), nil},
		{"failed restore", runReport("r", RunKindRestore, RunStatusFailed, start), nil},
		{"ok without snapshot", okWithoutSnapshot, ErrInvalidReport},
		{"unknown kind", runReport("r", "unspecified", RunStatusFailed, start), ErrInvalidReport},
		{"unknown status", runReport("r", RunKindBackup, "unspecified", start), ErrInvalidReport},
		{"finished before start", finishedEarly, ErrInvalidReport},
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

func TestValidateSyncRejectsConfigHashMismatch(t *testing.T) {
	t.Parallel()

	cfg := `{"sources":[]}`
	in := syncInput()
	in.ConfigJSON = &cfg
	in.ConfigHash = configHash(cfg)
	if err := validateSync(in); err != nil {
		t.Errorf("matching hash: %v", err)
	}
	in.ConfigHash = "nope"
	if err := validateSync(in); !errors.Is(err, ErrInvalidReport) {
		t.Errorf("mismatched hash: %v, want ErrInvalidReport", err)
	}
}

func TestDetectAnomaly(t *testing.T) {
	t.Parallel()

	th := AnomalyThresholds{
		History: 10, MinHistory: 3, ChangedRatio: 0.3, ChangedFactor: 5, AddedFactor: 10, AddedMinBytes: 100 << 20,
	}
	backup := func(changed, added int64) RunReport {
		r := runReport("r", RunKindBackup, RunStatusOK, time.Time{})
		r.FilesChanged = new(changed)
		r.BytesAdded = new(added)
		r.TotalFiles = new(int64(1000))
		return r
	}
	normal := []RunReport{backup(10, 1<<20), backup(12, 1<<20), backup(8, 1<<20), backup(11, 1<<20)}

	tests := []struct {
		name    string
		run     RunReport
		history []RunReport
		want    bool
	}{
		{"usual run", backup(15, 2<<20), normal, false},
		{"most files changed", backup(900, 2<<20), normal, true},
		{"huge data added", backup(10, 500<<20), normal, true},
		{"large but under the floor", backup(10, 50<<20), normal, false},
		{"too little history", backup(900, 2<<20), normal[:2], false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			msg, got := detectAnomaly(tt.run, tt.history, th)
			if got != tt.want {
				t.Errorf("detectAnomaly() = %v (%q), want %v", got, msg, tt.want)
			}
			if got && !strings.Contains(msg, "restore from") {
				t.Errorf("message %q does not say what to restore", msg)
			}
		})
	}
}

func TestValidateSyncRejectsInvalidReportedSourceNames(t *testing.T) {
	t.Parallel()

	for cfg, want := range map[string]error{
		`{"sources":[{"name":"db","driver":"sqlite"},{"name":"uploads_2","driver":"files"}]}`: nil,
		`{"sources":[{"name":"db;touch /tmp/x","driver":"sqlite"}]}`:                          ErrInvalidReport,
		`{"sources":[{"name":"$(id)"}]}`:                                                      ErrInvalidReport,
		`{"sources":[{"name":""}]}`:                                                           ErrInvalidReport,
		`{"sources":[{"driver":"files"}]}`:                                                    ErrInvalidReport,
		`not json`:                                                                            ErrInvalidReport,
	} {
		in := syncInput()
		in.ConfigJSON = &cfg
		in.ConfigHash = configHash(cfg)
		if err := validateSync(in); !errors.Is(err, want) {
			t.Errorf("validateSync(%s) = %v, want %v", cfg, err, want)
		}
	}
}

func TestValidateSyncRejectsOversizedReports(t *testing.T) {
	t.Parallel()
	start := time.Date(2026, 12, 18, 3, 15, 0, 0, time.UTC)
	run := func() RunReport { return runReport("r", RunKindBackup, RunStatusFailed, start) }
	many := func(n int) []RunReport { return slices.Repeat([]RunReport{run()}, n) }
	longText := strings.Repeat("x", synclimit.MaxReportTextBytes+1)
	longError, longWarnings := run(), run()
	longError.Error, longWarnings.Warnings = &longText, &longText
	bigConfig := `{"sources":[],"pad":"` + strings.Repeat("x", synclimit.MaxConfigJSONBytes) + `"}`
	withConfig := syncInput()
	withConfig.ConfigJSON, withConfig.ConfigHash = &bigConfig, configHash(bigConfig)
	manyResults := syncInput()
	manyResults.CommandResults = slices.Repeat(
		[]CommandResult{{ID: "c", Status: CommandStatusDone, Result: nil}}, synclimit.MaxCommandResults+1)

	for name, tt := range map[string]struct {
		in   SyncInput
		want error
	}{
		"max runs":          {syncInput(many(synclimit.MaxRuns)...), nil},
		"too many runs":     {syncInput(many(synclimit.MaxRuns + 1)...), ErrInvalidReport},
		"too many results":  {manyResults, ErrInvalidReport},
		"config too large":  {withConfig, ErrInvalidReport},
		"error too long":    {syncInput(longError), ErrInvalidReport},
		"warnings too long": {syncInput(longWarnings), ErrInvalidReport},
	} {
		if err := validateSync(tt.in); !errors.Is(err, tt.want) {
			t.Errorf("%s: validateSync() = %v, want %v", name, err, tt.want)
		}
	}
}
