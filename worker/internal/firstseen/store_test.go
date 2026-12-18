package firstseen_test

import (
	"context"
	"path/filepath"
	"testing"
	"time"

	"backuperrr/pkg/restic"
	"backuperrr/worker/internal/firstseen"
)

func TestObserveKeepsFirstSeenTime(t *testing.T) {
	t.Parallel()
	ctx := context.Background()

	s, err := firstseen.Open(ctx, filepath.Join(t.TempDir(), "w.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()

	t0 := time.Date(2026, 12, 18, 10, 0, 0, 0, time.UTC)
	listed := []restic.Snapshot{
		{ID: "a", ShortID: "a", Time: t0.Add(-time.Minute), Hostname: "dev", Paths: nil, Tags: nil},
	}

	_, added, err := s.Observe(ctx, "dev", listed, t0)
	if err != nil || len(added) != 1 {
		t.Fatalf("first Observe: added=%v err=%v", added, err)
	}
	all, added, err := s.Observe(ctx, "dev", listed, t0.Add(time.Hour))
	if err != nil || len(added) != 0 {
		t.Fatalf("second Observe: added=%v err=%v", added, err)
	}
	if !all[0].FirstSeenAt.Equal(t0) {
		t.Errorf("first seen = %v, want %v", all[0].FirstSeenAt, t0)
	}
}
