package checker //nolint:testpackage // drives the clock through the unexported now field

import (
	"context"
	"log/slog"
	"sync"
	"testing"
	"time"

	db "backuperrr/controller/internal/db/sqlc"
	"backuperrr/controller/internal/notify"
	"backuperrr/controller/internal/testdb"
)

type fakeNotifier struct {
	mu     sync.Mutex
	events []notify.Event
}

func (f *fakeNotifier) Channels() []string { return []string{"fake"} }

func (f *fakeNotifier) Send(_ context.Context, e notify.Event) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.events = append(f.events, e)
	return nil
}

func (f *fakeNotifier) types() []notify.EventType {
	f.mu.Lock()
	defer f.mu.Unlock()
	out := make([]notify.EventType, 0, len(f.events))
	for _, e := range f.events {
		out = append(out, e.Type)
	}
	return out
}

func testConfig() Config {
	return Config{
		Interval:               time.Minute,
		SyncMissingAfter:       5 * time.Minute,
		EnrollmentPendingAfter: 15 * time.Minute,
		WorkerMissingAfter:     2 * time.Hour,
		ReminderInterval:       24 * time.Hour,
		DrillInterval:          720 * time.Hour,
		PublicURL:              "http://ui",
	}
}

func TestSilentAgentRaisesOneNotificationNotOnePerTick(t *testing.T) {
	t.Parallel()
	conn := testdb.Open(t)
	q := db.New(conn)
	ctx := t.Context()
	agentID, _ := testdb.CreateAgent(t, conn, "dev")

	start := time.Date(2026, 12, 18, 10, 0, 0, 0, time.UTC)
	ready := start.Unix()
	testdb.MakeReady(t, conn, agentID, start)
	_ = q.UpdateAgentSeen(
		ctx,
		db.UpdateAgentSeenParams{Hostname: new("h"), AgentVersion: new("1"), LastSyncAt: &ready, ID: agentID},
	)
	if err := q.UpsertWorkerState(ctx, db.UpsertWorkerStateParams{LastSyncAt: ready, Version: "1"}); err != nil {
		t.Fatal(err)
	}

	n := &fakeNotifier{mu: sync.Mutex{}, events: nil}
	c := New(conn, n, testConfig(), slog.New(slog.DiscardHandler))
	c.started = start
	for _, offset := range []time.Duration{time.Minute, 4 * time.Hour, 5 * time.Hour, 6 * time.Hour} {
		c.now = func() time.Time { return start.Add(offset) }
		if err := c.Tick(ctx); err != nil {
			t.Fatalf("tick at +%s: %v", offset, err)
		}
	}

	open, err := q.ListAlerts(ctx, db.ListAlertsParams{OpenOnly: true, AgentID: nil})
	if err != nil {
		t.Fatal(err)
	}
	kinds := map[string]bool{}
	for _, a := range open {
		kinds[a.Kind] = true
	}
	for _, want := range []string{alertRunMissing, alertSyncMissing, alertWorkerMissing} {
		if !kinds[want] {
			t.Errorf("missing open %s alert; open = %v", want, kinds)
		}
	}
	if got := len(n.types()); got != 3 {
		t.Errorf("sent %d notifications (%v), want 3: one per open alert", got, n.types())
	}

	c.now = func() time.Time { return start.Add(31 * time.Hour) }
	if err = c.Tick(ctx); err != nil {
		t.Fatal(err)
	}
	reminders := 0
	for _, typ := range n.types() {
		if typ == notify.EventReminder {
			reminders++
		}
	}
	if reminders != 3 {
		t.Errorf("reminders after a day = %d, want 3", reminders)
	}
}

func TestQueueDrillAfterIntervalWhenASnapshotExists(t *testing.T) {
	t.Parallel()
	conn := testdb.Open(t)
	q := db.New(conn)
	ctx := t.Context()
	agentID, _ := testdb.CreateAgent(t, conn, "dev")
	start := time.Date(2026, 12, 18, 10, 0, 0, 0, time.UTC)
	ready := start.Unix()
	testdb.MakeReady(t, conn, agentID, start)
	if err := q.InsertSnapshotIgnoringDuplicate(ctx, db.InsertSnapshotIgnoringDuplicateParams{
		ID:          "s1",
		AgentID:     agentID,
		SnapshotID:  "abc",
		TakenAt:     ready,
		FirstSeenAt: ready,
		PathsJson:   "[]",
		TagsJson:    "[]",
	}); err != nil {
		t.Fatal(err)
	}

	c := New(conn, notify.New(), testConfig(), slog.New(slog.DiscardHandler))
	for _, offset := range []time.Duration{24 * time.Hour, 721 * time.Hour, 722 * time.Hour} {
		c.now = func() time.Time { return start.Add(offset) }
		if err := c.Tick(ctx); err != nil {
			t.Fatal(err)
		}
	}
	cmds, err := q.ListCommandsByAgent(ctx, db.ListCommandsByAgentParams{AgentID: agentID, RowLimit: 10})
	if err != nil || len(cmds) != 1 || cmds[0].Type != commandRestore || *cmds[0].SnapshotID != "abc" {
		t.Fatalf("commands = %+v, %v; want exactly one restore drill of abc", cmds, err)
	}
}
