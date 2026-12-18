// Package retention decides which snapshots to forget using the time the worker first saw
// each one, never the snapshot's own date: restic lets the client choose that date, so a
// hacked agent could backdate junk to push real backups out of every --keep-* bucket.
package retention

import (
	"fmt"
	"slices"
	"time"
)

type Policy struct {
	KeepWithin  time.Duration `yaml:"keep_within"`
	KeepDaily   int           `yaml:"keep_daily"`
	KeepWeekly  int           `yaml:"keep_weekly"`
	KeepMonthly int           `yaml:"keep_monthly"`
}

type Snapshot struct {
	ID          string
	TakenAt     time.Time
	FirstSeenAt time.Time
}

// Skewed returns the snapshots whose date and first-seen time differ by more than maxSkew.
// Any result means the repo must not be pruned until a person has looked.
func Skewed(snaps []Snapshot, maxSkew time.Duration) []Snapshot {
	var out []Snapshot
	for _, s := range snaps {
		if d := s.FirstSeenAt.Sub(s.TakenAt).Abs(); d > maxSkew {
			out = append(out, s)
		}
	}
	return out
}

// Forget returns the IDs to delete. It keeps everything first seen within KeepWithin, then the
// newest snapshot in each of the latest KeepDaily days, KeepWeekly ISO weeks and KeepMonthly
// months, all by first-seen time in UTC.
func Forget(snaps []Snapshot, now time.Time, p Policy) []string {
	sorted := slices.Clone(snaps)
	slices.SortFunc(sorted, func(a, b Snapshot) int { return b.FirstSeenAt.Compare(a.FirstSeenAt) })

	keep := map[string]bool{}
	for _, s := range sorted {
		if now.Sub(s.FirstSeenAt) <= p.KeepWithin {
			keep[s.ID] = true
		}
	}
	keepNewestPerBucket(sorted, keep, p.KeepDaily, func(t time.Time) string { return t.Format(time.DateOnly) })
	keepNewestPerBucket(sorted, keep, p.KeepWeekly, func(t time.Time) string {
		y, w := t.ISOWeek()
		return fmt.Sprintf("%d-W%02d", y, w)
	})
	keepNewestPerBucket(sorted, keep, p.KeepMonthly, func(t time.Time) string { return t.Format("2006-01") })

	var forget []string
	for _, s := range sorted {
		if !keep[s.ID] {
			forget = append(forget, s.ID)
		}
	}
	return forget
}

// keepNewestPerBucket expects snaps sorted newest first.
func keepNewestPerBucket(snaps []Snapshot, keep map[string]bool, n int, bucket func(time.Time) string) {
	seen := map[string]bool{}
	for _, s := range snaps {
		if len(seen) >= n {
			return
		}
		b := bucket(s.FirstSeenAt.UTC())
		if !seen[b] {
			seen[b] = true
			keep[s.ID] = true
		}
	}
}
