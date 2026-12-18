package postgres

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	"backuperrr/agent/internal/lifecycle"
)

const (
	defaultPort = "5432"
	dumpFile    = "database.dump"
)

var varRef = regexp.MustCompile(`^\$\{[A-Za-z_][A-Za-z0-9_]*\}$`)

type Config struct {
	Host     string `yaml:"host"`
	Port     string `yaml:"port"`
	User     string `yaml:"user"`
	Database string `yaml:"database"`
	// Password must be one ${VAR}: the config is reported and stored in snapshots unexpanded.
	Password     string        `yaml:"password"`
	PasswordFile string        `yaml:"password_file"`
	SSLMode      string        `yaml:"sslmode"`
	Timeout      time.Duration `yaml:"timeout"`
}

type Source struct {
	lifecycle.Base

	cfg Config
}

var (
	_ lifecycle.Source           = (*Source)(nil)
	_ lifecycle.RestoreDescriber = (*Source)(nil)
)

func New(decode func(v any) error) (lifecycle.Source, error) {
	var cfg Config
	if err := decode(&cfg); err != nil {
		return nil, err
	}
	if err := cfg.check(); err != nil {
		return nil, fmt.Errorf("postgres: %w", err)
	}
	if cfg.Port == "" {
		cfg.Port = defaultPort
	}
	return &Source{Base: lifecycle.Base{}, cfg: cfg}, nil
}

func (c Config) check() error {
	var errs []error
	for _, f := range [][2]string{{"host", c.Host}, {"user", c.User}, {"database", c.Database}} {
		if f[1] == "" {
			errs = append(errs, fmt.Errorf("%s is required", f[0]))
		}
	}
	if c.Password != "" && c.PasswordFile != "" {
		errs = append(errs, errors.New("set password or password_file, not both"))
	}
	if c.Password != "" && !varRef.MatchString(c.Password) {
		errs = append(errs, errors.New("password must be one ${VAR} reference: "+
			"agent.yaml is reported to the controller and stored in every snapshot"))
	}
	if c.PasswordFile != "" && !filepath.IsAbs(c.PasswordFile) {
		errs = append(errs, fmt.Errorf("password_file %q must be an absolute path", c.PasswordFile))
	}
	if c.Timeout < 0 {
		errs = append(errs, errors.New("timeout must not be negative"))
	}
	return errors.Join(errs...)
}

func (s *Source) Validate(ctx context.Context) error {
	for _, tool := range []string{"pg_dump", "pg_restore", "psql"} {
		if _, err := exec.LookPath(tool); err != nil {
			return fmt.Errorf("postgres: %s not found; use the agent-postgres image: %w", tool, err)
		}
	}
	return s.ping(ctx)
}

func (s *Source) PreBackup(ctx context.Context, b lifecycle.Backup) (lifecycle.Plan, error) {
	dump := filepath.Join(b.Staging, dumpFile)
	if err := s.run(ctx, "pg_dump", "--format=custom", "--compress=0", "--file="+dump); err != nil {
		return lifecycle.Plan{}, err
	}
	return lifecycle.Plan{Paths: []string{b.Staging}, Excludes: nil, Tags: nil}, nil
}

func (s *Source) Verify(ctx context.Context, b lifecycle.Backup, _ lifecycle.Plan) error {
	return s.checkDump(ctx, filepath.Join(b.Staging, dumpFile))
}

func (s *Source) VerifyRestore(ctx context.Context, r lifecycle.Restore) error {
	return s.checkDump(ctx, r.PathFor(filepath.Join(r.Staging, dumpFile)))
}

func (s *Source) PreRestore(ctx context.Context, _ lifecycle.Restore) error {
	return s.ping(ctx)
}

// PostRestore runs in one transaction, so a failure leaves the live database as it was. Objects
// that are not in the dump stay.
func (s *Source) PostRestore(ctx context.Context, r lifecycle.Restore) error {
	return s.load(ctx, r.PathFor(filepath.Join(r.Staging, dumpFile)))
}

func (s *Source) DescribeRestore(lifecycle.Restore) []string {
	shown := expandKeepingUnset
	return []string{fmt.Sprintf("restore database %s on %s:%s as %s: drop and recreate the objects in the dump",
		shown(s.cfg.Database), shown(s.cfg.Host), shown(s.cfg.Port), shown(s.cfg.User))}
}

func (s *Source) ping(ctx context.Context) error {
	return s.run(ctx, "psql", "-X", "-A", "-t", "-c", "SELECT 1")
}

func (s *Source) checkDump(ctx context.Context, path string) error {
	env, err := s.env()
	if err != nil {
		return err
	}
	out, err := lifecycle.RunArgvDroppingEnv(ctx, []string{"pg_restore", "--list", path}, env, s.cfg.Timeout, isPGVar)
	if err != nil {
		return withOutput(fmt.Errorf("postgres: pg_restore --list: %w", err), out)
	}
	for line := range strings.Lines(out) {
		if line = strings.TrimSpace(line); line != "" && !strings.HasPrefix(line, ";") {
			return nil
		}
	}
	return fmt.Errorf("postgres: dump %s lists no entries", path)
}

func (s *Source) run(ctx context.Context, tool string, args ...string) error {
	env, err := s.env()
	if err != nil {
		return err
	}
	out, err := lifecycle.RunArgvDroppingEnv(ctx, append([]string{tool}, args...), env, s.cfg.Timeout, isPGVar)
	if err != nil {
		return withOutput(fmt.Errorf("postgres: %w", err), out)
	}
	return nil
}

// env is the whole libpq configuration of a child; inherited PG* variables are dropped.
func (s *Source) env() (lifecycle.Vars, error) {
	vars := lifecycle.Vars{}
	for _, f := range []struct{ name, field, value string }{
		{"PGHOST", "host", s.cfg.Host},
		{"PGPORT", "port", s.cfg.Port},
		{"PGUSER", "user", s.cfg.User},
		{"PGDATABASE", "database", s.cfg.Database},
	} {
		v := os.ExpandEnv(f.value)
		if v == "" {
			return nil, fmt.Errorf("postgres: %s %q expands to nothing", f.field, f.value)
		}
		vars[f.name] = v
	}
	if s.cfg.SSLMode != "" {
		vars["PGSSLMODE"] = os.ExpandEnv(s.cfg.SSLMode)
	}
	switch {
	case s.cfg.Password != "":
		name := strings.TrimSuffix(strings.TrimPrefix(s.cfg.Password, "${"), "}")
		v, ok := os.LookupEnv(name)
		if !ok {
			return nil, fmt.Errorf("postgres: password: %s is not set", name)
		}
		vars["PGPASSWORD"] = v
	case s.cfg.PasswordFile != "":
		b, err := os.ReadFile(s.cfg.PasswordFile)
		if err != nil {
			return nil, fmt.Errorf("postgres: password_file: %w", err)
		}
		vars["PGPASSWORD"] = strings.TrimRight(string(b), "\r\n")
	}
	return vars, nil
}

func isPGVar(name string) bool { return strings.HasPrefix(name, "PG") }

func expandKeepingUnset(s string) string {
	return os.Expand(s, func(name string) string {
		if v, ok := os.LookupEnv(name); ok {
			return v
		}
		return "${" + name + "}"
	})
}

func withOutput(err error, out string) error {
	if out == "" {
		return err
	}
	return fmt.Errorf("%w\n--- output ---\n%s", err, out)
}
