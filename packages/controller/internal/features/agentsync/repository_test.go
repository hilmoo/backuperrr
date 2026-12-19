package agentsync //nolint:testpackage // features may not import themselves from an external test package

import (
	"database/sql"
	"errors"
	"fmt"
	"slices"
	"testing"
	"time"

	"filippo.io/age"

	db "backuperrr/controller/internal/db/sqlc"
	"backuperrr/controller/internal/testdb"
	"backuperrr/pkg/synclimit"
)

func newKey(t *testing.T) string {
	t.Helper()
	id, err := age.GenerateHybridIdentity()
	if err != nil {
		t.Fatal(err)
	}
	return id.Recipient().String()
}

func TestEnrollIsIdempotentAndRefusesAnotherKey(t *testing.T) {
	t.Parallel()
	conn := testdb.Open(t)
	agentID, tok := testdb.CreateAgent(t, conn, "dev")
	svc := NewService(NewSQLiteRepository(conn), noAnomaly())
	ctx := t.Context()

	got, err := svc.AgentIDByAgentToken(ctx, tok)
	if err != nil || got != agentID {
		t.Fatalf("AgentIDByAgentToken() = %q, %v", got, err)
	}

	key := newKey(t)
	in := EnrollInput{PublicKey: key, Hostname: "h", AgentVersion: "1"}
	res, err := svc.Enroll(ctx, agentID, in)
	if err != nil || res.Status != AgentStatusEnrolled || res.AgentName != "dev" {
		t.Fatalf("first Enroll() = %+v, %v", res, err)
	}
	if _, err = svc.Enroll(ctx, agentID, in); err != nil {
		t.Fatalf("repeat Enroll() = %v", err)
	}

	other := EnrollInput{PublicKey: newKey(t), Hostname: "h", AgentVersion: "1"}
	if _, err = svc.Enroll(ctx, agentID, other); !errors.Is(err, ErrKeyMismatch) {
		t.Fatalf("Enroll() with another key = %v, want ErrKeyMismatch", err)
	}

	now := time.Now().Unix()
	if _, err = db.New(conn).UpdateAgentEnrollmentReset(ctx, db.UpdateAgentEnrollmentResetParams{
		EnrollmentResetAt: &now, ID: agentID,
	}); err != nil {
		t.Fatal(err)
	}
	if _, err = svc.Enroll(ctx, agentID, other); err != nil {
		t.Fatalf("Enroll() after reset = %v", err)
	}
	if _, err = svc.Enroll(ctx, agentID, in); !errors.Is(err, ErrKeyMismatch) {
		t.Fatalf("reset is single-use, got %v", err)
	}
}

func TestSyncHandsOverCredentialsUntilAcknowledged(t *testing.T) {
	t.Parallel()
	conn := testdb.Open(t)
	agentID, _ := testdb.CreateAgent(t, conn, "dev")
	svc := NewService(NewSQLiteRepository(conn), noAnomaly())
	ctx := t.Context()

	if _, err := svc.Enroll(
		ctx,
		agentID,
		EnrollInput{PublicKey: newKey(t), Hostname: "h", AgentVersion: "1"},
	); err != nil {
		t.Fatal(err)
	}
	sealed := "-----BEGIN AGE ENCRYPTED FILE-----"
	n, err := db.New(conn).UpdateAgentProvisioned(ctx, db.UpdateAgentProvisionedParams{
		SealedCredentials: &sealed, CredentialsVersion: 1, ReadyAt: new(time.Now().Unix()), ID: agentID,
	})
	if err != nil || n != 1 {
		t.Fatalf("provision: %d, %v", n, err)
	}

	sync := syncInput()
	res, err := svc.Sync(ctx, agentID, sync)
	if err != nil {
		t.Fatal(err)
	}
	if res.Credentials == nil || res.Credentials.Version != 1 || res.Credentials.Sealed != sealed {
		t.Fatalf("credentials = %+v, want version 1", res.Credentials)
	}
	if res.Policy == nil || !res.Policy.Enabled {
		t.Errorf("policy = %+v, want the enabled first policy", res.Policy)
	}
	if !res.ConfigWanted {
		t.Error("controller has no config yet but did not ask for it")
	}

	sync.CredentialsVersion = 1
	sync.PolicyVersion = 1
	if res, err = svc.Sync(ctx, agentID, sync); err != nil || res.Credentials != nil || res.Policy != nil {
		t.Fatalf("after ack: %+v, %v", res, err)
	}
	a, err := db.New(conn).GetAgent(ctx, agentID)
	if err != nil || a.SealedCredentials != nil {
		t.Fatalf("sealed credentials kept after ack: %v, %v", a.SealedCredentials, err)
	}
}

func TestFailedRunsShareOneAlertThatAnOkRunResolves(t *testing.T) {
	t.Parallel()
	conn := testdb.Open(t)
	agentID, _ := testdb.CreateAgent(t, conn, "dev")
	svc := NewService(NewSQLiteRepository(conn), noAnomaly())
	ctx := t.Context()
	start := time.Now().UTC().Truncate(time.Second)

	for i, r := range []RunReport{
		runReport("01937b4e-0000-7000-8000-000000000001", RunKindBackup, RunStatusFailed, start),
		runReport("01937b4e-0000-7000-8000-000000000002", RunKindBackup, RunStatusFailed, start.Add(time.Hour)),
		runReport("01937b4e-0000-7000-8000-000000000002", RunKindBackup, RunStatusFailed, start.Add(time.Hour)),
	} {
		if _, err := svc.Sync(ctx, agentID, syncInput(r)); err != nil {
			t.Fatalf("sync %d: %v", i, err)
		}
	}
	alerts, err := db.New(conn).ListAlerts(ctx, db.ListAlertsParams{OpenOnly: true, AgentID: &agentID})
	if err != nil || len(alerts) != 1 || alerts[0].Count != 2 {
		t.Fatalf("open alerts = %+v, %v; want one run_failed seen twice (the resent run is a duplicate)", alerts, err)
	}

	ok := runReport("01937b4e-0000-7000-8000-000000000003", RunKindBackup, RunStatusOK, start.Add(2*time.Hour))
	if _, err = svc.Sync(ctx, agentID, syncInput(ok)); err != nil {
		t.Fatal(err)
	}
	if alerts, _ = db.New(conn).
		ListAlerts(ctx, db.ListAlertsParams{OpenOnly: true, AgentID: &agentID}); len(
		alerts,
	) != 0 {
		t.Fatalf("open alerts after ok run = %+v", alerts)
	}
}

func TestDisabledAgentCannotSync(t *testing.T) {
	t.Parallel()
	conn := testdb.Open(t)
	agentID, _ := testdb.CreateAgent(t, conn, "dev")
	if _, err := db.New(conn).
		UpdateAgentStatus(t.Context(), db.UpdateAgentStatusParams{Status: "disabled", DisabledAt: nil, ID: agentID}); err != nil {
		t.Fatal(err)
	}
	svc := NewService(NewSQLiteRepository(conn), noAnomaly())
	_, err := svc.Sync(t.Context(), agentID, syncInput())
	if !errors.Is(err, ErrAgentDisabled) {
		t.Fatalf("Sync() = %v, want ErrAgentDisabled", err)
	}
}

func syncManyRuns(
	t *testing.T, svc Service, agentID string, idBase, total int, start time.Time, firstOK bool,
) []string {
	t.Helper()
	runs := make([]RunReport, 0, total)
	ids := make([]string, 0, total)
	for i := range total {
		status := RunStatusFailed
		if i == 0 && firstOK {
			status = RunStatusOK
		}
		id := fmt.Sprintf("01937b4e-0000-7000-8000-%012d", idBase+i)
		runs = append(runs, runReport(id, RunKindBackup, status, start.Add(time.Duration(i)*time.Minute)))
		ids = append(ids, id)
	}
	for batch := range slices.Chunk(runs, synclimit.MaxRuns) {
		if _, err := svc.Sync(t.Context(), agentID, syncInput(batch...)); err != nil {
			t.Fatal(err)
		}
	}
	return ids
}

func storedRunIDs(t *testing.T, conn *sql.DB, agentID string) map[string]bool {
	t.Helper()
	rows, err := db.New(conn).ListRunsByAgent(t.Context(), db.ListRunsByAgentParams{
		AgentID: agentID, Kind: nil, RowLimit: 10 * runsKeptPerAgent,
	})
	if err != nil {
		t.Fatal(err)
	}
	ids := map[string]bool{}
	for _, r := range rows {
		ids[r.ID] = true
	}
	return ids
}

func TestSyncKeepsTheNewestRunsAndTheNewestOkBackup(t *testing.T) {
	t.Parallel()
	conn := testdb.Open(t)
	devID, _ := testdb.CreateAgent(t, conn, "dev")
	webID, _ := testdb.CreateAgent(t, conn, "web")
	svc := NewService(NewSQLiteRepository(conn), noAnomaly())
	start := time.Now().UTC().Truncate(time.Second).Add(-24 * time.Hour)
	const total = runsKeptPerAgent + 10

	devRuns := syncManyRuns(t, svc, devID, 0, total, start, true)
	stored := storedRunIDs(t, conn, devID)
	if len(stored) != runsKeptPerAgent+1 {
		t.Errorf("dev keeps %d runs, want the newest %d and its only ok backup", len(stored), runsKeptPerAgent)
	}
	if !stored[devRuns[0]] {
		t.Error("the oldest run, dev's newest ok backup, was deleted")
	}
	for _, id := range devRuns[1 : total-runsKeptPerAgent] {
		if stored[id] {
			t.Errorf("old failed run %s survived", id)
		}
	}

	syncManyRuns(t, svc, webID, total, total, start, false)
	if stored = storedRunIDs(t, conn, webID); len(stored) != runsKeptPerAgent {
		t.Errorf("web keeps %d runs, want %d", len(stored), runsKeptPerAgent)
	}
	if len(storedRunIDs(t, conn, devID)) != runsKeptPerAgent+1 {
		t.Error("web's sync deleted dev's runs")
	}
}
