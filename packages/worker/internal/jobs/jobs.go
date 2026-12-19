package jobs

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"strings"
	"sync"
	"time"

	"backuperrr/pkg/restic"
	"backuperrr/worker/internal/board"
	"backuperrr/worker/internal/config"
	"backuperrr/worker/internal/fleet"
	"backuperrr/worker/internal/htpasswd"
	"backuperrr/worker/internal/provision"
	"backuperrr/worker/internal/retention"
	"backuperrr/worker/internal/store"
)

const (
	checkSlices = 10
	copyPackMiB = 64
	pingTimeout = 10 * time.Second
	// GatewayLoginSettle lets uploads in flight finish after the agent's gateway login is removed.
	GatewayLoginSettle = 30 * time.Second
)

type Jobs struct {
	Config  config.Config
	Restic  restic.Runner
	Store   *store.Store
	Vault   provision.Vault
	Board   *board.Board
	Fleet   *fleet.Fleet
	Logger  *slog.Logger
	Scratch string
	Now     func() time.Time
	// LoginSettle is how long prune waits after suspending an agent's gateway login.
	LoginSettle time.Duration

	// mu keeps prune from racing copy and check on the same repo.
	mu sync.Mutex
}

func (j *Jobs) Freshness(ctx context.Context) {
	j.mu.Lock()
	defer j.mu.Unlock()

	targets, err := j.targets(ctx)
	if err != nil {
		j.Logger.ErrorContext(ctx, "freshness: list repos", "error", err)
		return
	}
	for _, t := range targets {
		j.freshness(ctx, t)
	}
	if err = j.ping(ctx); err != nil {
		j.Logger.WarnContext(ctx, "healthcheck ping failed", "error", err)
	}
}

func (j *Jobs) freshness(ctx context.Context, t Target) {
	now := j.Now()
	listed, err := j.runner(t.Env).Snapshots(ctx)
	if err != nil {
		j.Board.Open(t.Name, board.RepoStale, fmt.Sprintf("cannot list snapshots: %v", err))
		return
	}
	obs, err := j.Store.Observe(ctx, t.Name, listed, now, j.Config.MaxSnapshotSkew, false)
	if err != nil {
		j.Logger.ErrorContext(ctx, "record first-seen failed", "repo", t.Name, "error", err)
		return
	}
	if len(obs.Suspicious) > 0 {
		reason := fmt.Sprintf("%d snapshot(s) appeared dated before the previous listing or in the future, e.g. %s",
			len(obs.Suspicious), obs.Suspicious[0].ID)
		if err = j.Store.AddHold(ctx, t.Name, reason, now); err != nil {
			j.Logger.ErrorContext(ctx, "add hold failed", "repo", t.Name, "error", err)
		}
	}
	j.reportHold(ctx, t.Name)
	j.reportStale(t, obs.All, now)
}

func (j *Jobs) reportHold(ctx context.Context, name string) {
	holds, err := j.Store.Holds(ctx)
	if err != nil {
		j.Logger.ErrorContext(ctx, "read holds", "error", err)
		return
	}
	for _, h := range holds {
		if h.Repo == name {
			j.Board.Open(name, board.SnapshotDateMismatch, h.Reason+
				". Pruning is stopped. Review the snapshots, then run `backup-worker hold clear "+name+"` on the backup box.")
			return
		}
	}
	j.Board.Close(name, board.SnapshotDateMismatch)
}

func (j *Jobs) reportStale(t Target, snaps []retention.Snapshot, now time.Time) {
	if t.Disabled || t.MaxAge <= 0 {
		j.Board.Close(t.Name, board.RepoStale)
		return
	}
	var newest time.Time
	if t.CreatedAt != nil {
		newest = *t.CreatedAt
	}
	for _, s := range snaps {
		if s.FirstSeenAt.After(newest) {
			newest = s.FirstSeenAt
		}
	}
	if newest.IsZero() || now.Sub(newest) > t.MaxAge {
		msg := "no snapshot in the repo yet"
		if !newest.IsZero() {
			msg = "no new snapshot since " + newest.Format(time.RFC3339)
		}
		j.Board.Open(t.Name, board.RepoStale, msg)
		return
	}
	j.Board.Close(t.Name, board.RepoStale)
}

func (j *Jobs) Prune(ctx context.Context) {
	j.mu.Lock()
	defer j.mu.Unlock()

	targets, err := j.targets(ctx)
	if err != nil {
		j.Logger.ErrorContext(ctx, "prune: list repos", "error", err)
		return
	}
	for _, t := range targets {
		held, holdErr := j.Store.Held(ctx, t.Name)
		if holdErr != nil || held {
			j.Logger.WarnContext(ctx, "skipping prune: repo is on hold", "repo", t.Name, "error", holdErr)
			continue
		}
		if err = j.pruneRepo(ctx, t); err != nil {
			j.Board.Open(t.Name, board.PruneFailed, err.Error())
			continue
		}
		j.Board.Close(t.Name, board.PruneFailed)
	}
}

func (j *Jobs) policy(name string) retention.Policy {
	return retention.Merge(j.Config.Retention, j.Fleet.Retention(name))
}

func (j *Jobs) pruneRepo(ctx context.Context, t Target) error {
	r := j.runner(t.Env)
	listed, err := r.Snapshots(ctx)
	if err != nil {
		return err
	}
	obs, err := j.Store.Observe(ctx, t.Name, listed, j.Now(), j.Config.MaxSnapshotSkew, false)
	if err != nil {
		return err
	}
	if len(obs.Suspicious) > 0 {
		return errors.New("new suspicious snapshots appeared; pruning stopped")
	}
	return j.forgetAndPrune(ctx, r, t.Name, obs.All)
}

func (j *Jobs) forgetAndPrune(ctx context.Context, r restic.Runner, name string, snaps []retention.Snapshot) error {
	forget := retention.Forget(snaps, j.Now(), j.policy(name))
	if len(forget) == 0 {
		return nil
	}
	resume, err := j.suspendGatewayLogin(ctx, name)
	if err != nil {
		return err
	}
	defer resume()
	if err = r.CheckReadData(ctx); err != nil {
		j.Board.Open(name, board.CheckFailed,
			"data check before prune failed; pruning is stopped until it passes: "+err.Error())
		return fmt.Errorf("data check before prune: %w", err)
	}
	j.Board.Close(name, board.CheckFailed)
	j.Logger.InfoContext(ctx, "forgetting snapshots", "repo", name, "count", len(forget))
	if unlockErr := r.Unlock(ctx); unlockErr != nil {
		j.Logger.WarnContext(ctx, "unlock stale locks failed", "repo", name, "error", unlockErr)
	}
	if err = r.Forget(ctx, forget...); err != nil {
		return describeLock(ctx, r, err)
	}
	if err = r.Prune(ctx); err != nil {
		return describeLock(ctx, r, err)
	}
	return nil
}

// suspendGatewayLogin removes the agent's gateway login, so nothing is uploaded between the data
// check and the prune, and waits LoginSettle. resume puts the login back; it logs, not returns,
// its errors. Repos without a gateway login get a no-op.
func (j *Jobs) suspendGatewayLogin(ctx context.Context, name string) (func(), error) {
	noop := func() {}
	repo, err := j.Store.Repo(ctx, name)
	if errors.Is(err, store.ErrRepoNotFound) {
		return noop, nil
	}
	if err != nil {
		return nil, err
	}
	if repo.GatewayPassword == "" {
		return noop, nil
	}
	if err = htpasswd.Remove(j.Config.GatewayHtpasswd, name); err != nil {
		return nil, err
	}
	resume := func() {
		pw, openErr := j.Vault.Open(repo.GatewayPassword)
		if openErr == nil {
			openErr = htpasswd.Set(j.Config.GatewayHtpasswd, name, pw)
		}
		if openErr != nil {
			j.Logger.ErrorContext(ctx, "restore the agent's gateway login after prune", "repo", name, "error", openErr)
		}
	}
	select {
	case <-ctx.Done():
		resume()
		return nil, ctx.Err()
	case <-time.After(j.LoginSettle):
	}
	return resume, nil
}

func describeLock(ctx context.Context, r restic.Runner, err error) error {
	if !restic.HasExitCode(err, restic.ExitRepoLocked) && !strings.Contains(err.Error(), "lock") {
		return err
	}
	locks, lockErr := r.Locks(ctx)
	if lockErr != nil || len(locks) == 0 {
		return err
	}
	var held []string
	for _, l := range locks {
		held = append(held, fmt.Sprintf("%s pid %d since %s", l.Hostname, l.PID, l.Time.Format(time.RFC3339)))
	}
	return fmt.Errorf("%w; locked by %s", err, strings.Join(held, ", "))
}

// Check reads a different tenth of the pack data each week.
func (j *Jobs) Check(ctx context.Context) {
	j.mu.Lock()
	defer j.mu.Unlock()

	_, week := j.Now().ISOWeek()
	slice := week%checkSlices + 1
	targets, err := j.targets(ctx)
	if err != nil {
		j.Logger.ErrorContext(ctx, "check: list repos", "error", err)
		return
	}
	for _, t := range targets {
		if err = j.runner(t.Env).Check(ctx, slice, checkSlices); err != nil {
			j.Board.Open(t.Name, board.CheckFailed, err.Error())
			continue
		}
		j.Board.Close(t.Name, board.CheckFailed)
	}
}

func (j *Jobs) Copy(ctx context.Context) {
	j.mu.Lock()
	defer j.mu.Unlock()

	targets, err := j.targets(ctx)
	if err != nil {
		j.Logger.ErrorContext(ctx, "copy: list repos", "error", err)
		return
	}
	for _, t := range targets {
		if t.Copy == nil {
			continue
		}
		if err = j.copyRepo(ctx, t); err != nil {
			j.Board.Open(t.Name, board.CopyFailed, err.Error())
			continue
		}
		j.Board.Close(t.Name, board.CopyFailed)
	}
}

func (j *Jobs) copyRepo(ctx context.Context, t Target) error {
	target := j.runner(t.Copy.Env)
	if err := target.Copy(ctx, t.Copy.FromEnv, copyPackMiB); err != nil {
		return err
	}
	if held, err := j.Store.Held(ctx, t.Name); err != nil || held {
		return err
	}
	listed, err := target.Snapshots(ctx)
	if err != nil {
		return fmt.Errorf("list copy: %w", err)
	}
	snaps, err := j.Store.ObserveCopy(ctx, t.Name, listed, j.Now())
	if err != nil {
		return err
	}
	if err = j.forgetAndPrune(ctx, target, t.Name, snaps); err != nil {
		return fmt.Errorf("copy retention: %w", err)
	}
	return nil
}

func (j *Jobs) ping(ctx context.Context) error {
	if j.Config.HealthcheckURL == "" {
		return nil
	}
	ctx, cancel := context.WithTimeout(ctx, pingTimeout)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, j.Config.HealthcheckURL, nil)
	if err != nil {
		return err
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return err
	}
	return resp.Body.Close()
}
