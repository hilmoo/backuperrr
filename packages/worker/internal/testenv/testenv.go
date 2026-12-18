// Package testenv sets up local restic repos and worker state for integration tests.
package testenv

import (
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"

	"filippo.io/age"

	"backuperrr/pkg/restic"
	"backuperrr/worker/internal/config"
	"backuperrr/worker/internal/provision"
	"backuperrr/worker/internal/retention"
	"backuperrr/worker/internal/store"
)

type Env struct {
	Root     string
	Config   config.Config
	Store    *store.Store
	Vault    provision.Vault
	Restic   restic.Runner
	Operator *age.HybridIdentity
}

const (
	maxSkew       = 24 * time.Hour
	keepWithin    = 14 * 24 * time.Hour
	keepDaily     = 7
	drillMaxBytes = 1 << 30
	samplePercent = 5
)

// New skips the test when restic is missing and returns a worker config whose storage is local.
func New(t *testing.T) *Env {
	t.Helper()
	if _, err := exec.LookPath("restic"); err != nil {
		t.Skip("restic not installed")
	}
	root := t.TempDir()
	workerID, err := age.GenerateHybridIdentity()
	if err != nil {
		t.Fatal(err)
	}
	operator, err := age.GenerateHybridIdentity()
	if err != nil {
		t.Fatal(err)
	}
	st, err := store.Open(t.Context(), filepath.Join(root, "worker.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = st.Close() })
	return &Env{
		Root: root,
		Config: config.Config{
			StateDB: filepath.Join(root, "worker.db"), IdentityFile: "unused-in-tests",
			RecoveryRecipients: []string{operator.Recipient().String()},
			StorageRoot:        filepath.Join(root, "main"), CopyRoot: filepath.Join(root, "copy"),
			GatewayURL: "https://backup.example.com/restic", GatewayHtpasswd: filepath.Join(root, "htpasswd"),
			HealthcheckURL: "", MaxSnapshotSkew: maxSkew,
			Retention: retention.Policy{KeepWithin: keepWithin, KeepDaily: keepDaily, KeepWeekly: 0, KeepMonthly: 0},
			Schedule:  config.Schedule{Freshness: "", Copy: "", Prune: "", Check: "", Drill: ""},
			Drill:     config.Drill{FullRestoreMaxBytes: drillMaxBytes, SamplePercent: samplePercent},
			Repos:     nil,
		},
		Store: st,
		Vault: provision.Vault{Identity: workerID, Recipient: workerID.Recipient().String()},
		Restic: restic.Runner{
			Binary:    "restic",
			Env:       []string{"RESTIC_CACHE_DIR=" + filepath.Join(root, "cache")},
			RetryLock: 0,
		},
		Operator: operator,
	}
}

func (e *Env) Provisioner() *provision.Provisioner {
	return &provision.Provisioner{
		Config: e.Config, Store: e.Store, Vault: e.Vault, Restic: e.Restic,
		Scratch: filepath.Join(e.Root, "scratch"), Now: func() time.Time { return time.Now().UTC() },
	}
}

// Runner opens repository with password.
func (e *Env) Runner(repository, password string) restic.Runner {
	r := e.Restic
	r.Env = append(append([]string{}, e.Restic.Env...), "RESTIC_REPOSITORY="+repository, "RESTIC_PASSWORD="+password)
	return r
}

// WriteFile creates a file below the env root and returns its path.
func (e *Env) WriteFile(t *testing.T, rel, content string) string {
	t.Helper()
	p := filepath.Join(e.Root, rel)
	if err := os.MkdirAll(filepath.Dir(p), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
	return p
}
