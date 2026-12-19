package main

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/url"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"text/tabwriter"

	"github.com/urfave/cli/v3"

	"backuperrr/agent/internal/agent"
	"backuperrr/agent/internal/config"
	"backuperrr/agent/internal/driver"
	"backuperrr/agent/internal/driver/files"
	"backuperrr/agent/internal/driver/postgres"
	"backuperrr/agent/internal/driver/sqlite"
	"backuperrr/agent/internal/driver/vaultwarden"
	"backuperrr/agent/internal/lifecycle"
	"backuperrr/agent/internal/localconfig"
	"backuperrr/agent/internal/recovery"
	"backuperrr/agent/internal/state"
	"backuperrr/agent/internal/syncer"
	"backuperrr/pkg/seal"
)

// version is set at build time with -ldflags "-X main.version=...".
const columnPadding = 2

var version = "dev"

func main() {
	os.Exit(run())
}

func run() int {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	cmd := &cli.Command{
		Name:  "backup-agent",
		Usage: "Back up local data into this agent's restic repo",
		Commands: []*cli.Command{
			{Name: "run", Usage: "Run the agent daemon: enroll, sync, and back up on schedule", Action: runDaemon},
			{Name: "backup", Usage: "Run one backup now", Action: runBackup},
			{
				Name:  "restore",
				Usage: "Restore a snapshot into the restore directory, or in place with --in-place",
				Flags: []cli.Flag{
					&cli.StringFlag{Name: "snapshot", Value: "latest", Usage: "snapshot ID or latest"},
					&cli.StringSliceFlag{Name: "source", Usage: "only verify and restore these sources"},
					&cli.BoolFlag{Name: "in-place", Usage: "put the restored data back into its live locations"},
					&cli.BoolFlag{Name: "yes", Usage: "do not ask before an in-place restore"},
				},
				Action: runRestore,
			},
			{Name: "snapshots", Usage: "List the repo's snapshots", Action: runSnapshots},
			recoverCommand(),
			{Name: "fingerprint", Usage: "Print this agent's key fingerprint", Action: runFingerprint},
			{
				Name:   "check-config",
				Usage:  "Validate agent.yaml and print what the controller will see",
				Action: runCheckConfig,
			},
		},
	}
	if err := cmd.Run(ctx, os.Args); err != nil {
		fmt.Fprintln(os.Stderr, "error:", err)
		return 1
	}
	return 0
}

func drivers() driver.Registry {
	return driver.Registry{
		"files":       files.New,
		"sqlite":      sqlite.New,
		"postgres":    postgres.New,
		"vaultwarden": vaultwarden.New,
	}
}

func newLogger(level string) *slog.Logger {
	var lvl slog.Level
	if err := lvl.UnmarshalText([]byte(level)); err != nil {
		lvl = slog.LevelInfo
	}
	return slog.New(
		slog.NewTextHandler(os.Stdout, &slog.HandlerOptions{AddSource: false, Level: lvl, ReplaceAttr: nil}),
	)
}

func newRuntime() (*agent.Runtime, error) {
	env, err := config.Load()
	if err != nil {
		return nil, err
	}
	local, err := localconfig.Load(env.ConfigPath, drivers())
	if err != nil {
		return nil, err
	}
	st, err := state.Open(env.StateDir)
	if err != nil {
		return nil, err
	}
	if err = os.MkdirAll(env.StagingDir, 0o700); err != nil {
		return nil, fmt.Errorf("staging: %w", err)
	}
	return &agent.Runtime{Env: env, Local: local, State: st, Logger: newLogger(env.LogLevel), Version: version}, nil
}

func runDaemon(ctx context.Context, _ *cli.Command) error {
	rt, err := newRuntime()
	if err != nil {
		return err
	}
	if rt.Env.ControllerURL == "" || rt.Env.Token == "" {
		return errors.New("AGENT_CONTROLLER_URL and AGENT_TOKEN are required")
	}
	var gateway *url.URL
	if !rt.Env.Manual() {
		if gateway, err = rt.Env.Gateway(); err != nil {
			return err
		}
	}
	unlock, err := rt.State.TryLock("agent.lock")
	if err != nil {
		return fmt.Errorf("another agent uses state dir %s: %w", rt.Env.StateDir, err)
	}
	defer unlock()

	id, created, err := seal.LoadOrCreateHybrid(rt.State.Path("identity.age"))
	if err != nil {
		return err
	}
	hostname, _ := os.Hostname()
	rt.Logger.InfoContext(
		ctx,
		"agent starting",
		"version",
		version,
		"sources",
		len(rt.Local.Sources),
		"key fingerprint",
		seal.Fingerprint(id.Recipient().String()),
		"new key",
		created,
		"manual repo",
		rt.Env.Manual(),
	)

	d := &agent.Daemon{
		Runtime:  rt,
		Syncer:   syncer.New(rt.Env.ControllerURL, rt.Env.Token, version, rt.State),
		Identity: id,
		Hostname: hostname,
		Gateway:  gateway,
	}
	return d.Run(ctx)
}

func runBackup(ctx context.Context, cmd *cli.Command) error {
	rt, repo, err := runtimeWithRepo()
	if err != nil {
		return err
	}
	report, err := rt.Backup(ctx, repo, agent.TriggerManual, "")
	if err != nil {
		return err
	}
	if report.Status != "ok" {
		return fmt.Errorf("backup failed at %s: %s", report.FailedStep, report.Error)
	}
	fmt.Fprintf(cmd.Root().Writer, "snapshot %s (run %s); the report goes out on the daemon's next sync\n",
		report.SnapshotID, report.ID)
	return nil
}

func runRestore(ctx context.Context, cmd *cli.Command) error {
	rt, repo, err := runtimeWithRepo()
	if err != nil {
		return err
	}
	inPlace := cmd.Bool("in-place")
	if inPlace && !cmd.Bool("yes") && !confirm(cmd, fmt.Sprintf(
		"Restore snapshot %s over the live data of %s? Type yes: ", cmd.String("snapshot"), repo.Agent)) {
		return errors.New("aborted")
	}
	req := lifecycle.RestoreRequest{
		RunID: "", SnapshotID: cmd.String("snapshot"), InPlace: inPlace, Sources: cmd.StringSlice("source"),
	}
	report, err := rt.Restore(ctx, repo, req, agent.TriggerManual, "")
	if err != nil {
		return err
	}
	if report.Status != "ok" {
		return fmt.Errorf(
			"restore failed at %s: %s (restored files are in %s)",
			report.FailedStep,
			report.Error,
			report.RestorePath,
		)
	}
	w := cmd.Root().Writer
	fmt.Fprintf(w, "restored %s into %s and verified it", req.SnapshotID, report.RestorePath)
	if inPlace {
		fmt.Fprint(w, "; live data replaced")
	}
	fmt.Fprintln(w)
	return nil
}

func runSnapshots(ctx context.Context, cmd *cli.Command) error {
	rt, repo, err := runtimeWithRepo()
	if err != nil {
		return err
	}
	snaps, err := rt.Restic(repo).Snapshots(ctx)
	if err != nil {
		return err
	}
	w := tabwriter.NewWriter(cmd.Root().Writer, 0, 0, columnPadding, ' ', 0)
	fmt.Fprintln(w, "ID\tTIME\tTAGS")
	for _, s := range snaps {
		fmt.Fprintf(w, "%s\t%s\t%s\n", s.ShortID, s.Time.Format("2006-01-02 15:04:05"), strings.Join(s.Tags, ","))
	}
	return w.Flush()
}

func runFingerprint(_ context.Context, cmd *cli.Command) error {
	env, err := config.Load()
	if err != nil {
		return err
	}
	st, err := state.Open(env.StateDir)
	if err != nil {
		return err
	}
	id, _, err := seal.LoadOrCreateHybrid(st.Path("identity.age"))
	if err != nil {
		return err
	}
	fmt.Fprintln(cmd.Root().Writer, seal.Fingerprint(id.Recipient().String()))
	return nil
}

func runCheckConfig(ctx context.Context, cmd *cli.Command) error {
	rt, err := newRuntime()
	if err != nil {
		return err
	}
	var problems []error
	for _, s := range rt.Local.Sources {
		if err = s.Source.Validate(ctx); err != nil {
			problems = append(problems, fmt.Errorf("%s: %w", s.Name, err))
		}
	}
	reported, hash, err := rt.Local.JSON()
	if err != nil {
		return err
	}
	fmt.Fprintln(cmd.Root().Writer, reported)
	fmt.Fprintln(cmd.Root().Writer, "hash:", hash)
	return errors.Join(problems...)
}

func runtimeWithRepo() (*agent.Runtime, agent.Repo, error) {
	rt, err := newRuntime()
	if err != nil {
		return nil, agent.Repo{}, err
	}
	name, err := rt.State.AgentName()
	if err != nil {
		return nil, agent.Repo{}, err
	}
	repo, err := rt.Repo(name)
	return rt, repo, err
}

func confirm(cmd *cli.Command, prompt string) bool {
	return recovery.Confirm(cmd.Root().Reader, cmd.Root().Writer, prompt)
}
