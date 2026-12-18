package restic //nolint:testpackage // exercises the unexported output parser

import (
	"errors"
	"strings"
	"testing"
)

func TestParseBackupSummary(t *testing.T) {
	t.Parallel()

	out := strings.Join([]string{
		`{"message_type":"status","percent_done":0.5}`,
		`{"message_type":"summary","snapshot_id":"0330d98e","data_added":41233,"files_new":2}`,
	}, "\n")

	s, err := parseBackupSummary(strings.NewReader(out))
	if err != nil {
		t.Fatalf("parseBackupSummary() error = %v", err)
	}
	if s.SnapshotID != "0330d98e" || s.DataAdded != 41233 || s.FilesNew != 2 {
		t.Errorf("summary = %+v", s)
	}

	if _, err = parseBackupSummary(strings.NewReader(`{"message_type":"status"}`)); !errors.Is(err, ErrNoSummary) {
		t.Errorf("no summary: error = %v, want ErrNoSummary", err)
	}
}
