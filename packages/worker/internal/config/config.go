package config

import (
	"bytes"
	"errors"
	"fmt"
	"os"
	"strings"
	"time"

	"github.com/caarlos0/env/v11"
	"gopkg.in/yaml.v3"

	"backuperrr/worker/internal/retention"
)

type Env struct {
	ConfigPath    string        `env:"WORKER_CONFIG"         envDefault:"/etc/backup-worker/config.yaml"`
	ControllerURL string        `env:"WORKER_CONTROLLER_URL"`
	Token         string        `env:"WORKER_TOKEN"`
	SyncInterval  time.Duration `env:"WORKER_SYNC_INTERVAL"  envDefault:"1m"`
	ScratchDir    string        `env:"WORKER_SCRATCH_DIR"    envDefault:"/tmp/backup-worker"`
	ResticBinary  string        `env:"RESTIC_BINARY"         envDefault:"restic"`
}

type Config struct {
	StateDB string `yaml:"state_db"`
	// IdentityFile is the worker's own age identity; it encrypts the repo passwords in StateDB.
	IdentityFile string `yaml:"identity_file"`
	// RecoveryRecipients are the operator's age public keys; recovery kits are sealed to them.
	RecoveryRecipients []string `yaml:"recovery_recipients"`
	// RecoveryRecipientsFile adds the keys of an age recipients file, one per line.
	RecoveryRecipientsFile string `yaml:"recovery_recipients_file"`
	// StorageRoot is where provisioned repos live: <storage_root>/<agent name>.
	StorageRoot string `yaml:"storage_root"`
	// CopyRoot, when set, gets a second copy of every provisioned repo.
	CopyRoot string `yaml:"copy_root"`
	// GatewayURL is the append-only gateway as agents reach it.
	GatewayURL string `yaml:"gateway_url"`
	// GatewayHtpasswd is the gateway's login file, shared with the gateway read-only.
	GatewayHtpasswd string           `yaml:"gateway_htpasswd"`
	HealthcheckURL  string           `yaml:"healthcheck_url"`
	MaxSnapshotSkew time.Duration    `yaml:"max_snapshot_skew"`
	Retention       retention.Policy `yaml:"retention"`
	Schedule        Schedule         `yaml:"schedule"`
	Drill           Drill            `yaml:"drill"`
	// Repos are static repos made by hand, adopted rather than provisioned.
	Repos []Repo `yaml:"repos"`
}

type Schedule struct {
	Freshness string `yaml:"freshness"`
	Copy      string `yaml:"copy"`
	Prune     string `yaml:"prune"`
	Check     string `yaml:"check"`
	Drill     string `yaml:"drill"`
}

type Drill struct {
	// FullRestoreMaxBytes is the largest snapshot restored in full; larger ones restore a sample.
	FullRestoreMaxBytes int64 `yaml:"full_restore_max_bytes"`
	// SamplePercent of files is restored when the snapshot is too large to restore in full.
	SamplePercent int `yaml:"sample_percent"`
}

type Repo struct {
	Name         string        `yaml:"name"`
	Repository   string        `yaml:"repository"`
	PasswordFile string        `yaml:"password_file"`
	MaxAge       time.Duration `yaml:"max_age"`
	Copy         *CopyTarget   `yaml:"copy"`
}

type CopyTarget struct {
	Repository   string `yaml:"repository"`
	PasswordFile string `yaml:"password_file"`
}

const (
	defaultFullRestoreMax = 1 << 30
	defaultSamplePercent  = 5
)

func LoadEnv() (Env, error) {
	var e Env
	if err := env.Parse(&e); err != nil {
		return e, fmt.Errorf("env config: %w", err)
	}
	return e, nil
}

func Load(path string) (Config, error) {
	b, err := os.ReadFile(path)
	if err != nil {
		return Config{}, fmt.Errorf("worker config: %w", err)
	}
	var c Config
	dec := yaml.NewDecoder(bytes.NewReader(b))
	dec.KnownFields(true)
	if err = dec.Decode(&c); err != nil {
		return Config{}, fmt.Errorf("worker config %s: %w", path, err)
	}
	if c.StateDB == "" {
		return Config{}, errors.New("worker config: state_db is required")
	}
	if c.MaxSnapshotSkew <= 0 {
		return Config{}, errors.New("worker config: max_snapshot_skew must be positive")
	}
	if c.RecoveryRecipientsFile != "" {
		keys, keysErr := readRecipients(c.RecoveryRecipientsFile)
		if keysErr != nil {
			return Config{}, keysErr
		}
		c.RecoveryRecipients = append(c.RecoveryRecipients, keys...)
	}
	if c.Drill.FullRestoreMaxBytes <= 0 {
		c.Drill.FullRestoreMaxBytes = defaultFullRestoreMax
	}
	if c.Drill.SamplePercent <= 0 {
		c.Drill.SamplePercent = defaultSamplePercent
	}
	return c, nil
}

// CanProvision reports whether the config has what provisioning needs.
func (c Config) CanProvision() error {
	switch {
	case c.IdentityFile == "":
		return errors.New("identity_file is required to provision repos")
	case len(c.RecoveryRecipients) == 0:
		return errors.New("recovery_recipients is required to provision repos")
	case c.StorageRoot == "", c.GatewayURL == "", c.GatewayHtpasswd == "":
		return errors.New("storage_root, gateway_url and gateway_htpasswd are required to provision repos")
	}
	return nil
}

func readRecipients(path string) ([]string, error) {
	b, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("worker config: recovery_recipients_file: %w", err)
	}
	var keys []string
	for line := range strings.Lines(string(b)) {
		line = strings.TrimSpace(line)
		if line != "" && !strings.HasPrefix(line, "#") {
			keys = append(keys, line)
		}
	}
	return keys, nil
}
