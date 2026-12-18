package config

import (
	"fmt"
	"time"

	"github.com/caarlos0/env/v11"
)

type Config struct {
	ControllerURL string        `env:"AGENT_CONTROLLER_URL"`
	Token         string        `env:"AGENT_TOKEN"`
	ConfigPath    string        `env:"AGENT_CONFIG"         envDefault:"/etc/backup-agent/agent.yaml"`
	StateDir      string        `env:"AGENT_STATE_DIR"      envDefault:"/state"`
	StagingDir    string        `env:"AGENT_STAGING_DIR"    envDefault:"/staging"`
	SyncInterval  time.Duration `env:"AGENT_SYNC_INTERVAL"  envDefault:"30s"`
	RetryLock     time.Duration `env:"AGENT_RETRY_LOCK"     envDefault:"2h"`
	// RetryBackoff are the waits before retrying a failed scheduled backup, never past the next
	// scheduled run.
	RetryBackoff []time.Duration `env:"AGENT_RETRY_BACKOFF" envDefault:"5m,15m,45m" envSeparator:","`
	ResticBinary string          `env:"RESTIC_BINARY"       envDefault:"restic"`
	LogLevel     string          `env:"LOG_LEVEL"           envDefault:"INFO"`

	// Manual mode: with a repository and password set here, the agent skips enrollment, e.g.
	// for repos made by hand.
	ManualRepository   string `env:"RESTIC_REPOSITORY"`
	ManualPassword     string `env:"RESTIC_PASSWORD"`
	ManualPasswordFile string `env:"RESTIC_PASSWORD_FILE"`
}

func Load() (Config, error) {
	var c Config
	if err := env.Parse(&c); err != nil {
		return c, fmt.Errorf("env config: %w", err)
	}
	return c, nil
}

// Manual reports whether the repo comes from the environment instead of enrollment.
func (c Config) Manual() bool {
	return c.ManualRepository != "" && (c.ManualPassword != "" || c.ManualPasswordFile != "")
}
