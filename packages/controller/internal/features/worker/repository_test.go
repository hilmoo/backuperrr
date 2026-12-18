package worker //nolint:testpackage // features may not import themselves from an external test package

import (
	"log/slog"
	"testing"
	"time"

	db "backuperrr/controller/internal/db/sqlc"
	"backuperrr/controller/internal/testdb"
)

func TestSyncProvisionsOnlyEnrolledAgents(t *testing.T) {
	t.Parallel()
	conn := testdb.Open(t)
	q := db.New(conn)
	ctx := t.Context()
	enrolled, _ := testdb.CreateAgent(t, conn, "enrolled")
	pending, _ := testdb.CreateAgent(t, conn, "pending")
	now := time.Now().Unix()
	if err := q.UpdateAgentEnroll(ctx, db.UpdateAgentEnrollParams{
		PublicKey: new(
			"age1key",
		),
		KeyFingerprint: new("fp"),
		Now:            &now,
		Hostname:       new("h"),
		AgentVersion:   new("1"),
		ID:             enrolled,
	}); err != nil {
		t.Fatal(err)
	}
	svc := NewService(NewSQLiteRepository(conn), slog.New(slog.DiscardHandler))

	res, err := svc.Sync(ctx, syncInput())
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Provision) != 1 || res.Provision[0].AgentID != enrolled || res.Provision[0].CredentialsVersion != 1 {
		t.Fatalf("provision = %+v, want only the enrolled agent at version 1", res.Provision)
	}
	if len(res.Agents) != 2 || len(res.Retention) != 2 {
		t.Errorf("agents = %d, retention = %d, want 2 each", len(res.Agents), len(res.Retention))
	}

	res, err = svc.Sync(ctx, syncInput(withProvisioned(
		Provisioned{AgentID: enrolled, CredentialsVersion: 1, SealedCredentials: "c", SealedRecovery: "r"},
		Provisioned{AgentID: pending, CredentialsVersion: 1, SealedCredentials: "c", SealedRecovery: "r"},
	)))
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Provision) != 0 || len(res.Skipped) != 1 {
		t.Fatalf("after provisioning: provision = %+v, skipped = %v", res.Provision, res.Skipped)
	}
	a, err := q.GetAgent(ctx, enrolled)
	if err != nil || a.Status != "ready" || a.CredentialsVersion != 1 {
		t.Fatalf("enrolled agent = %+v, %v", a, err)
	}
	if _, err = q.GetLatestRecoveryKit(ctx, enrolled); err != nil {
		t.Errorf("no recovery kit stored: %v", err)
	}
	if p, _ := q.GetAgent(ctx, pending); p.Status != "pending" {
		t.Errorf("pending agent became %s", p.Status)
	}
}

func TestSyncAlertsAreStateNotEvents(t *testing.T) {
	t.Parallel()
	conn := testdb.Open(t)
	q := db.New(conn)
	ctx := t.Context()
	agentID, _ := testdb.CreateAgent(t, conn, "dev")
	svc := NewService(NewSQLiteRepository(conn), slog.New(slog.DiscardHandler))

	stale := AlertReport{Agent: new("dev"), Kind: "repo_stale", Message: "no new snapshot", Open: true}
	unknown := AlertReport{Agent: new("gone"), Kind: "repo_stale", Message: "x", Open: true}
	for range 3 {
		if _, err := svc.Sync(
			ctx,
			syncInput(withAlerts(stale, unknown)),
		); err != nil {
			t.Fatal(err)
		}
	}
	open, err := q.ListAlerts(ctx, db.ListAlertsParams{OpenOnly: true, AgentID: nil})
	if err != nil || len(open) != 1 || open[0].Count != 3 || *open[0].AgentID != agentID {
		t.Fatalf("open alerts = %+v, %v; want one repo_stale seen 3 times", open, err)
	}

	stale.Open = false
	if _, err = svc.Sync(ctx, syncInput(withAlerts(stale))); err != nil {
		t.Fatal(err)
	}
	if open, _ = q.ListAlerts(ctx, db.ListAlertsParams{OpenOnly: true, AgentID: nil}); len(open) != 0 {
		t.Fatalf("alert not resolved: %+v", open)
	}
}

func TestSyncStoresSnapshotsOfKnownAgents(t *testing.T) {
	t.Parallel()
	conn := testdb.Open(t)
	ctx := t.Context()
	agentID, _ := testdb.CreateAgent(t, conn, "dev")
	svc := NewService(NewSQLiteRepository(conn), slog.New(slog.DiscardHandler))
	at := time.Now().UTC().Truncate(time.Second)

	snap := SnapshotReport{
		Agent:       "dev",
		SnapshotID:  "abc",
		TakenAt:     at,
		FirstSeenAt: at,
		Paths:       []string{"/data"},
		Tags:        nil,
	}
	ghost := SnapshotReport{
		Agent: "adopted-by-hand", SnapshotID: "def", TakenAt: at, FirstSeenAt: at, Paths: nil, Tags: nil,
	}
	res, err := svc.Sync(ctx, syncInput(withSnapshots(snap, snap, ghost)))
	if err != nil || len(res.Skipped) != 1 {
		t.Fatalf("Sync() = %+v, %v", res.Skipped, err)
	}
	rows, err := db.New(conn).ListSnapshotsByAgent(ctx, db.ListSnapshotsByAgentParams{AgentID: agentID, RowLimit: 10})
	if err != nil || len(rows) != 1 || rows[0].PathsJson != `["/data"]` {
		t.Fatalf("snapshots = %+v, %v", rows, err)
	}
}

func syncInput(opts ...func(*SyncInput)) SyncInput {
	in := SyncInput{Version: "1", Provisioned: nil, ProvisionFailed: nil, Snapshots: nil, Alerts: nil}
	for _, opt := range opts {
		opt(&in)
	}
	return in
}

func withProvisioned(p ...Provisioned) func(*SyncInput) {
	return func(in *SyncInput) { in.Provisioned = p }
}

func withAlerts(a ...AlertReport) func(*SyncInput) {
	return func(in *SyncInput) { in.Alerts = a }
}

func withSnapshots(s ...SnapshotReport) func(*SyncInput) {
	return func(in *SyncInput) { in.Snapshots = s }
}
