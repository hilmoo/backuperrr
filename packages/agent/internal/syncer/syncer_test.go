package syncer_test

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	modelsv1 "proto/models/v1"
	agentv1 "proto/services/agent/v1"
	"proto/services/agent/v1/agentv1connect"

	"connectrpc.com/connect/v2"
	"connectrpc.com/connect/v2/connecthttp"
	"github.com/google/uuid"

	"backuperrr/agent/internal/state"
	"backuperrr/agent/internal/syncer"
	"backuperrr/pkg/synclimit"
)

type fakeController struct {
	agentv1connect.UnimplementedAgentServiceHandler

	mu       sync.Mutex
	perSync  []int
	longText int
}

func (f *fakeController) AgentSync(
	_ context.Context, req *agentv1.AgentSyncRequest,
) (*agentv1.AgentSyncResponse, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.perSync = append(f.perSync, len(req.GetRuns()))
	for _, r := range req.GetRuns() {
		f.longText = max(f.longText, len(r.GetError()), len(r.GetWarnings()))
	}
	res := new(agentv1.AgentSyncResponse)
	res.Data = new(modelsv1.SyncModelResponse)
	return res, nil
}

func TestSyncSendsAtMostMaxRunsPerCall(t *testing.T) {
	t.Parallel()
	st, err := state.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	now := time.Now().UTC()
	long := "x" + strings.Repeat("é", synclimit.MaxReportTextBytes)
	for range 120 {
		id, idErr := uuid.NewV7()
		if idErr != nil {
			t.Fatal(idErr)
		}
		if err = st.Enqueue(state.RunReport{
			ID: id.String(), Kind: "backup", Trigger: "schedule", CommandID: "", Status: "failed",
			FailedStep: "", SnapshotID: "", BytesAdded: 0, FilesNew: 0, FilesChanged: 0, TotalFiles: 0,
			TotalBytes: 0, DurationMs: 0, RestorePath: "", Error: long, Warnings: long, StartedAt: now,
			FinishedAt: now,
		}); err != nil {
			t.Fatal(err)
		}
	}
	fake := new(fakeController)
	server := connect.NewServer()
	agentv1connect.RegisterAgentServiceHandler(server, fake)
	mux := http.NewServeMux()
	connecthttp.Mount(mux, server)
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)
	s := syncer.New(srv.URL, "token", "test", st)

	for range 3 {
		if _, err = s.Sync(t.Context(), syncer.Request{
			Hostname: "h", PolicyVersion: 0, CredentialsVersion: 0, ConfigHash: "", ConfigJSON: nil,
		}); err != nil {
			t.Fatal(err)
		}
	}

	if pending, _ := st.Pending(); len(pending) != 0 {
		t.Errorf("%d runs still queued after three syncs", len(pending))
	}
	want := []int{synclimit.MaxRuns, synclimit.MaxRuns, 120 - 2*synclimit.MaxRuns}
	if len(fake.perSync) != len(want) || fake.perSync[0] != want[0] || fake.perSync[2] != want[2] {
		t.Errorf("runs per sync = %v, want %v", fake.perSync, want)
	}
	if fake.longText > synclimit.MaxReportTextBytes {
		t.Errorf("error/warnings of %d bytes sent, want at most %d", fake.longText, synclimit.MaxReportTextBytes)
	}
}
