package config

import (
	"fmt"
	"net/url"
	"time"

	"github.com/caarlos0/env/v11"
)

type Config struct {
	ControllerURL string          `env:"AGENT_CONTROLLER_URL"`
	GatewayURL    string          `env:"AGENT_GATEWAY_URL"`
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

// Gateway is the only place the agent accepts a repository from the controller:
// AGENT_GATEWAY_URL, or AGENT_CONTROLLER_URL's scheme and host with path /restic.
func (c Config) Gateway() (*url.URL, error) {
	if c.GatewayURL != "" {
		u, err := url.Parse(c.GatewayURL)
		if err != nil {
			return nil, fmt.Errorf("AGENT_GATEWAY_URL: %w", err)
		}
		if u.Scheme != "http" && u.Scheme != "https" {
			return nil, fmt.Errorf("AGENT_GATEWAY_URL %q: scheme must be http or https", c.GatewayURL)
		}
		if u.Host == "" {
			return nil, fmt.Errorf("AGENT_GATEWAY_URL %q: host is required", c.GatewayURL)
		}
		if u.User != nil || u.RawQuery != "" || u.Fragment != "" || u.ForceQuery {
			return nil, fmt.Errorf("AGENT_GATEWAY_URL %q: must not have a user, query or fragment", c.GatewayURL)
		}
		return u, nil
	}
	u, err := url.Parse(c.ControllerURL)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
		return nil, fmt.Errorf(
			"set AGENT_GATEWAY_URL: AGENT_CONTROLLER_URL %q gives no http(s) host to derive the gateway from",
			c.ControllerURL)
	}
	return &url.URL{Scheme: u.Scheme, Host: u.Host, Path: "/restic"}, nil
}
