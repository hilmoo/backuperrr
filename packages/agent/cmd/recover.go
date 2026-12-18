package main

import (
	"context"

	"github.com/urfave/cli/v3"

	"backuperrr/agent/internal/recovery"
)

func recoverCommand() *cli.Command {
	return &cli.Command{
		Name: "recover",
		Usage: "Restore a snapshot in place on a clean machine from the recovery kit and the operator key, " +
			"without agent state or the controller",
		Flags: []cli.Flag{
			&cli.StringFlag{Name: "kit", Required: true, Usage: "the agent's recovery kit (<agent>-recovery.age)"},
			&cli.StringFlag{
				Name: "identity", Required: true, Usage: "operator age identity file",
				Sources: cli.EnvVars("RECOVER_IDENTITY"),
			},
			&cli.StringFlag{
				Name:  "snapshot",
				Value: recovery.Latest,
				Usage: "snapshot ID as the UI shows it, or latest",
			},
			&cli.StringFlag{
				Name: "repo", Usage: "gateway, storage or copy", Value: string(recovery.RepoGateway),
			},
			&cli.StringSliceFlag{Name: "source", Usage: "only restore these sources (repeatable)"},
			&cli.StringFlag{Name: "root", Usage: "prefix every live path with this directory"},
			&cli.StringFlag{Name: "config", Usage: "YAML file whose sources and hooks replace the manifest's"},
			&cli.StringFlag{
				Name: "staging-dir", Value: "/staging", Usage: "staging dir of snapshots made without a manifest",
			},
			&cli.StringFlag{Name: "work-dir", Value: "/restore", Usage: "where restic restores before the swap"},
			&cli.BoolFlag{Name: "list", Usage: "list the agent's snapshots and exit"},
			&cli.BoolFlag{Name: "yes", Usage: "do not ask before restoring"},
		},
		Action: runRecover,
	}
}

func runRecover(ctx context.Context, cmd *cli.Command) error {
	return recovery.Run(ctx, recovery.Options{
		KitPath:      cmd.String("kit"),
		IdentityPath: cmd.String("identity"),
		Snapshot:     cmd.String("snapshot"),
		Repo:         recovery.RepoKind(cmd.String("repo")),
		Sources:      cmd.StringSlice("source"),
		Root:         cmd.String("root"),
		ConfigPath:   cmd.String("config"),
		StagingDir:   cmd.String("staging-dir"),
		WorkDir:      cmd.String("work-dir"),
		List:         cmd.Bool("list"),
		Yes:          cmd.Bool("yes"),
		Drivers:      drivers(),
		NewRestic:    recovery.DefaultRestic,
	}, cmd.Root().Reader, cmd.Root().Writer)
}
