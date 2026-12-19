package state_test

import (
	"errors"
	"testing"
	"time"

	"backuperrr/agent/internal/state"
)

func report(id string, at time.Time) state.RunReport {
	return state.RunReport{
		ID: id, Kind: "backup", Trigger: "schedule", CommandID: "", Status: "ok", FailedStep: "", SnapshotID: "s",
		BytesAdded: 1, FilesNew: 0, FilesChanged: 0, TotalFiles: 0, TotalBytes: 0, DurationMs: 0, RestorePath: "",
		Error: "", Warnings: "", StartedAt: at, FinishedAt: at,
	}
}

func TestQueueSurvivesReopenAndAck(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()

	s, err := state.Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	now := time.Now().UTC().Truncate(time.Second)
	for _, id := range []string{"0193-b", "0193-a"} {
		if err = s.Enqueue(report(id, now)); err != nil {
			t.Fatal(err)
		}
	}
	if err = s.EnqueueResult(state.CommandResult{ID: "c1", Status: "done", Result: "r"}); err != nil {
		t.Fatal(err)
	}

	s, err = state.Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	pending, err := s.Pending()
	if err != nil {
		t.Fatal(err)
	}
	if len(pending) != 2 || pending[0].ID != "0193-a" {
		t.Fatalf("pending = %+v, want two reports oldest first", pending)
	}
	if err = s.Ack("0193-a"); err != nil {
		t.Fatal(err)
	}
	if pending, _ = s.Pending(); len(pending) != 1 || pending[0].ID != "0193-b" {
		t.Fatalf("after ack pending = %+v", pending)
	}
	results, _ := s.PendingResults()
	if len(results) != 1 {
		t.Fatalf("results = %+v", results)
	}
}

func TestPolicyRoundTrip(t *testing.T) {
	t.Parallel()

	s, err := state.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	if _, ok, _ := s.Policy(); ok {
		t.Fatal("fresh store has a policy")
	}
	want := state.Policy{Version: 8, Schedule: "15 * * * *", Enabled: true}
	if err = s.SavePolicy(want); err != nil {
		t.Fatal(err)
	}
	got, ok, err := s.Policy()
	if err != nil || !ok || got != want {
		t.Fatalf("Policy() = %+v, %v, %v", got, ok, err)
	}
}

func TestTryLockIsExclusive(t *testing.T) {
	t.Parallel()

	s, err := state.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	unlock, err := s.TryLock("run.lock")
	if err != nil {
		t.Fatal(err)
	}
	if _, err = s.TryLock("run.lock"); !errors.Is(err, state.ErrLocked) {
		t.Fatalf("second TryLock() = %v, want ErrLocked", err)
	}
	unlock()
	again, err := s.TryLock("run.lock")
	if err != nil {
		t.Fatalf("TryLock() after unlock = %v", err)
	}
	again()
}

func TestResultIDsCannotLeaveTheResultsDir(t *testing.T) {
	t.Parallel()

	s, err := state.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	for _, id := range []string{"", ".", "..", "../credentials", "a/b", "/etc/passwd"} {
		if err = s.EnqueueResult(state.CommandResult{ID: id, Status: "done", Result: ""}); !errors.Is(
			err, state.ErrInvalidID) {
			t.Errorf("EnqueueResult(%q) = %v, want ErrInvalidID", id, err)
		}
		if err = s.AckResults("ok", id); !errors.Is(err, state.ErrInvalidID) {
			t.Errorf("AckResults(%q) = %v, want ErrInvalidID", id, err)
		}
	}
	if results, _ := s.PendingResults(); len(results) != 0 {
		t.Fatalf("results = %+v, want none", results)
	}
}
