package config

import (
	"fmt"
	"time"

	"github.com/caarlos0/env/v11"
)

type Config struct {
	ControllerURL string        `env:"AGENT_CONTROLLER_URL,required"`
	Token         string        `env:"AGENT_TOKEN,required"`
	ManifestPath  string        `env:"AGENT_MANIFEST"                envDefault:"/etc/backup-agent/manifest.yaml"`
	StateDir      string        `env:"AGENT_STATE_DIR"               envDefault:"/state"`
	StagingDir    string        `env:"AGENT_STAGING_DIR"             envDefault:"/staging"`
	SyncInterval  time.Duration `env:"AGENT_SYNC_INTERVAL"           envDefault:"30s"`
	RetryLock     time.Duration `env:"AGENT_RETRY_LOCK"              envDefault:"2h"`
	ResticBinary  string        `env:"RESTIC_BINARY"                 envDefault:"restic"`
	LogLevel      string        `env:"LOG_LEVEL"                     envDefault:"INFO"`
}

func Load() (Config, error) {
	var c Config
	if err := env.Parse(&c); err != nil {
		return c, fmt.Errorf("env config: %w", err)
	}
	return c, nil
}
