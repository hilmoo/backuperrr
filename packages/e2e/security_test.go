//go:build e2e

package e2e_test

import (
	"encoding/json"
	"fmt"
	"strings"
	"testing"
	"time"

	tc "github.com/testcontainers/testcontainers-go"

	modelsv1 "proto/models/v1"

	"backuperrr/e2e/harness"
)

const (
	normalRunsBeforeAnomaly = 3
	ransomwareFiles         = 40
	backdatedSnapshots      = 3
	genuineSnapshots        = 2
)

func TestEnrollAndProvision(t *testing.T) {
	t.Parallel()
	a := newFilesAgent(t, true)

	htpasswd, err := harness.ReadFile(t.Context(), stack.Gateway, "/auth/htpasswd")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains("\n"+string(htpasswd), "\n"+a.Name+":") {
		t.Errorf("no gateway login for %s in htpasswd", a.Name)
	}

	c, code, err := harness.RunToExit(t.Context(), harness.WorkerImage(),
		tc.WithEntrypoint("backupctl"),
		tc.WithCmd("recovery", "open", "/kit/kit.age", "--identity", "/kit/operator.key"),
		tc.WithFiles(
			tc.ContainerFile{
				HostFilePath:      "",
				Reader:            strings.NewReader(string(a.RecoveryKit(t))),
				ContainerFilePath: "/kit/kit.age",
				FileMode:          0o644,
			},
			tc.ContainerFile{
				HostFilePath:      "",
				Reader:            strings.NewReader(string(stack.OperatorKey)),
				ContainerFilePath: "/kit/operator.key",
				FileMode:          0o644,
			},
		),
	)
	t.Cleanup(func() { _ = c.Terminate(t.Context()) })
	if err != nil {
		t.Fatal(err)
	}
	out := harness.Logs(t.Context(), c)
	if code != 0 {
		t.Fatalf("recovery open exited %d:\n%s", code, out)
	}
	requireContains(t, "opened recovery kit", out, "RESTIC_PASSWORD", a.Name)
}

func TestRansomwareAnomaly(t *testing.T) {
	t.Parallel()
	a := newFilesAgent(t, false)
	for i := range normalRunsBeforeAnomaly {
		a.Exec(t, "sh", "-c", fmt.Sprintf("echo 'change %d' >> /data/app/a.txt", i))
		a.RunNowAndWait(t)
	}
	a.Exec(t, "sh", "-c", fmt.Sprintf(
		"for i in $(seq 1 %d); do echo \"encrypted $i\" > /data/app/f$i.txt; done", ransomwareFiles))
	a.RunNowAndWait(t)
	a.WaitAlert(t, modelsv1.DbSchemaAlertKind_DB_SCHEMA_ALERT_KIND_BACKUP_ANOMALY)
}

type agentCredentials struct {
	Repository string `json:"repository"`
	Password   string `json:"password"`
}

type resticSnapshot struct {
	ID    string   `json:"id"`
	Paths []string `json:"paths"`
}

func TestBackdatedJunkPutsRepoOnHold(t *testing.T) {
	t.Parallel()
	a := newFilesAgent(t, true)
	var genuine []string
	for range genuineSnapshots {
		genuine = append(genuine, a.RunNowAndWait(t).GetSnapshotId())
	}

	var creds agentCredentials
	if err := json.Unmarshal(a.ReadFile(t, "/state/credentials.json"), &creds); err != nil {
		t.Fatal(err)
	}
	restic := func(args ...string) (int, string) {
		return a.ExecEnv(t, []string{
			"RESTIC_REPOSITORY=" + creds.Repository, "RESTIC_PASSWORD=" + creds.Password,
			"RESTIC_CACHE_DIR=/tmp/attacker-cache",
		}, append([]string{"restic"}, args...)...)
	}

	a.Exec(t, "sh", "-c", "echo junk > /tmp/junk.txt")
	for d := range backdatedSnapshots {
		when := time.Now().AddDate(0, 0, -(d+2)).Format("2006-01-02") + " 23:59:00"
		if code, out := restic("backup", "--quiet", "--host", a.Name, "--time", when, "/tmp/junk.txt"); code != 0 {
			t.Fatalf("backdated upload exited %d:\n%s", code, out)
		}
	}
	if code, out := restic("forget", genuine[0]); code == 0 {
		t.Fatalf("the agent's own login deleted a snapshot:\n%s", out)
	}
	a.WaitAlert(t, modelsv1.DbSchemaAlertKind_DB_SCHEMA_ALERT_KIND_SNAPSHOT_DATE_MISMATCH)

	harness.Until(t, harness.PruneTickTimeout, "prune skipped for the held repo", func() (bool, error) {
		for line := range strings.Lines(stack.WorkerLog(t.Context())) {
			if strings.Contains(line, "skipping prune: repo is on hold") && strings.Contains(line, "repo="+a.Name) {
				return true, nil
			}
		}
		return false, nil
	})
	code, out := restic("snapshots", "--json")
	if code != 0 {
		t.Fatalf("restic snapshots exited %d:\n%s", code, out)
	}
	var snaps []resticSnapshot
	if err := json.Unmarshal([]byte(out), &snaps); err != nil {
		t.Fatalf("decode snapshots: %v\n%s", err, out)
	}
	for _, id := range genuine {
		found := false
		for _, s := range snaps {
			found = found || strings.HasPrefix(s.ID, id) || strings.HasPrefix(id, s.ID)
		}
		if !found {
			t.Errorf("real snapshot %s is gone", id)
		}
	}
}
