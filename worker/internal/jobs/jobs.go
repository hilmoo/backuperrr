// Package jobs holds the worker's scheduled jobs. Only the worker can delete: it holds the
// repo passwords and the storage credentials, and has no listening port.
package jobs

import (
	"context"
	"fmt"
	"log/slog"
	"sync"
	"time"

	"backuperrr/pkg/restic"
	"backuperrr/worker/internal/config"
	"backuperrr/worker/internal/firstseen"
	"backuperrr/worker/internal/report"
	"backuperrr/worker/internal/retention"
)

const (
	checkSlices = 10
	copyPackMiB = 64
)

type Jobs struct {
	Config   config.Config
	Restic   restic.Runner
	Store    *firstseen.Store
	Reporter *report.Reporter
	Logger   *slog.Logger
	Now      func() time.Time

	// mu serialises jobs: prune locks the repo, and copy or check must not race it.
	mu sync.Mutex
	// skewed holds apps whose snapshots have suspicious dates; they are never pruned.
	skewed map[string]bool
}

// Freshness lists every repo, records first-seen times, flags backdated snapshots and stale
// repos, reports to the controller and pings the deadman's switch.
func (j *Jobs) Freshness(ctx context.Context) {
	j.mu.Lock()
	defer j.mu.Unlock()

	now := j.Now()
	added := map[string][]retention.Snapshot{}
	var alerts []report.Alert
	skewed := map[string]bool{}

	for _, repo := range j.Config.Repos {
		listed, err := j.repoRunner(repo).Snapshots(ctx)
		if err != nil {
			alerts = append(alerts, report.Alert{App: repo.App, Kind: report.AlertRepoStale,
				Message: fmt.Sprintf("cannot list snapshots: %v", err)})
			continue
		}
		all, newSnaps, err := j.Store.Observe(ctx, repo.App, listed, now)
		if err != nil {
			j.Logger.ErrorContext(ctx, "record first-seen failed", "app", repo.App, "error", err)
			continue
		}
		added[repo.App] = newSnaps

		if bad := retention.Skewed(all, j.Config.MaxSnapshotSkew); len(bad) > 0 {
			skewed[repo.App] = true
			alerts = append(alerts, report.Alert{App: repo.App, Kind: report.AlertSnapshotDateMismatch,
				Message: fmt.Sprintf("%d snapshot(s) dated far from when they appeared, e.g. %s; pruning stopped",
					len(bad), bad[0].ID)})
		}
		if newest := newestFirstSeen(all); repo.MaxAge > 0 && now.Sub(newest) > repo.MaxAge {
			alerts = append(alerts, report.Alert{App: repo.App, Kind: report.AlertRepoStale,
				Message: fmt.Sprintf("no new snapshot since %s", newest.Format(time.RFC3339))})
		}
	}
	j.skewed = skewed

	if err := j.Reporter.Send(ctx, added, alerts); err != nil {
		j.Logger.WarnContext(ctx, "report to controller failed", "error", err)
	}
	for _, a := range alerts {
		j.Logger.WarnContext(ctx, "alert", "app", a.App, "kind", a.Kind.String(), "message", a.Message)
	}
	if err := j.Reporter.Ping(ctx); err != nil {
		j.Logger.WarnContext(ctx, "healthcheck ping failed", "error", err)
	}
}

// Prune forgets snapshots by ID from first-seen retention, then prunes. Repos with skewed
// snapshots are skipped until a person has looked.
func (j *Jobs) Prune(ctx context.Context) {
	j.mu.Lock()
	defer j.mu.Unlock()

	var alerts []report.Alert
	for _, repo := range j.Config.Repos {
		if j.skewed[repo.App] {
			j.Logger.WarnContext(ctx, "skipping prune: skewed snapshot dates", "app", repo.App)
			continue
		}
		if err := j.pruneRepo(ctx, repo); err != nil {
			alerts = append(alerts, report.Alert{App: repo.App, Kind: report.AlertPruneFailed, Message: err.Error()})
		}
	}
	j.send(ctx, alerts)
}

// Check reads a different tenth of the pack data each week.
func (j *Jobs) Check(ctx context.Context) {
	j.mu.Lock()
	defer j.mu.Unlock()

	_, week := j.Now().ISOWeek()
	slice := week%checkSlices + 1
	var alerts []report.Alert
	for _, repo := range j.Config.Repos {
		if err := j.repoRunner(repo).Check(ctx, slice, checkSlices); err != nil {
			alerts = append(alerts, report.Alert{App: repo.App, Kind: report.AlertCheckFailed, Message: err.Error()})
		}
	}
	j.send(ctx, alerts)
}

// Copy adds new snapshots to the second repo with restic copy, never rclone sync, so damage
// or deletion on the main copy is not repeated.
func (j *Jobs) Copy(ctx context.Context) {
	j.mu.Lock()
	defer j.mu.Unlock()

	var alerts []report.Alert
	for _, repo := range j.Config.Repos {
		if repo.Copy == nil {
			continue
		}
		target := j.Restic
		target.Env = []string{
			"RESTIC_REPOSITORY=" + repo.Copy.Repository,
			"RESTIC_PASSWORD_FILE=" + repo.Copy.PasswordFile,
		}
		from := []string{
			"RESTIC_FROM_REPOSITORY=" + repo.Repository,
			"RESTIC_FROM_PASSWORD_FILE=" + repo.PasswordFile,
		}
		if err := target.Copy(ctx, from, copyPackMiB); err != nil {
			alerts = append(alerts, report.Alert{App: repo.App, Kind: report.AlertCopyFailed, Message: err.Error()})
		}
		// TODO: apply the same first-seen retention to the second repo.
	}
	j.send(ctx, alerts)
}

// TODO: monthly restore drill: restore into a scratch container and run the app's check.

func (j *Jobs) pruneRepo(ctx context.Context, repo config.Repo) error {
	r := j.repoRunner(repo)
	listed, err := r.Snapshots(ctx)
	if err != nil {
		return err
	}
	all, _, err := j.Store.Observe(ctx, repo.App, listed, j.Now())
	if err != nil {
		return err
	}
	policy := j.Config.Retention
	if repo.KeepWithin > 0 {
		policy.KeepWithin = repo.KeepWithin
	}
	forget := retention.Forget(all, j.Now(), policy)
	if len(forget) == 0 {
		return nil
	}
	j.Logger.InfoContext(ctx, "forgetting snapshots", "app", repo.App, "count", len(forget))
	if err = r.Forget(ctx, forget...); err != nil {
		return err
	}
	return r.Prune(ctx)
}

func (j *Jobs) repoRunner(repo config.Repo) restic.Runner {
	r := j.Restic
	r.Env = repo.Env()
	return r
}

func (j *Jobs) send(ctx context.Context, alerts []report.Alert) {
	for _, a := range alerts {
		j.Logger.ErrorContext(ctx, "alert", "app", a.App, "kind", a.Kind.String(), "message", a.Message)
	}
	if err := j.Reporter.Send(ctx, nil, alerts); err != nil {
		j.Logger.WarnContext(ctx, "report to controller failed", "error", err)
	}
}

func newestFirstSeen(snaps []retention.Snapshot) time.Time {
	var newest time.Time
	for _, s := range snaps {
		if s.FirstSeenAt.After(newest) {
			newest = s.FirstSeenAt
		}
	}
	return newest
}
