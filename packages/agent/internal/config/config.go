package config

import (
	"fmt"
	"time"

	"github.com/caarlos0/env/v11"
)

type Config struct {
	ControllerURL string          `env:"AGENT_CONTROLLER_URL"`
	Token         string          `env:"AGENT_TOKEN"`
	ConfigPath    string          `env:"AGENT_CONFIG"         envDefault:"/etc/backup-agent/agent.yaml"`
	StateDir      string          `env:"AGENT_STATE_DIR"      envDefault:"/state"`
	StagingDir    string          `env:"AGENT_STAGING_DIR"    envDefault:"/staging"`
	SyncInterval  time.Duration   `env:"AGENT_SYNC_INTERVAL"  envDefault:"30s"`
	RetryLock     time.Duration   `env:"AGENT_RETRY_LOCK"     envDefault:"2h"`
	RetryBackoff  []time.Duration `env:"AGENT_RETRY_BACKOFF"  envDefault:"5m,15m,45m"                   envSeparator:","`
	ResticBinary  string          `env:"RESTIC_BINARY"        envDefault:"restic"`
	LogLevel      string          `env:"LOG_LEVEL"            envDefault:"INFO"`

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

func (c Config) Manual() bool {
	return c.ManualRepository != "" && (c.ManualPassword != "" || c.ManualPasswordFile != "")
}
