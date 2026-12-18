package config

import (
	"errors"
	"fmt"
	"net"
	"strconv"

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
