package manifest_test

import (
	"strings"
	"testing"

	"backuperrr/agent/internal/driver"
	"backuperrr/agent/internal/driver/command"
	"backuperrr/agent/internal/localconfig"
	"backuperrr/agent/internal/manifest"
)

func TestRoundTripKeepsVariablesUnexpanded(t *testing.T) {
	t.Setenv("PGPASSWORD", "secret")
	cfg, err := localconfig.Parse([]byte(`schedule: '@daily'
restore_dir: /restore
sources:
  - name: pg
    driver: command
    command:
      backup: [pg_dump, "--password=${PGPASSWORD}"]
      restore: [pg_restore, "${BACKUP_RESTORED}"]
hooks:
  pre_backup: [{run: [echo, pre]}]
  post_restore: [{run: [systemctl, start, app], timeout: 1m}]
`), driver.Registry{"command": command.New})
	if err != nil {
		t.Fatal(err)
	}
	b, err := manifest.Encode(manifest.New("dev", "1.2.3", "/staging", cfg.Reported))
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(b), "secret") || !strings.Contains(string(b), "${PGPASSWORD}") {
		t.Errorf("manifest = %s, want ${PGPASSWORD} unexpanded", b)
	}
	if strings.Contains(string(b), "pre_backup") {
		t.Errorf("manifest = %s, want only restore hooks", b)
	}
	m, err := manifest.Decode(b)
	if err != nil {
		t.Fatal(err)
	}
	if m.Agent != "dev" || m.StagingDir != "/staging" || len(m.Sources) != 1 || m.Sources[0].Driver != "command" ||
		len(m.Hooks.PostRestore) != 1 || m.Hooks.PostRestore[0].Timeout.Minutes() != 1 {
		t.Errorf("Decode() = %+v", m)
	}
}

func TestDecodeRejectsUnknownVersion(t *testing.T) {
	t.Parallel()
	if _, err := manifest.Decode([]byte(`{"version": 2}`)); err == nil {
		t.Error("Decode() accepted version 2")
	}
}
