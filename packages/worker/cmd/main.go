package main

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"strings"
	"syscall"
	"text/tabwriter"
	"time"

	"github.com/robfig/cron/v3"
	"github.com/urfave/cli/v3"

	"backuperrr/pkg/restic"
	"backuperrr/pkg/seal"
	"backuperrr/worker/internal/board"
	"backuperrr/worker/internal/config"
	"backuperrr/worker/internal/fleet"
	"backuperrr/worker/internal/htpasswd"
	"backuperrr/worker/internal/jobs"
	"backuperrr/worker/internal/provision"
	"backuperrr/worker/internal/store"
	"backuperrr/worker/internal/syncer"
)

// version is set at build time with -ldflags "-X main.version=...".
var version = "dev"

const (
	columnPadding = 2
	nameArg       = "<name>"
	listCmd       = "list"
)

func main() {
	os.Exit(run())
}

func run() int {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	cmd := &cli.Command{
		Name:   "backup-worker",
		Usage:  "Maintain the backup repos: first-seen retention, prune, check, copy, provisioning",
		Action: runDaemon,
		Commands: []*cli.Command{
			{Name: "run", Usage: "Run the worker daemon (default)", Action: runDaemon},
			{Name: "repo", Usage: "Manage repos", Commands: []*cli.Command{
				{Name: listCmd, Usage: "List provisioned and adopted repos", Action: repoList},
				{
					Name:      "delete",
					Usage:     "Delete a repo and its copy from storage. This is the only deletion outside retention",
					ArgsUsage: nameArg,
					Flags: []cli.Flag{&cli.StringFlag{
						Name: "confirm", Required: true, Usage: "repeat the repo name to confirm",
					}},
					Action: repoDelete,
				},
			}},
			{Name: "hold", Usage: "Manage prune holds", Commands: []*cli.Command{
				{Name: listCmd, Usage: "List repos whose pruning is stopped", Action: holdList},
				{
					Name:      "clear",
					Usage:     "Mark the suspicious snapshots reviewed and let pruning run again",
					ArgsUsage: nameArg,
					Action:    holdClear,
				},
			}},
			{Name: "rekey", Usage: "Approve new agent keys for existing repos", Commands: []*cli.Command{
				{Name: listCmd, Usage: "List new agent keys waiting for approval", Action: rekeyList},
				{
					Name:      "approve",
					Usage:     "Seal the repo's credentials to the pending key, after checking it against the agent's log",
					ArgsUsage: nameArg,
					Flags: []cli.Flag{&cli.StringFlag{
						Name: "fingerprint", Required: true, Usage: "the key fingerprint the agent logs at startup",
					}},
					Action: rekeyApprove,
				},
			}},
			{
				Name:      "adopt",
				Usage:     "Take over a repo made by hand: its current snapshots become the trusted baseline",
				ArgsUsage: nameArg,
				Flags: []cli.Flag{
					&cli.StringFlag{Name: "repository", Required: true, Usage: "restic repository"},
					&cli.StringFlag{Name: "password-file", Required: true, Usage: "a password that opens it"},
				},
				Action: adopt,
			},
			{Name: "provision", Usage: "Provisioning", Commands: []*cli.Command{
				{
					Name:      "retry",
					Usage:     "Run the remaining provisioning steps now",
					ArgsUsage: nameArg,
					Action:    provisionRetry,
				},
			}},
		},
	}
	if err := cmd.Run(ctx, os.Args); err != nil {
		fmt.Fprintln(os.Stderr, "error:", err)
		return 1
	}
	return 0
}

type runtime struct {
	env    config.Env
	cfg    config.Config
	store  *store.Store
	vault  provision.Vault
	restic restic.Runner
	logger *slog.Logger
}

func open(ctx context.Context) (*runtime, error) {
	env, err := config.LoadEnv()
	if err != nil {
		return nil, err
	}
	cfg, err := config.Load(env.ConfigPath)
	if err != nil {
		return nil, err
	}
	st, err := store.Open(ctx, cfg.StateDB)
	if err != nil {
		return nil, err
	}
	rt := &runtime{
		env: env, cfg: cfg, store: st, vault: provision.Vault{Identity: nil, Recipient: ""},
		restic: restic.Runner{Binary: env.ResticBinary, Env: nil, RetryLock: 0},
		logger: slog.New(slog.NewTextHandler(os.Stdout, nil)),
	}
	if cfg.IdentityFile != "" {
		if rt.vault.Identity, rt.vault.Recipient, err = seal.LoadIdentity(cfg.IdentityFile); err != nil {
			_ = st.Close()
			return nil, err
		}
	}
	return rt, nil
}

func (rt *runtime) provisioner() *provision.Provisioner {
	return &provision.Provisioner{
		Config: rt.cfg, Store: rt.store, Vault: rt.vault, Restic: rt.restic,
		Scratch: filepath.Join(rt.env.ScratchDir, "keys"), Now: func() time.Time { return time.Now().UTC() },
	}
}

func runDaemon(ctx context.Context, _ *cli.Command) error {
	rt, err := open(ctx)
	if err != nil {
		return err
	}
	defer rt.store.Close()
	if rt.cfg.GatewayHtpasswd != "" {
		if err = htpasswd.Ensure(rt.cfg.GatewayHtpasswd); err != nil {
			return err
		}
	}
	b, f := board.New(), fleet.New()
	j := &jobs.Jobs{
		Config: rt.cfg, Restic: rt.restic, Store: rt.store, Vault: rt.vault, Board: b, Fleet: f, Logger: rt.logger,
		Scratch: rt.env.ScratchDir, Now: func() time.Time { return time.Now().UTC() },
		LoginSettle: jobs.GatewayLoginSettle,
	}
	c := cron.New()
	for _, s := range []struct {
		name, spec string
		job        func(context.Context)
	}{
		{"freshness", rt.cfg.Schedule.Freshness, j.Freshness},
		{"copy", rt.cfg.Schedule.Copy, j.Copy},
		{"prune", rt.cfg.Schedule.Prune, j.Prune},
		{"check", rt.cfg.Schedule.Check, j.Check},
		{"drill", rt.cfg.Schedule.Drill, j.Drill},
	} {
		if s.spec == "" {
			continue
		}
		if _, err = c.AddFunc(s.spec, func() { s.job(ctx) }); err != nil {
			return fmt.Errorf("schedule %s %q: %w", s.name, s.spec, err)
		}
	}
	if provErr := rt.cfg.CanProvision(); provErr != nil {
		rt.logger.WarnContext(ctx, "provisioning is off", "reason", provErr)
	}

	rt.logger.InfoContext(ctx, "worker starting", "version", version, "static repos", len(rt.cfg.Repos))
	done := make(chan struct{})
	if rt.env.ControllerURL != "" {
		s := &syncer.Syncer{
			Client: syncer.NewClient(rt.env.ControllerURL, rt.env.Token), Store: rt.store,
			Provisioner: rt.provisioner(), Board: b, Fleet: f, Logger: rt.logger, Version: version,
			Now: func() time.Time { return time.Now().UTC() },
		}
		go func() {
			defer close(done)
			s.Run(ctx, rt.env.SyncInterval)
		}()
	} else {
		close(done)
		rt.logger.WarnContext(ctx, "WORKER_CONTROLLER_URL is empty: no provisioning, no reports")
	}
	j.Freshness(ctx)
	c.Start()
	<-ctx.Done()
	<-c.Stop().Done()
	<-done
	return nil
}

func repoList(ctx context.Context, cmd *cli.Command) error {
	rt, err := open(ctx)
	if err != nil {
		return err
	}
	defer rt.store.Close()
	repos, err := rt.store.Repos(ctx)
	if err != nil {
		return err
	}
	w := tabwriter.NewWriter(cmd.Root().Writer, 0, 0, columnPadding, ' ', 0)
	fmt.Fprintln(w, "NAME\tSTEP\tVERSION\tREPOSITORY\tCOPY")
	for _, r := range repos {
		fmt.Fprintf(w, "%s\t%s\t%d\t%s\t%s\n", r.Name, r.Step, r.CredentialsVersion, r.Repository, r.CopyRepository)
	}
	for _, r := range rt.cfg.Repos {
		fmt.Fprintf(w, "%s\tstatic\t-\t%s\t%s\n", r.Name, r.Repository, copyRepository(r))
	}
	return w.Flush()
}

func copyRepository(r config.Repo) string {
	if r.Copy == nil {
		return ""
	}
	return r.Copy.Repository
}

func holdList(ctx context.Context, cmd *cli.Command) error {
	rt, err := open(ctx)
	if err != nil {
		return err
	}
	defer rt.store.Close()
	holds, err := rt.store.Holds(ctx)
	if err != nil {
		return err
	}
	w := tabwriter.NewWriter(cmd.Root().Writer, 0, 0, columnPadding, ' ', 0)
	fmt.Fprintln(w, "REPO\tSINCE\tREASON")
	for _, h := range holds {
		fmt.Fprintf(w, "%s\t%s\t%s\n", h.Repo, h.Since.Format(time.RFC3339), h.Reason)
	}
	return w.Flush()
}

func holdClear(ctx context.Context, cmd *cli.Command) error {
	name := cmd.Args().First()
	if name == "" {
		return errors.New("usage: backup-worker hold clear <name>")
	}
	rt, err := open(ctx)
	if err != nil {
		return err
	}
	defer rt.store.Close()
	reviewed, err := rt.store.ClearHold(ctx, name)
	if err != nil {
		return err
	}
	fmt.Fprintf(cmd.Root().Writer, "hold on %s cleared; %d snapshot(s) marked reviewed\n", name, reviewed)
	return nil
}

func rekeyList(ctx context.Context, cmd *cli.Command) error {
	rt, err := open(ctx)
	if err != nil {
		return err
	}
	defer rt.store.Close()
	rekeys, err := rt.store.PendingRekeys(ctx)
	if err != nil {
		return err
	}
	w := tabwriter.NewWriter(cmd.Root().Writer, 0, 0, columnPadding, ' ', 0)
	fmt.Fprintln(w, "NAME\tFINGERPRINT\tREQUESTED\tAPPROVED")
	for _, r := range rekeys {
		fmt.Fprintf(w, "%s\t%s\t%s\t%t\n",
			r.Repo, seal.Fingerprint(r.PublicKey), r.RequestedAt.Format(time.RFC3339), r.Approved)
	}
	return w.Flush()
}

func rekeyApprove(ctx context.Context, cmd *cli.Command) error {
	name := cmd.Args().First()
	if name == "" {
		return errors.New("usage: backup-worker rekey approve <name> --fingerprint <fingerprint>")
	}
	rt, err := open(ctx)
	if err != nil {
		return err
	}
	defer rt.store.Close()
	pending, ok, err := rt.store.PendingRekey(ctx, name)
	if err != nil {
		return err
	}
	if !ok {
		return fmt.Errorf("no new key is waiting for approval for %s", name)
	}
	if seal.Fingerprint(pending.PublicKey) != cmd.String("fingerprint") {
		return errors.New("fingerprint does not match the pending key")
	}
	if err = rt.store.ApproveRekey(ctx, name, pending.PublicKey); err != nil {
		return err
	}
	err = rt.provisioner().Provision(ctx, provision.Request{
		AgentID: pending.AgentID, Name: pending.Repo, PublicKey: pending.PublicKey,
		CredentialsVersion: pending.CredentialsVersion,
	})
	if err != nil {
		return err
	}
	fmt.Fprintf(cmd.Root().Writer, "%s re-keyed; the worker reports it on its next sync\n", name)
	return nil
}

func adopt(ctx context.Context, cmd *cli.Command) error {
	name := cmd.Args().First()
	if name == "" {
		return errors.New("usage: backup-worker adopt <name> --repository <repo> --password-file <file>")
	}
	rt, err := open(ctx)
	if err != nil {
		return err
	}
	defer rt.store.Close()
	if rt.vault.Recipient == "" {
		return errors.New("identity_file is required to store the repo password")
	}
	pw, err := os.ReadFile(cmd.String("password-file"))
	if err != nil {
		return err
	}
	repository := cmd.String("repository")
	r := rt.restic
	r.Env = []string{"RESTIC_REPOSITORY=" + repository, "RESTIC_PASSWORD=" + strings.TrimSpace(string(pw))}
	listed, err := r.Snapshots(ctx)
	if err != nil {
		return fmt.Errorf("open %s: %w", repository, err)
	}
	sealedPw, err := rt.vault.Seal(strings.TrimSpace(string(pw)))
	if err != nil {
		return err
	}
	err = rt.store.SaveRepo(ctx, store.Repo{
		Name: name, AgentID: "", Repository: repository, CopyRepository: "", Password: sealedPw, CopyPassword: "",
		AgentPassword: "", RecoveryPassword: "", GatewayPassword: "", PublicKey: "", CredentialsVersion: 0,
		Step: store.StepAdopted, SealedCredentials: "", SealedRecovery: "", CreatedAt: time.Now().UTC(),
	})
	if err != nil {
		return err
	}
	if _, err = rt.store.Observe(ctx, name, listed, time.Now().UTC(), rt.cfg.MaxSnapshotSkew, true); err != nil {
		return err
	}
	fmt.Fprintf(cmd.Root().Writer, "adopted %s with %d snapshot(s) as the trusted baseline\n", name, len(listed))
	return nil
}

func provisionRetry(ctx context.Context, cmd *cli.Command) error {
	name := cmd.Args().First()
	rt, err := open(ctx)
	if err != nil {
		return err
	}
	defer rt.store.Close()
	r, err := rt.store.Repo(ctx, name)
	if err != nil {
		return err
	}
	err = rt.provisioner().Provision(ctx, provision.Request{
		AgentID: r.AgentID, Name: r.Name, PublicKey: r.PublicKey, CredentialsVersion: r.CredentialsVersion,
	})
	if err != nil {
		return err
	}
	fmt.Fprintf(cmd.Root().Writer, "%s is sealed; the worker reports it on its next sync\n", name)
	return nil
}

func repoDelete(ctx context.Context, cmd *cli.Command) error {
	name := cmd.Args().First()
	if name == "" || cmd.String("confirm") != name {
		return errors.New("usage: backup-worker repo delete <name> --confirm <name>")
	}
	rt, err := open(ctx)
	if err != nil {
		return err
	}
	defer rt.store.Close()
	r, err := rt.store.Repo(ctx, name)
	if err != nil {
		return err
	}
	for _, repo := range []string{r.Repository, r.CopyRepository} {
		if repo == "" {
			continue
		}
		if err = purge(ctx, repo); err != nil {
			return fmt.Errorf("delete %s: %w", repo, err)
		}
		fmt.Fprintln(cmd.Root().Writer, "deleted", repo)
	}
	if rt.cfg.GatewayHtpasswd != "" && r.GatewayPassword != "" {
		if err = htpasswd.Remove(rt.cfg.GatewayHtpasswd, name); err != nil {
			return err
		}
	}
	return rt.store.DeleteRepo(ctx, name)
}

func purge(ctx context.Context, repository string) error {
	if remote, ok := strings.CutPrefix(repository, "rclone:"); ok {
		out, err := exec.CommandContext(ctx, "rclone", "purge", remote).CombinedOutput()
		if err != nil {
			return fmt.Errorf("rclone purge: %w: %s", err, out)
		}
		return nil
	}
	if filepath.IsAbs(repository) {
		return os.RemoveAll(repository)
	}
	return errors.New("only rclone: and local repositories can be deleted here; delete it with your storage tool")
}
