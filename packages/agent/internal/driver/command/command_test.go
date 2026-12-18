package command_test

import (
	"os"
	"path/filepath"
	"testing"

	"gopkg.in/yaml.v3"

	"backuperrr/agent/internal/driver"
	"backuperrr/agent/internal/driver/command"
	"backuperrr/agent/internal/lifecycle"
)

func TestRestoreCommandSeesBackupRoot(t *testing.T) {
	t.Parallel()
	out := filepath.Join(t.TempDir(), "out")
	var node yaml.Node
	cfg := `{backup: ["true"], restore: ["sh", "-c", "printf '%s %s' \"$BACKUP_ROOT\" \"$BACKUP_RESTORED\" > ` + out + `"]}`
	if err := yaml.Unmarshal([]byte(cfg), &node); err != nil {
		t.Fatal(err)
	}
	src, err := command.New(func(v any) error { return driver.StrictDecode(&node, v) })
	if err != nil {
		t.Fatal(err)
	}
	r := lifecycle.Restore{
		RunID:      "r",
		SnapshotID: "s",
		Restored:   "/restore/r",
		Staging:    "/staging/pg",
		InPlace:    true,
		Root:       "/host",
	}
	if err = src.PostRestore(t.Context(), r); err != nil {
		t.Fatalf("PostRestore() error = %v", err)
	}
	if b, _ := os.ReadFile(out); string(b) != "/host /restore/r/staging/pg" {
		t.Errorf("restore saw %q", b)
	}
	lines := src.(lifecycle.RestoreDescriber).DescribeRestore(r)
	if len(lines) != 1 || lines[0] == "" {
		t.Errorf("DescribeRestore() = %q", lines)
	}
}
