package config

import (
	"bytes"
	"errors"
	"fmt"
	"os"
	"time"

	"github.com/caarlos0/env/v11"
	"gopkg.in/yaml.v3"

	"backuperrr/worker/internal/retention"
)

type Env struct {
	ConfigPath    string `env:"WORKER_CONFIG"         envDefault:"/etc/backup-worker/config.yaml"`
	ControllerURL string `env:"WORKER_CONTROLLER_URL"`
	Token         string `env:"WORKER_TOKEN"`
	ResticBinary  string `env:"RESTIC_BINARY"         envDefault:"restic"`
}

type Config struct {
	StateDB         string           `yaml:"state_db"`
	HealthcheckURL  string           `yaml:"healthcheck_url"`
	MaxSnapshotSkew time.Duration    `yaml:"max_snapshot_skew"`
	Retention       retention.Policy `yaml:"retention"`
	Schedule        Schedule         `yaml:"schedule"`
	Repos           []Repo           `yaml:"repos"`
}

type Schedule struct {
	Freshness string `yaml:"freshness"`
	Copy      string `yaml:"copy"`
	Prune     string `yaml:"prune"`
	Check     string `yaml:"check"`
}

type Repo struct {
	App          string        `yaml:"app"`
	Repository   string        `yaml:"repository"`
	PasswordFile string        `yaml:"password_file"`
	MaxAge       time.Duration `yaml:"max_age"`
	// KeepWithin overrides retention.keep_within for this repo, e.g. 48h for point-in-time repos.
	KeepWithin time.Duration `yaml:"keep_within"`
	Copy       *CopyTarget   `yaml:"copy"`
}

type CopyTarget struct {
	Repository   string `yaml:"repository"`
	PasswordFile string `yaml:"password_file"`
}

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
	return c, nil
}

// Env returns restic's environment for the repo's main copy.
func (r Repo) Env() []string {
	return []string{"RESTIC_REPOSITORY=" + r.Repository, "RESTIC_PASSWORD_FILE=" + r.PasswordFile}
}
