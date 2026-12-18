package retention_test

import (
	"fmt"
	"slices"
	"testing"
	"time"

	"backuperrr/worker/internal/retention"
)

func refNow() time.Time { return time.Date(2026, 12, 18, 12, 0, 0, 0, time.UTC) }

func TestBackdatedJunkDeletesNothingReal(t *testing.T) {
	t.Parallel()
	now := refNow()

	// 11 real daily backups, plus junk the attacker uploaded today, dated 23:59 on each past day.
	var snaps []retention.Snapshot
	for i := range 11 {
		day := now.AddDate(0, 0, -i)
		snaps = append(snaps,
			retention.Snapshot{ID: fmt.Sprintf("real-%d", i), TakenAt: day, FirstSeenAt: day},
			retention.Snapshot{
				ID:          fmt.Sprintf("junk-%d", i),
				TakenAt:     time.Date(day.Year(), day.Month(), day.Day(), 23, 59, 0, 0, time.UTC),
				FirstSeenAt: now,
			})
	}

	forget := retention.Forget(
		snaps,
		now,
		retention.Policy{KeepWithin: 14 * 24 * time.Hour, KeepDaily: 7, KeepWeekly: 0, KeepMonthly: 0},
	)
	for _, id := range forget {
		if id[:4] == "real" {
			t.Errorf("forgot real backup %s", id)
		}
	}

	if skewed := retention.Skewed(snaps, 24*time.Hour); len(skewed) == 0 {
		t.Error("backdated junk was not flagged as skewed")
	}
}

func TestForgetKeepsBucketsByFirstSeen(t *testing.T) {
	t.Parallel()
	now := refNow()

	var snaps []retention.Snapshot
	for i := range 60 {
		at := now.AddDate(0, 0, -i)
		snaps = append(snaps, retention.Snapshot{ID: fmt.Sprintf("d%02d", i), TakenAt: at, FirstSeenAt: at})
	}

	forget := retention.Forget(
		snaps,
		now,
		retention.Policy{KeepWithin: 48 * time.Hour, KeepDaily: 7, KeepWeekly: 0, KeepMonthly: 0},
	)
	kept := 60 - len(forget)
	if kept != 7 {
		t.Errorf("kept %d snapshots, want 7 (keep_within covers days 0-2, daily covers days 0-6)", kept)
	}
	if slices.Contains(forget, "d00") || !slices.Contains(forget, "d07") {
		t.Errorf("forget = %v, want d00 kept and d07 forgotten", forget)
	}
}
