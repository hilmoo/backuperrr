package retention_test

import (
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"

	"backuperrr/worker/internal/retention"
)

func refNow() time.Time { return time.Date(2026, 12, 18, 12, 0, 0, 0, time.UTC) }

func TestBackdatedJunkDeletesNothingRealAndIsSuspicious(t *testing.T) {
	t.Parallel()
	now := refNow()
	lastListed := now.Add(-time.Hour)

	// 11 real daily backups, plus junk the attacker uploaded today, dated 23:59 on each past day.
	var snaps []retention.Snapshot
	suspicious := 0
	for i := range 11 {
		day := now.AddDate(0, 0, -i)
		junkTaken := time.Date(day.Year(), day.Month(), day.Day(), 23, 59, 0, 0, time.UTC)
		snaps = append(snaps,
			retention.Snapshot{ID: fmt.Sprintf("real-%d", i), TakenAt: day, FirstSeenAt: day},
			retention.Snapshot{ID: fmt.Sprintf("junk-%d", i), TakenAt: junkTaken, FirstSeenAt: now})
		if retention.Suspicious(junkTaken, now, &lastListed, 24*time.Hour) {
			suspicious++
		}
	}

	forget := retention.Forget(snaps, now, retention.Policy{
		KeepWithin: 14 * 24 * time.Hour, KeepDaily: 7, KeepWeekly: 0, KeepMonthly: 0,
	})
	for _, id := range forget {
		if strings.HasPrefix(id, "real") {
			t.Errorf("forgot real backup %s", id)
		}
	}
	if suspicious < 9 {
		t.Errorf("only %d of the backdated snapshots were suspicious", suspicious)
	}
}

func TestSuspicious(t *testing.T) {
	t.Parallel()
	now := refNow()
	skew := 24 * time.Hour
	threeDaysAgo := now.Add(-72 * time.Hour)

	tests := []struct {
		name       string
		takenAt    time.Time
		lastListed *time.Time
		want       bool
	}{
		{"fresh snapshot", now.Add(-time.Minute), &threeDaysAgo, false},
		{"taken while the worker was down for three days", now.Add(-48 * time.Hour), &threeDaysAgo, false},
		{"older than the last listing", now.Add(-5 * 24 * time.Hour), &threeDaysAgo, true},
		{"dated in the future", now.Add(48 * time.Hour), &threeDaysAgo, true},
		{"never listed, old", now.Add(-48 * time.Hour), nil, true},
		{"never listed, fresh", now.Add(-time.Hour), nil, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			if got := retention.Suspicious(tt.takenAt, now, tt.lastListed, skew); got != tt.want {
				t.Errorf("Suspicious() = %v, want %v", got, tt.want)
			}
		})
	}
}

func TestMergeNeverLowersTheMinimum(t *testing.T) {
	t.Parallel()
	minimum := retention.Policy{KeepWithin: 14 * 24 * time.Hour, KeepDaily: 7, KeepWeekly: 4, KeepMonthly: 12}

	lower := retention.Request{KeepWithin: new(time.Hour), KeepDaily: new(1), KeepWeekly: new(0), KeepMonthly: nil}
	if got := retention.Merge(minimum, lower); got != minimum {
		t.Errorf("Merge(lower) = %+v, want the minimum %+v", got, minimum)
	}
	higher := retention.Request{KeepWithin: nil, KeepDaily: new(30), KeepWeekly: nil, KeepMonthly: new(24)}
	got := retention.Merge(minimum, higher)
	if got.KeepDaily != 30 || got.KeepMonthly != 24 || got.KeepWeekly != 4 || got.KeepWithin != minimum.KeepWithin {
		t.Errorf("Merge(higher) = %+v", got)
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

	forget := retention.Forget(snaps, now, retention.Policy{
		KeepWithin: 48 * time.Hour, KeepDaily: 7, KeepWeekly: 0, KeepMonthly: 0,
	})
	if kept := 60 - len(forget); kept != 7 {
		t.Errorf("kept %d snapshots, want 7 (keep_within covers days 0-2, daily covers days 0-6)", kept)
	}
	if slices.Contains(forget, "d00") || !slices.Contains(forget, "d07") {
		t.Errorf("forget = %v, want d00 kept and d07 forgotten", forget)
	}
}
