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

// Suspicious judges a snapshot the first time the worker lists it. lastListed is nil when the repo
// was never listed.
func Suspicious(takenAt, now time.Time, lastListed *time.Time, maxSkew time.Duration) bool {
	if takenAt.After(now.Add(maxSkew)) {
		return true
	}
	if lastListed == nil {
		return takenAt.Before(now.Add(-maxSkew))
	}
	return takenAt.Before(lastListed.Add(-maxSkew))
}

// Request fields are nil when the policy asks for nothing.
type Request struct {
	KeepWithin  *time.Duration
	KeepDaily   *int
	KeepWeekly  *int
	KeepMonthly *int
}

func Merge(minimum Policy, req Request) Policy {
	out := minimum
	if req.KeepWithin != nil {
		out.KeepWithin = max(out.KeepWithin, *req.KeepWithin)
	}
	if req.KeepDaily != nil {
		out.KeepDaily = max(out.KeepDaily, *req.KeepDaily)
	}
	if req.KeepWeekly != nil {
		out.KeepWeekly = max(out.KeepWeekly, *req.KeepWeekly)
	}
	if req.KeepMonthly != nil {
		out.KeepMonthly = max(out.KeepMonthly, *req.KeepMonthly)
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
