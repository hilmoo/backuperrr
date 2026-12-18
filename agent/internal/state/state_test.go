package state_test

import (
	"testing"
	"time"

	"backuperrr/agent/internal/state"
)

func TestQueueSurvivesReopenAndAck(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()

	s, err := state.Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	now := time.Now().UTC().Truncate(time.Second)
	for _, id := range []string{"0193-b", "0193-a"} {
		if err = s.Enqueue(
			state.RunReport{
				ID:         id,
				Status:     state.RunStatusOK,
				SnapshotID: "s",
				BytesAdded: 1,
				Error:      "",
				StartedAt:  now,
				FinishedAt: now,
			},
		); err != nil {
			t.Fatal(err)
		}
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
	want := state.Policy{Version: 8, Schedule: "15 * * * *", MaxAge: 3 * time.Hour}
	if err = s.SavePolicy(want); err != nil {
		t.Fatal(err)
	}
	got, ok, err := s.Policy()
	if err != nil || !ok || got != want {
		t.Fatalf("Policy() = %+v, %v, %v", got, ok, err)
	}
}
