package agent //nolint:testpackage // drives the unexported command handler

import (
	"log/slog"
	"os"
	"path/filepath"
	"testing"

	"backuperrr/agent/internal/state"
	"backuperrr/agent/internal/syncer"
	"backuperrr/pkg/seal"
)

// TestAudit_ControllerCommandIDWritesOutsideStateDir hands the daemon commands whose IDs a
// hostile controller chose. Their results must stay in the state's results folder.
func TestAudit_ControllerCommandIDWritesOutsideStateDir(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	dir := filepath.Join(root, "state")
	st, err := state.Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	if err = st.SaveCredentials(seal.AgentCredentials{
		Version: 1, Agent: "dev", Repository: "rest:https://dev:pw@gw/dev/", Password: "repo-password",
	}); err != nil {
		t.Fatal(err)
	}
	rt := new(Runtime)
	rt.State, rt.Logger = st, slog.New(slog.DiscardHandler)
	d := new(Daemon)
	d.Runtime = rt

	d.handle(t.Context(), syncer.Command{ID: "../../escaped", Type: syncer.CommandCancel, SnapshotID: ""})
	d.handle(t.Context(), syncer.Command{ID: "../credentials", Type: "wipe", SnapshotID: ""})

	if _, statErr := os.Stat(filepath.Join(root, "escaped.json")); statErr == nil {
		t.Errorf("command id ../../escaped created %s outside the state dir", filepath.Join(root, "escaped.json"))
	}
	creds, _, err := st.Credentials()
	if err != nil || creds.Password != "repo-password" {
		t.Errorf("command id ../credentials overwrote credentials.json: %+v, %v", creds, err)
	}
}
