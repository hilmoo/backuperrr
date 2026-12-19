package agentsync

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"slices"
	"time"

	"backuperrr/pkg/names"
	"backuperrr/pkg/seal"
	"backuperrr/pkg/synclimit"
	"backuperrr/pkg/token"
)

const (
	alertRunFailed     = "run_failed"
	alertRestoreFailed = "restore_failed"
	alertAnomaly       = "backup_anomaly"
	alertSyncMissing   = "sync_missing"

	bytesPerMiB = 1 << 20
	percent     = 100
)

type Service interface {
	Enroll(ctx context.Context, agentID string, in EnrollInput) (EnrollResult, error)
	Sync(ctx context.Context, agentID string, in SyncInput) (SyncResult, error)
	AgentIDByAgentToken(ctx context.Context, agentToken string) (string, error)
}

type service struct {
	repo    Repository
	anomaly AnomalyThresholds
	now     func() time.Time
}

func NewService(repo Repository, anomaly AnomalyThresholds) Service {
	return &service{repo: repo, anomaly: anomaly, now: time.Now}
}

func (s *service) AgentIDByAgentToken(ctx context.Context, agentToken string) (string, error) {
	a, err := s.repo.GetByTokenHash(ctx, token.Hash(agentToken))
	if err != nil {
		return "", err
	}
	return a.ID, nil
}

func (s *service) Enroll(ctx context.Context, agentID string, in EnrollInput) (EnrollResult, error) {
	if _, err := seal.ParseRecipient(in.PublicKey); err != nil {
		return EnrollResult{}, fmt.Errorf("%w: %w", ErrInvalidKey, err)
	}
	a, err := s.repo.Get(ctx, agentID)
	if err != nil {
		return EnrollResult{}, err
	}
	fingerprint := seal.Fingerprint(in.PublicKey)
	result := EnrollResult{AgentName: a.Name, KeyFingerprint: fingerprint, Status: a.Status}

	switch {
	case a.Status == AgentStatusDisabled:
		return EnrollResult{}, ErrAgentDisabled
	case a.PublicKey != nil && *a.PublicKey == in.PublicKey:
		return result, nil
	case a.Status != AgentStatusPending && a.EnrollmentResetAt == nil:
		return EnrollResult{}, fmt.Errorf("%w (fingerprint %s)", ErrKeyMismatch, fingerprint)
	}
	if err = s.repo.SaveEnrollment(ctx, agentID, in, fingerprint, s.now()); err != nil {
		return EnrollResult{}, err
	}
	result.Status = AgentStatusEnrolled
	return result, nil
}

func (s *service) Sync(ctx context.Context, agentID string, in SyncInput) (SyncResult, error) {
	if err := validateSync(in); err != nil {
		return SyncResult{}, err
	}
	a, err := s.repo.Get(ctx, agentID)
	if err != nil {
		return SyncResult{}, err
	}
	if a.Status == AgentStatusDisabled {
		return SyncResult{}, ErrAgentDisabled
	}
	now := s.now()
	out, err := s.repo.Sync(ctx, a, in, now)
	if err != nil {
		return SyncResult{}, err
	}
	changes := []AlertChange{{Kind: alertSyncMissing, Open: false, Message: ""}}
	for _, r := range sortedByFinish(out.NewRuns) {
		runChanges, changeErr := s.alertsForRun(ctx, agentID, r)
		if changeErr != nil {
			return SyncResult{}, changeErr
		}
		changes = append(changes, runChanges...)
	}
	if err = s.repo.ApplyAlerts(ctx, agentID, changes, now); err != nil {
		return SyncResult{}, err
	}
	return out.Result, nil
}

func (s *service) alertsForRun(ctx context.Context, agentID string, r RunReport) ([]AlertChange, error) {
	kind := alertRunFailed
	if r.Kind == RunKindRestore {
		kind = alertRestoreFailed
	}
	if r.Status == RunStatusFailed {
		return []AlertChange{{Kind: kind, Open: true, Message: failureMessage(r)}}, nil
	}
	changes := []AlertChange{{Kind: kind, Open: false, Message: ""}}
	if r.Kind != RunKindBackup || s.anomaly.History == 0 {
		return changes, nil
	}
	history, err := s.repo.ListOkBackupsBefore(ctx, agentID, r.FinishedAt, s.anomaly.History)
	if err != nil {
		return nil, err
	}
	if msg, ok := detectAnomaly(r, history, s.anomaly); ok {
		changes = append(changes, AlertChange{Kind: alertAnomaly, Open: true, Message: msg})
	}
	return changes, nil
}

func validateSync(in SyncInput) error {
	if err := validateSyncSize(in); err != nil {
		return err
	}
	for _, r := range in.Runs {
		if err := validateRun(r); err != nil {
			return err
		}
	}
	for _, c := range in.CommandResults {
		if c.Status != CommandStatusDone && c.Status != CommandStatusFailed {
			return fmt.Errorf("%w: command %s has status %q, want done or failed", ErrInvalidReport, c.ID, c.Status)
		}
	}
	if in.ConfigJSON != nil && configHash(*in.ConfigJSON) != in.ConfigHash {
		return fmt.Errorf("%w: config hash does not match the config", ErrInvalidReport)
	}
	if in.ConfigJSON != nil {
		return validateReportedConfig(*in.ConfigJSON)
	}
	return nil
}

func validateReportedConfig(configJSON string) error {
	var cfg struct {
		Sources []struct {
			Name string `json:"name"`
		} `json:"sources"`
	}
	if err := json.Unmarshal([]byte(configJSON), &cfg); err != nil {
		return fmt.Errorf("%w: reported config is not valid JSON: %w", ErrInvalidReport, err)
	}
	for _, s := range cfg.Sources {
		if !names.ValidSource(s.Name) {
			return fmt.Errorf("%w: reported config has an invalid source name %q", ErrInvalidReport, s.Name)
		}
	}
	return nil
}

func validateSyncSize(in SyncInput) error {
	if len(in.Runs) > synclimit.MaxRuns {
		return fmt.Errorf("%w: %d runs in one sync, want at most %d", ErrInvalidReport, len(in.Runs), synclimit.MaxRuns)
	}
	if len(in.CommandResults) > synclimit.MaxCommandResults {
		return fmt.Errorf("%w: %d command results in one sync, want at most %d",
			ErrInvalidReport, len(in.CommandResults), synclimit.MaxCommandResults)
	}
	if in.ConfigJSON != nil && len(*in.ConfigJSON) > synclimit.MaxConfigJSONBytes {
		return fmt.Errorf("%w: config of %d bytes, want at most %d",
			ErrInvalidReport, len(*in.ConfigJSON), synclimit.MaxConfigJSONBytes)
	}
	for _, r := range in.Runs {
		for _, text := range []*string{r.Error, r.Warnings} {
			if text != nil && len(*text) > synclimit.MaxReportTextBytes {
				return fmt.Errorf("%w: run %s has an error or warnings of %d bytes, want at most %d",
					ErrInvalidReport, r.ID, len(*text), synclimit.MaxReportTextBytes)
			}
		}
	}
	return nil
}

func validateRun(r RunReport) error {
	switch r.Kind {
	case RunKindBackup, RunKindRestore:
	default:
		return fmt.Errorf("%w: run %s has unknown kind %q", ErrInvalidReport, r.ID, r.Kind)
	}
	switch r.Status {
	case RunStatusOK:
		if r.SnapshotID == nil {
			return fmt.Errorf("%w: run %s is ok but has no snapshot", ErrInvalidReport, r.ID)
		}
	case RunStatusFailed:
	default:
		return fmt.Errorf("%w: run %s has unknown status %q", ErrInvalidReport, r.ID, r.Status)
	}
	if r.FinishedAt.Before(r.StartedAt) {
		return fmt.Errorf("%w: run %s finished before it started", ErrInvalidReport, r.ID)
	}
	return nil
}

func configHash(configJSON string) string {
	sum := sha256.Sum256([]byte(configJSON))
	return hex.EncodeToString(sum[:])
}

func failureMessage(r RunReport) string {
	msg := string(r.Kind) + " failed"
	if r.FailedStep != nil {
		msg += " at " + *r.FailedStep
	}
	if r.Error != nil {
		msg += ": " + *r.Error
	}
	return msg
}

func sortedByFinish(runs []RunReport) []RunReport {
	out := slices.Clone(runs)
	slices.SortStableFunc(out, func(a, b RunReport) int { return a.FinishedAt.Compare(b.FinishedAt) })
	return out
}

func detectAnomaly(r RunReport, history []RunReport, th AnomalyThresholds) (string, bool) {
	if len(history) < th.MinHistory {
		return "", false
	}
	changed := deref(r.FilesNew) + deref(r.FilesChanged)
	added := deref(r.BytesAdded)
	medianChanged := median(history, func(h RunReport) int64 { return deref(h.FilesNew) + deref(h.FilesChanged) })
	medianAdded := median(history, func(h RunReport) int64 { return deref(h.BytesAdded) })
	total := deref(r.TotalFiles)

	var reason string
	switch {
	case total > 0 && float64(changed) > th.ChangedRatio*float64(total) &&
		float64(changed) > th.ChangedFactor*float64(medianChanged):
		reason = fmt.Sprintf("%d of %d files new or changed (%.0f%%), usually %d",
			changed, total, float64(changed)*percent/float64(total), medianChanged)
	case added > th.AddedMinBytes && float64(added) > th.AddedFactor*float64(medianAdded):
		reason = fmt.Sprintf("%d MiB added, usually %d MiB", added/bytesPerMiB, medianAdded/bytesPerMiB)
	default:
		return "", false
	}
	before := "an earlier snapshot"
	if history[0].SnapshotID != nil {
		before = "snapshot " + *history[0].SnapshotID
	}
	return fmt.Sprintf("backup %s looks unusual: %s. If the source was encrypted or wiped, restore from %s or older.",
		deref(r.SnapshotID), reason, before), true
}

func median(runs []RunReport, value func(RunReport) int64) int64 {
	vals := make([]int64, 0, len(runs))
	for _, r := range runs {
		vals = append(vals, value(r))
	}
	slices.Sort(vals)
	return vals[len(vals)/2]
}

func deref[T any](p *T) T {
	var zero T
	if p == nil {
		return zero
	}
	return *p
}
