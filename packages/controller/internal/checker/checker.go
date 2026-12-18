// Package checker runs the controller's periodic checks: it opens and resolves alerts for
// conditions nobody reports (a silent agent or worker), queues restore drills, sends
// notifications and removes expired sessions.
package checker

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"log/slog"
	"time"

	"github.com/google/uuid"

	db "backuperrr/controller/internal/db/sqlc"
	"backuperrr/controller/internal/helper"
	"backuperrr/controller/internal/notify"
	"backuperrr/controller/internal/x/timex"
)

const (
	alertRunMissing        = "run_missing"
	alertSyncMissing       = "sync_missing"
	alertEnrollmentPending = "enrollment_pending"
	alertWorkerMissing     = "worker_missing"

	statusEnrolled = "enrolled"
	statusReady    = "ready"

	commandRestore = "restore"
)

type Config struct {
	Interval               time.Duration
	SyncMissingAfter       time.Duration
	EnrollmentPendingAfter time.Duration
	WorkerMissingAfter     time.Duration
	ReminderInterval       time.Duration
	// DrillInterval is how often each ready agent restores its newest snapshot; 0 disables drills.
	DrillInterval time.Duration
	PublicURL     string
}

type Notifier interface {
	Channels() []string
	Send(ctx context.Context, e notify.Event) error
}

type Checker struct {
	conn     *sql.DB
	q        *db.Queries
	notifier Notifier
	cfg      Config
	logger   *slog.Logger
	now      func() time.Time
	started  time.Time
}

func New(conn *sql.DB, notifier Notifier, cfg Config, logger *slog.Logger) *Checker {
	return &Checker{
		conn:     conn,
		q:        db.New(conn),
		notifier: notifier,
		cfg:      cfg,
		logger:   logger,
		now:      time.Now,
		started:  time.Now(),
	}
}

// Run ticks until ctx is done. Errors are logged and retried on the next tick.
func (c *Checker) Run(ctx context.Context) {
	ticker := time.NewTicker(c.cfg.Interval)
	defer ticker.Stop()
	for {
		if err := c.Tick(ctx); err != nil && ctx.Err() == nil {
			c.logger.ErrorContext(ctx, "checker tick failed", "error", err)
		}
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
	}
}

// Tick runs every check once.
func (c *Checker) Tick(ctx context.Context) error {
	now := c.now()
	_, err := helper.WithTx(ctx, c.conn, c.q, func(q *db.Queries) (struct{}, error) {
		if err := c.checkAgents(ctx, q, now); err != nil {
			return struct{}{}, err
		}
		if err := c.checkWorker(ctx, q, now); err != nil {
			return struct{}{}, err
		}
		return struct{}{}, c.queueDrills(ctx, q, now)
	})
	if err != nil {
		return err
	}
	if err = c.q.DeleteExpiredSessions(ctx, now.Unix()); err != nil {
		return fmt.Errorf("checker: delete sessions: %w", err)
	}
	return c.notify(ctx, now)
}

func (c *Checker) checkAgents(ctx context.Context, q *db.Queries, now time.Time) error {
	agents, err := q.ListAgents(ctx)
	if err != nil {
		return fmt.Errorf("checker: list agents: %w", err)
	}
	policies, err := latestPolicies(ctx, q)
	if err != nil {
		return err
	}
	lastOk, err := lastOkBackups(ctx, q)
	if err != nil {
		return err
	}
	for _, a := range agents {
		for kind, msg := range agentConditions(a, policies[a.ID], lastOk[a.ID], now, c.cfg) {
			if err = setAlert(ctx, q, helper.AlertKey{AgentID: &a.ID, Kind: kind}, msg, now); err != nil {
				return err
			}
		}
	}
	return nil
}

// agentConditions returns, per alert kind, the message while the condition holds and "" when
// it does not.
func agentConditions(a db.Agent, p db.Policy, lastOk *int64, now time.Time, cfg Config) map[string]string {
	out := map[string]string{alertRunMissing: "", alertSyncMissing: "", alertEnrollmentPending: ""}
	switch a.Status {
	case statusReady:
		if a.LastSyncAt != nil && now.Sub(timex.FromUnix(*a.LastSyncAt)) > cfg.SyncMissingAfter {
			out[alertSyncMissing] = fmt.Sprintf("agent has not synced since %s", formatTime(*a.LastSyncAt))
		}
		since := lastOk
		if since == nil {
			since = a.ReadyAt
		}
		maxAge := time.Duration(p.MaxAgeSeconds) * time.Second
		if p.Enabled != 0 && since != nil && now.Sub(timex.FromUnix(*since)) > maxAge {
			what := "no successful backup since " + formatTime(*since)
			if lastOk == nil {
				what = "no successful backup since the agent got its credentials at " + formatTime(*since)
			}
			out[alertRunMissing] = fmt.Sprintf("%s (max age %s)", what, maxAge)
		}
	case statusEnrolled:
		if a.EnrolledAt != nil && now.Sub(timex.FromUnix(*a.EnrolledAt)) > cfg.EnrollmentPendingAfter {
			out[alertEnrollmentPending] = fmt.Sprintf(
				"agent enrolled at %s but the worker has not provisioned it; is the worker running?",
				formatTime(*a.EnrolledAt))
		}
	}
	return out
}

func (c *Checker) checkWorker(ctx context.Context, q *db.Queries, now time.Time) error {
	key := helper.AlertKey{AgentID: nil, Kind: alertWorkerMissing}
	st, err := q.GetWorkerState(ctx)
	switch {
	case errors.Is(err, sql.ErrNoRows):
		msg := ""
		if now.Sub(c.started) > c.cfg.WorkerMissingAfter {
			msg = "the worker has never synced: nothing checks, prunes or copies the repos"
		}
		return setAlert(ctx, q, key, msg, now)
	case err != nil:
		return fmt.Errorf("checker: worker state: %w", err)
	}
	msg := ""
	if now.Sub(timex.FromUnix(st.LastSyncAt)) > c.cfg.WorkerMissingAfter {
		msg = "the worker has not synced since " + formatTime(st.LastSyncAt)
	}
	return setAlert(ctx, q, key, msg, now)
}

// queueDrills asks each ready, enabled agent to restore its newest snapshot into its restore
// directory once per DrillInterval. A failed drill opens restore_failed through the run report.
func (c *Checker) queueDrills(ctx context.Context, q *db.Queries, now time.Time) error {
	if c.cfg.DrillInterval <= 0 {
		return nil
	}
	agents, err := q.ListAgentsByStatus(ctx, statusReady)
	if err != nil {
		return fmt.Errorf("checker: list ready agents: %w", err)
	}
	policies, err := latestPolicies(ctx, q)
	if err != nil {
		return err
	}
	for _, a := range agents {
		if policies[a.ID].Enabled == 0 || a.ReadyAt == nil {
			continue
		}
		last, lastErr := q.GetLastCommandCreatedAt(ctx, db.GetLastCommandCreatedAtParams{
			AgentID: a.ID, Type: commandRestore,
		})
		if lastErr != nil {
			return fmt.Errorf("checker: last restore: %w", lastErr)
		}
		since := max(last, *a.ReadyAt)
		if now.Sub(timex.FromUnix(since)) < c.cfg.DrillInterval {
			continue
		}
		snap, snapErr := q.GetLatestSnapshot(ctx, a.ID)
		if errors.Is(snapErr, sql.ErrNoRows) {
			continue
		}
		if snapErr != nil {
			return fmt.Errorf("checker: latest snapshot: %w", snapErr)
		}
		id, idErr := uuid.NewV7()
		if idErr != nil {
			return idErr
		}
		err = q.CreateCommand(ctx, db.CreateCommandParams{
			ID: id.String(), AgentID: a.ID, Type: commandRestore, SnapshotID: &snap.SnapshotID, CreatedAt: now.Unix(),
		})
		if err != nil {
			return fmt.Errorf("checker: queue drill: %w", err)
		}
		c.logger.InfoContext(ctx, "queued restore drill", "agent", a.Name, "snapshot", snap.SnapshotID)
	}
	return nil
}

// notify sends opened, reminder and resolved events. A failed send is retried next tick.
func (c *Checker) notify(ctx context.Context, now time.Time) error {
	if len(c.notifier.Channels()) == 0 {
		return nil
	}
	rows, err := c.q.ListAlertsToNotify(ctx, now.Add(-c.cfg.ReminderInterval).Unix())
	if err != nil {
		return fmt.Errorf("checker: list alerts to notify: %w", err)
	}
	for _, a := range rows {
		e := notify.Event{
			Type:    notify.EventOpened,
			Agent:   deref(a.AgentName),
			Kind:    a.Kind,
			Message: a.Message,
			URL:     c.cfg.PublicURL + "/alerts",
			At:      now.UTC(),
		}
		if a.AgentID != nil {
			e.URL = c.cfg.PublicURL + "/agents/" + *a.AgentID
		}
		switch {
		case a.ResolvedAt != nil:
			e.Type = notify.EventResolved
		case a.NotifiedAt != nil:
			e.Type = notify.EventReminder
		}
		if err = c.notifier.Send(ctx, e); err != nil {
			c.logger.WarnContext(ctx, "notification failed; retrying next tick", "alert", a.ID, "error", err)
			continue
		}
		if e.Type == notify.EventResolved {
			err = c.q.MarkAlertResolveNotified(ctx, db.MarkAlertResolveNotifiedParams{Now: new(now.Unix()), ID: a.ID})
		} else {
			err = c.q.MarkAlertNotified(ctx, db.MarkAlertNotifiedParams{Now: new(now.Unix()), ID: a.ID})
		}
		if err != nil {
			return fmt.Errorf("checker: mark notified: %w", err)
		}
	}
	return nil
}

// setAlert opens the alert with msg, or resolves it when msg is empty.
func setAlert(ctx context.Context, q *db.Queries, key helper.AlertKey, msg string, now time.Time) error {
	if msg == "" {
		return helper.ResolveAlert(ctx, q, key, now)
	}
	return helper.OpenAlert(ctx, q, key, helper.AlertSourceController, msg, now)
}

func latestPolicies(ctx context.Context, q *db.Queries) (map[string]db.Policy, error) {
	rows, err := q.ListLatestPolicies(ctx)
	if err != nil {
		return nil, fmt.Errorf("checker: list policies: %w", err)
	}
	out := make(map[string]db.Policy, len(rows))
	for _, p := range rows {
		out[p.AgentID] = p
	}
	return out, nil
}

func lastOkBackups(ctx context.Context, q *db.Queries) (map[string]*int64, error) {
	rows, err := q.ListLastOkBackupTimes(ctx)
	if err != nil {
		return nil, fmt.Errorf("checker: last ok backups: %w", err)
	}
	out := make(map[string]*int64, len(rows))
	for _, r := range rows {
		out[r.AgentID] = &r.FinishedAt
	}
	return out, nil
}

func formatTime(unix int64) string {
	return timex.FromUnix(unix).Format(time.RFC3339)
}

func deref(s *string) string {
	if s == nil {
		return ""
	}
	return *s
}
