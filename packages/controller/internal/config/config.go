package config

import (
	"errors"
	"fmt"
	"net"
	"strconv"
	"time"

	"github.com/caarlos0/env/v11"
)

type Config struct {
	ListenAddr string `env:"LISTEN_ADDR" envDefault:"127.0.0.1:8080"`
	ListenHost string `env:"-"`
	ListenPort int    `env:"-"`
	LogLevel   string `env:"LOG_LEVEL"   envDefault:"INFO"`
	LogOutput  string `env:"LOG_OUTPUT"  envDefault:"stdout"`

	Secret        string `env:"SECRET,required"`
	AdminPassword string `env:"ADMIN_PASSWORD,required"`
	AdminToken    string `env:"ADMIN_TOKEN,required"`
	WorkerToken   string `env:"WORKER_TOKEN,required"`
	AppEnv        string `env:"APP_ENV"`
	IsProd        bool

	DatabaseURL    string `env:"DATABASE_URL,required"`
	MigrateOnStart bool   `env:"MIGRATE_ON_START"`

	// PublicURL is the controller as agents and people reach it, for snippets and notification links.
	PublicURL string `env:"PUBLIC_URL" envDefault:"http://localhost:8080"`

	Notify  Notify  `envPrefix:"NOTIFY_"`
	SMTP    SMTP    `envPrefix:"SMTP_"`
	Checker Checker `envPrefix:"CHECK_"`
	Anomaly Anomaly `envPrefix:"ANOMALY_"`
}

type Notify struct {
	WebhookURL string `env:"WEBHOOK_URL"`
}

type SMTP struct {
	Host     string   `env:"HOST"`
	Port     int      `env:"PORT"     envDefault:"587"`
	Username string   `env:"USERNAME"`
	Password string   `env:"PASSWORD"`
	From     string   `env:"FROM"`
	To       []string `env:"TO"                        envSeparator:","`
}

type Checker struct {
	Interval               time.Duration `env:"INTERVAL"                 envDefault:"1m"`
	SyncMissingAfter       time.Duration `env:"SYNC_MISSING_AFTER"       envDefault:"5m"`
	EnrollmentPendingAfter time.Duration `env:"ENROLLMENT_PENDING_AFTER" envDefault:"15m"`
	WorkerMissingAfter     time.Duration `env:"WORKER_MISSING_AFTER"     envDefault:"2h"`
	ReminderInterval       time.Duration `env:"REMINDER_INTERVAL"        envDefault:"24h"`
	// DrillInterval is how often each ready agent gets a restore drill; 0 turns drills off.
	DrillInterval time.Duration `env:"DRILL_INTERVAL" envDefault:"720h"`
}

type Anomaly struct {
	History       int     `env:"HISTORY"         envDefault:"10"`
	MinHistory    int     `env:"MIN_HISTORY"     envDefault:"3"`
	ChangedRatio  float64 `env:"CHANGED_RATIO"   envDefault:"0.3"`
	ChangedFactor float64 `env:"CHANGED_FACTOR"  envDefault:"5"`
	AddedFactor   float64 `env:"ADDED_FACTOR"    envDefault:"10"`
	AddedMinBytes int64   `env:"ADDED_MIN_BYTES" envDefault:"104857600"`
}

func LoadConfig() (Config, error) {
	var c Config
	if err := env.Parse(&c); err != nil {
		return c, fmt.Errorf("env config: %w", err)
	}

	host, portStr, err := net.SplitHostPort(c.ListenAddr)
	if err != nil {
		return c, fmt.Errorf("invalid LISTEN_ADDR %q: %w", c.ListenAddr, err)
	}
	port, err := strconv.Atoi(portStr)
	if err != nil {
		return c, fmt.Errorf("invalid port in LISTEN_ADDR %q: %w", c.ListenAddr, err)
	}
	if port < 0 || port > 65535 {
		return c, fmt.Errorf("port in LISTEN_ADDR %q out of range (0-65535)", c.ListenAddr)
	}

	c.ListenHost = host
	c.ListenPort = port

	c.IsProd = c.AppEnv == "production"

	if c.IsProd {
		if err = validateProdSecrets(c); err != nil {
			return c, err
		}
	}

	return c, nil
}

const (
	minProdSecretLen   = 32
	minProdPasswordLen = 12
)

func validateProdSecrets(c Config) error {
	tokens := []struct{ name, value string }{
		{"SECRET", c.Secret},
		{"ADMIN_TOKEN", c.AdminToken},
		{"WORKER_TOKEN", c.WorkerToken},
	}
	seen := map[string]string{}
	for _, t := range tokens {
		if len(t.value) < minProdSecretLen {
			return fmt.Errorf("%s must be at least %d characters when APP_ENV=production", t.name, minProdSecretLen)
		}
		if other, dup := seen[t.value]; dup {
			return fmt.Errorf("%s and %s must differ when APP_ENV=production", other, t.name)
		}
		seen[t.value] = t.name
	}
	if len(c.AdminPassword) < minProdPasswordLen {
		return errors.New("ADMIN_PASSWORD must be at least 12 characters when APP_ENV=production")
	}
	return nil
}
