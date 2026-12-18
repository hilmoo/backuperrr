package command

import (
	"context"
	"errors"
	"fmt"
	"time"

	"backuperrr/agent/internal/lifecycle"
)

type Config struct {
	// Backup must write into $BACKUP_STAGING.
	Backup []string `yaml:"backup"`
	// Verify, VerifyRestore and Restore are optional; the restore commands read $BACKUP_RESTORED.
	Verify        []string      `yaml:"verify"`
	VerifyRestore []string      `yaml:"verify_restore"`
	Restore       []string      `yaml:"restore"`
	Timeout       time.Duration `yaml:"timeout"`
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
	if len(cfg.Backup) == 0 {
		return nil, errors.New("command: backup is required")
	}
	return &Source{Base: lifecycle.Base{}, cfg: cfg}, nil
}

func (s *Source) PreBackup(ctx context.Context, b lifecycle.Backup) (lifecycle.Plan, error) {
	if err := s.run(ctx, "backup", s.cfg.Backup, lifecycle.Vars{"BACKUP_STAGING": b.Staging}); err != nil {
		return lifecycle.Plan{}, err
	}
	return lifecycle.Plan{Paths: []string{b.Staging}, Excludes: nil, Tags: nil}, nil
}

func (s *Source) Verify(ctx context.Context, b lifecycle.Backup, _ lifecycle.Plan) error {
	if len(s.cfg.Verify) == 0 {
		return nil
	}
	return s.run(ctx, "verify", s.cfg.Verify, lifecycle.Vars{"BACKUP_STAGING": b.Staging})
}

func (s *Source) VerifyRestore(ctx context.Context, r lifecycle.Restore) error {
	if len(s.cfg.VerifyRestore) == 0 {
		return nil
	}
	return s.run(ctx, "verify_restore", s.cfg.VerifyRestore, s.restoreVars(r))
}

func (s *Source) PostRestore(ctx context.Context, r lifecycle.Restore) error {
	if len(s.cfg.Restore) == 0 {
		return errors.New("command: no restore command configured; load the restored files by hand")
	}
	return s.run(ctx, "restore", s.cfg.Restore, s.restoreVars(r))
}

func (s *Source) DescribeRestore(r lifecycle.Restore) []string {
	if len(s.cfg.Restore) == 0 {
		return []string{"fail: no restore command configured"}
	}
	vars := s.restoreVars(r)
	return []string{fmt.Sprintf("run %q with BACKUP_RESTORED=%s, BACKUP_ROOT=%s",
		s.cfg.Restore, vars["BACKUP_RESTORED"], vars["BACKUP_ROOT"])}
}

func (s *Source) restoreVars(r lifecycle.Restore) lifecycle.Vars {
	return lifecycle.Vars{"BACKUP_RESTORED": r.PathFor(r.Staging), "BACKUP_ROOT": r.Root}
}

func (s *Source) run(ctx context.Context, what string, argv []string, vars lifecycle.Vars) error {
	out, err := lifecycle.RunArgv(ctx, argv, vars, s.cfg.Timeout)
	if err != nil {
		if out != "" {
			return fmt.Errorf("command %s: %w\n--- output ---\n%s", what, err, out)
		}
		return fmt.Errorf("command %s: %w", what, err)
	}
	return nil
}
