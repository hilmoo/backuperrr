package store_test

import (
	"path/filepath"
	"testing"
	"time"

	"backuperrr/pkg/restic"
	"backuperrr/worker/internal/store"
)

func snap(id string, at time.Time) restic.Snapshot {
	return restic.Snapshot{ID: id, ShortID: id, Time: at, Hostname: "h", Paths: nil, Tags: nil, Original: ""}
}

func TestObserveFlagsBackdatedSnapshotsAndHoldsSurviveRestart(t *testing.T) {
	t.Parallel()
	ctx := t.Context()
	path := filepath.Join(t.TempDir(), "w.db")
	s, err := store.Open(ctx, path)
	if err != nil {
		t.Fatal(err)
	}
	t0 := time.Date(2026, 12, 18, 10, 0, 0, 0, time.UTC)
	skew := 24 * time.Hour

	if _, err = s.Observe(ctx, "dev", []restic.Snapshot{snap("a", t0.Add(-time.Minute))}, t0, skew, false); err != nil {
		t.Fatal(err)
	}
	t1 := t0.Add(72 * time.Hour)
	listed := []restic.Snapshot{
		snap("a", t0.Add(-time.Minute)),
		snap("during-downtime", t0.Add(48*time.Hour)),
		snap("junk", t0.Add(-7*24*time.Hour)),
	}
	obs, err := s.Observe(ctx, "dev", listed, t1, skew, false)
	if err != nil {
		t.Fatal(err)
	}
	if len(obs.All) != 3 || len(obs.Suspicious) != 1 || obs.Suspicious[0].ID != "junk" {
		t.Fatalf("observed = %+v, want only junk suspicious", obs)
	}
	if !obs.All[0].FirstSeenAt.Equal(t0) {
		t.Errorf("first seen of a = %v, want %v", obs.All[0].FirstSeenAt, t0)
	}

	if err = s.AddHold(ctx, "dev", "junk", t1); err != nil {
		t.Fatal(err)
	}
	_ = s.Close()
	if s, err = store.Open(ctx, path); err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	if held, _ := s.Held(ctx, "dev"); !held {
		t.Fatal("hold lost after restart")
	}
	if n, clearErr := s.ClearHold(ctx, "dev"); clearErr != nil || n != 1 {
		t.Fatalf("ClearHold() = %d, %v", n, clearErr)
	}
	obs, err = s.Observe(ctx, "dev", listed, t1.Add(time.Hour), skew, false)
	if err != nil || len(obs.Suspicious) != 0 {
		t.Fatalf("reviewed snapshot flagged again: %+v, %v", obs.Suspicious, err)
	}
}

func TestAdoptBaselineTrustsExistingSnapshots(t *testing.T) {
	t.Parallel()
	ctx := t.Context()
	s, err := store.Open(ctx, filepath.Join(t.TempDir(), "w.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	now := time.Date(2026, 12, 18, 10, 0, 0, 0, time.UTC)
	old := now.AddDate(0, -6, 0)
	obs, err := s.Observe(ctx, "legacy", []restic.Snapshot{snap("old", old)}, now, 24*time.Hour, true)
	if err != nil || len(obs.Suspicious) != 0 || !obs.All[0].FirstSeenAt.Equal(old) {
		t.Fatalf("baseline observe = %+v, %v", obs, err)
	}
}

func TestCopySnapshotsInheritTheOriginalsFirstSeen(t *testing.T) {
	t.Parallel()
	ctx := t.Context()
	s, err := store.Open(ctx, filepath.Join(t.TempDir(), "w.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	t0 := time.Date(2026, 12, 1, 10, 0, 0, 0, time.UTC)
	if _, err = s.Observe(ctx, "dev", []restic.Snapshot{snap("main-1", t0)}, t0, 24*time.Hour, false); err != nil {
		t.Fatal(err)
	}
	copied := snap("copy-1", t0)
	copied.Original = "main-1"
	stray := snap("copy-2", t0)
	later := t0.Add(10 * 24 * time.Hour)
	got, err := s.ObserveCopy(ctx, "dev", []restic.Snapshot{copied, stray}, later)
	if err != nil {
		t.Fatal(err)
	}
	if !got[0].FirstSeenAt.Equal(t0) || !got[1].FirstSeenAt.Equal(later) {
		t.Errorf(
			"copy first seen = %v, %v; want %v (original) and %v (own)",
			got[0].FirstSeenAt,
			got[1].FirstSeenAt,
			t0,
			later,
		)
	}
}
