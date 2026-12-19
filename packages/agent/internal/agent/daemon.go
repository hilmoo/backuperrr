package agent

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/url"
	"sync"
	"time"

	"connectrpc.com/connect/v2"
	"filippo.io/age"
	"github.com/robfig/cron/v3"

	"backuperrr/agent/internal/lifecycle"
	"backuperrr/agent/internal/state"
	"backuperrr/agent/internal/syncer"
	"backuperrr/pkg/seal"
)

const (
	enrollBackoffFloor   = 5 * time.Second
	enrollBackoffCeiling = 5 * time.Minute
	backoffFactor        = 2
	repoProbeTimeout     = 30 * time.Second
)

type Daemon struct {
	Runtime  *Runtime
	Syncer   *syncer.Syncer
	Identity *age.HybridIdentity
	Hostname string
	// Gateway is where credentials from the controller must point; nil only with a manual repo.
	Gateway *url.URL

	baseCtx context.Context //nolint:containedctx // runs started by cron and commands outlive the call that started them
	runs    sync.WaitGroup

	mu           sync.Mutex
	cron         *cron.Cron
	entry        cron.EntryID
	retry        *time.Timer
	retryAttempt int
	cancelRun    context.CancelFunc

	configJSON    string
	configHash    string
	sendConfig    bool
	nextEnroll    time.Time
	enrollBackoff time.Duration
}

func (d *Daemon) logger() *slog.Logger { return d.Runtime.Logger }

// Run returns when ctx is done, after the runs in progress finish.
func (d *Daemon) Run(ctx context.Context) error {
	d.baseCtx = ctx
	d.cron = cron.New()
	var err error
	if d.configJSON, d.configHash, err = d.Runtime.Local.JSON(); err != nil {
		return err
	}
	d.sendConfig = true
	d.applyStartupPolicy(ctx)

	d.cron.Start()
	defer func() {
		<-d.cron.Stop().Done()
		d.stopRetry()
		d.runs.Wait()
	}()

	ticker := time.NewTicker(d.Runtime.Env.SyncInterval)
	defer ticker.Stop()
	for {
		d.tick(ctx)
		select {
		case <-ctx.Done():
			return nil
		case <-ticker.C:
		}
	}
}

func (d *Daemon) applyStartupPolicy(ctx context.Context) {
	p, ok, err := d.Runtime.State.Policy()
	if err != nil {
		d.logger().ErrorContext(ctx, "cached policy unreadable; using agent.yaml schedule", "error", err)
	}
	if err == nil && ok {
		if err = d.schedule(p.Schedule, p.Enabled); err == nil {
			return
		}
		d.logger().ErrorContext(ctx, "cached policy invalid; using agent.yaml schedule", "error", err)
	}
	if err = d.schedule(d.Runtime.Local.Schedule, true); err != nil {
		d.logger().ErrorContext(ctx, "agent.yaml schedule invalid; no scheduled backups", "error", err)
	}
}

func (d *Daemon) tick(ctx context.Context) {
	if !d.hasRepo() && time.Now().After(d.nextEnroll) {
		d.enroll(ctx)
	}
	d.sync(ctx)
}

func (d *Daemon) hasRepo() bool {
	if d.Runtime.Env.Manual() {
		return true
	}
	_, ok, err := d.Runtime.State.Credentials()
	return err == nil && ok
}

func (d *Daemon) enroll(ctx context.Context) {
	pub := d.Identity.Recipient().String()
	res, err := d.Syncer.Enroll(ctx, pub, d.Hostname)
	if err != nil {
		d.enrollBackoff = min(max(d.enrollBackoff*backoffFactor, enrollBackoffFloor), enrollBackoffCeiling)
		d.nextEnroll = time.Now().Add(d.enrollBackoff)
		if connect.CodeOf(err) == connect.CodeFailedPrecondition {
			d.logger().ErrorContext(ctx, "controller refused this key: reset enrollment for this agent in the UI",
				"fingerprint", seal.Fingerprint(pub), "error", err)
			return
		}
		d.logger().WarnContext(ctx, "enroll failed; retrying", "in", d.enrollBackoff, "error", err)
		return
	}
	d.enrollBackoff = 0
	d.nextEnroll = time.Now().Add(enrollBackoffCeiling)
	d.logger().InfoContext(ctx, "enrolled; waiting for the worker to provision the repo",
		"agent", res.AgentName, "fingerprint", res.KeyFingerprint, "status", res.Status)
}

func (d *Daemon) sync(ctx context.Context) {
	req := syncer.Request{
		Hostname: d.Hostname, PolicyVersion: 0, CredentialsVersion: 0, ConfigHash: d.configHash, ConfigJSON: nil,
	}
	if p, ok, err := d.Runtime.State.Policy(); err == nil && ok {
		req.PolicyVersion = p.Version
	}
	if c, ok, err := d.Runtime.State.Credentials(); err == nil && ok {
		req.CredentialsVersion = c.Version
	}
	if d.sendConfig {
		req.ConfigJSON = &d.configJSON
	}
	res, err := d.Syncer.Sync(ctx, req)
	if err != nil {
		if connect.CodeOf(err) == connect.CodePermissionDenied {
			d.logger().WarnContext(ctx, "controller rejected the sync: this agent is disabled in the UI", "error", err)
			return
		}
		d.logger().WarnContext(ctx, "sync failed; reports stay queued", "error", err)
		return
	}
	if res.DroppedCommands > 0 {
		d.logger().WarnContext(ctx, "ignoring commands whose ID is not a UUID", "count", res.DroppedCommands)
	}
	d.sendConfig = res.ConfigWanted
	if res.AgentName != "" {
		if err = d.Runtime.State.SaveAgentName(res.AgentName); err != nil {
			d.logger().ErrorContext(ctx, "save agent name", "error", err)
		}
	}
	if res.Credentials != nil {
		d.storeCredentials(ctx, *res.Credentials)
	}
	if res.Policy != nil {
		d.applyPolicy(ctx, *res.Policy)
	}
	for _, c := range res.Commands {
		d.handle(ctx, c)
	}
}

func (d *Daemon) storeCredentials(ctx context.Context, c syncer.Credentials) {
	var creds seal.AgentCredentials
	if err := seal.Open(c.Sealed, &creds, d.Identity); err != nil {
		d.logger().ErrorContext(ctx, "cannot open credentials sealed for this agent", "error", err)
		return
	}
	if stored, ok, err := d.Runtime.State.Credentials(); err == nil && ok && c.Version <= stored.Version {
		d.logger().WarnContext(ctx, "ignoring credentials that are not newer than the stored ones",
			"version", c.Version, "stored version", stored.Version)
		return
	}
	if err := d.checkRepository(creds); err != nil {
		d.logger().ErrorContext(ctx,
			"controller sent credentials for a repository other than the pinned gateway; ignoring them",
			"error", err)
		return
	}
	creds.Version = c.Version
	probe := d.Runtime.Restic(Repo{Agent: creds.Agent, Env: []string{
		"RESTIC_REPOSITORY=" + creds.Repository, "RESTIC_PASSWORD=" + creds.Password,
		"RESTIC_CACHE_DIR=" + d.Runtime.State.Path("restic-cache"),
	}})
	probeCtx, cancel := context.WithTimeout(ctx, repoProbeTimeout)
	defer cancel()
	if _, err := probe.Exists(probeCtx); err != nil {
		d.logger().ErrorContext(ctx, "new credentials do not open the repo; not saving them", "error", err)
		return
	}
	if err := d.Runtime.State.SaveCredentials(creds); err != nil {
		d.logger().ErrorContext(ctx, "save credentials", "error", err)
		return
	}
	d.logger().InfoContext(ctx, "credentials stored; backups can run", "agent", creds.Agent, "version", creds.Version)
}

func (d *Daemon) applyPolicy(ctx context.Context, p state.Policy) {
	if _, err := cron.ParseStandard(p.Schedule); err != nil {
		d.logger().ErrorContext(ctx, "invalid schedule from controller; keeping the current one",
			"version", p.Version, "schedule", p.Schedule, "error", err)
		return
	}
	if err := d.Runtime.State.SavePolicy(p); err != nil {
		d.logger().ErrorContext(ctx, "save policy", "error", err)
		return
	}
	if err := d.schedule(p.Schedule, p.Enabled); err != nil {
		d.logger().ErrorContext(ctx, "apply schedule", "error", err)
		return
	}
	d.logger().InfoContext(ctx, "policy updated", "version", p.Version, "schedule", p.Schedule, "enabled", p.Enabled)
}

func (d *Daemon) schedule(spec string, enabled bool) error {
	d.mu.Lock()
	defer d.mu.Unlock()
	if _, err := cron.ParseStandard(spec); err != nil {
		return err
	}
	if d.entry != 0 {
		d.cron.Remove(d.entry)
		d.entry = 0
	}
	if !enabled {
		return nil
	}
	id, err := d.cron.AddFunc(spec, func() { d.startBackup(TriggerSchedule, "") })
	if err != nil {
		return err
	}
	d.entry = id
	return nil
}

func (d *Daemon) handle(ctx context.Context, c syncer.Command) {
	switch c.Type {
	case syncer.CommandRunNow:
		d.startBackup(TriggerManual, c.ID)
	case syncer.CommandCancel:
		result := "nothing was running"
		if d.cancelCurrent() {
			result = "cancelled"
		}
		d.result(ctx, c.ID, "done", result)
	case syncer.CommandRestore:
		d.startRestore(c.ID, c.SnapshotID)
	default:
		d.logger().WarnContext(ctx, "ignoring unknown command", "command", c.ID, "type", c.Type)
		d.result(ctx, c.ID, "failed", "unknown command type")
	}
}

func (d *Daemon) startBackup(trigger Trigger, commandID string) {
	if trigger == TriggerSchedule {
		d.stopRetry()
		d.resetRetry()
	}
	d.runs.Go(func() {
		ctx, done := d.runContext()
		defer done()
		repo, err := d.repo()
		if err != nil {
			d.refuse(ctx, commandID, err)
			return
		}
		report, err := d.Runtime.Backup(ctx, repo, trigger, commandID)
		if err != nil {
			d.refuse(ctx, commandID, err)
			return
		}
		d.finished(ctx, commandID, report)
		if report.Status == "ok" {
			d.resetRetry()
		} else if trigger != TriggerManual {
			d.scheduleRetry(ctx)
		}
	})
}

func (d *Daemon) startRestore(commandID, snapshotID string) {
	d.runs.Go(func() {
		ctx, done := d.runContext()
		defer done()
		repo, err := d.repo()
		if err != nil {
			d.refuse(ctx, commandID, err)
			return
		}
		req := lifecycle.RestoreRequest{RunID: "", SnapshotID: snapshotID, InPlace: false, Sources: nil}
		report, err := d.Runtime.Restore(ctx, repo, req, TriggerManual, commandID)
		if err != nil {
			d.refuse(ctx, commandID, err)
			return
		}
		d.finished(ctx, commandID, report)
	})
}

func (d *Daemon) repo() (Repo, error) {
	name, err := d.Runtime.State.AgentName()
	if err != nil {
		return Repo{}, err
	}
	return d.Runtime.Repo(name)
}

func (d *Daemon) runContext() (context.Context, func()) {
	ctx, cancel := context.WithCancel(d.baseCtx)
	d.mu.Lock()
	d.cancelRun = cancel
	d.mu.Unlock()
	return ctx, func() {
		d.mu.Lock()
		d.cancelRun = nil
		d.mu.Unlock()
		cancel()
	}
}

func (d *Daemon) cancelCurrent() bool {
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.cancelRun == nil {
		return false
	}
	d.cancelRun()
	return true
}

func (d *Daemon) refuse(ctx context.Context, commandID string, err error) {
	if errors.Is(err, ErrBusy) || errors.Is(err, ErrNoCredentials) {
		d.logger().InfoContext(ctx, "skipping run", "reason", err)
	} else {
		d.logger().ErrorContext(ctx, "run not started", "error", err)
	}
	if commandID != "" {
		d.result(ctx, commandID, "failed", err.Error())
	}
}

func (d *Daemon) finished(ctx context.Context, commandID string, r state.RunReport) {
	if commandID == "" {
		return
	}
	status := "done"
	if r.Status != "ok" {
		status = "failed"
	}
	d.result(ctx, commandID, status, fmt.Sprintf("run %s %s", r.ID, r.Status))
}

func (d *Daemon) result(ctx context.Context, commandID, status, result string) {
	if err := d.Runtime.State.EnqueueResult(
		state.CommandResult{ID: commandID, Status: status, Result: result},
	); err != nil {
		d.logger().ErrorContext(ctx, "queue command result", "command", commandID, "error", err)
	}
}

func (d *Daemon) scheduleRetry(ctx context.Context) {
	d.mu.Lock()
	defer d.mu.Unlock()
	backoff := d.Runtime.Env.RetryBackoff
	if d.retryAttempt >= len(backoff) {
		return
	}
	wait := backoff[d.retryAttempt]
	if d.entry != 0 {
		if next := d.cron.Entry(d.entry).Next; !next.IsZero() && time.Now().Add(wait).After(next) {
			return
		}
	}
	d.retryAttempt++
	d.retry = time.AfterFunc(wait, func() { d.startBackup(TriggerRetry, "") })
	d.logger().InfoContext(ctx, "will retry the failed backup", "in", wait, "attempt", d.retryAttempt)
}

func (d *Daemon) stopRetry() {
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.retry != nil {
		d.retry.Stop()
		d.retry = nil
	}
}

func (d *Daemon) resetRetry() {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.retryAttempt = 0
}

func (d *Daemon) checkRepository(creds seal.AgentCredentials) error {
	if d.Gateway == nil {
		return errors.New("no gateway is pinned")
	}
	return checkSealedRepository(creds.Repository, creds.Agent, d.Gateway)
}
