package main

import (
	"context"
	"fmt"
	"os"
	"time"

	controllerv1 "proto/services/controller/v1"
	"proto/services/controller/v1/controllerv1connect"

	"connectrpc.com/connect/v2"
	"connectrpc.com/connect/v2/connecthttp"
	"github.com/urfave/cli/v3"

	"backuperrr/backupctl/internal/appadd"
	"backuperrr/pkg/httpx"
	"backuperrr/pkg/restic"
	"backuperrr/pkg/token"
)

const defaultMaxAge = 3 * time.Hour

func main() {
	cmd := &cli.Command{
		Name:  "backupctl",
		Usage: "Operator tool for the backup system",
		Flags: []cli.Flag{
			&cli.StringFlag{Name: "controller-url", Sources: cli.EnvVars("BACKUPCTL_CONTROLLER_URL"),
				Value: "http://localhost:8080/api", Usage: "controller API base URL"},
			&cli.StringFlag{Name: "admin-token", Sources: cli.EnvVars("ADMIN_TOKEN"), Usage: "controller ADMIN_TOKEN"},
		},
		Commands: []*cli.Command{{
			Name:  "app",
			Usage: "Manage apps",
			Commands: []*cli.Command{{
				Name:      "add",
				Usage:     "Create secrets, repo and controller entry for a new app",
				ArgsUsage: "<name>",
				Flags: []cli.Flag{
					&cli.StringFlag{Name: "schedule", Value: "15 * * * *", Usage: "cron schedule"},
					&cli.DurationFlag{Name: "max-age", Value: defaultMaxAge, Usage: "alert when no run is newer"},
					&cli.StringFlag{Name: "out", Value: "./secrets", Usage: "where to write the secret files"},
					&cli.StringFlag{Name: "repo", Usage: "restic repository to initialise; skipped when empty"},
					&cli.StringFlag{
						Name:  "gateway-url",
						Value: "https://backup.example.com/restic",
						Usage: "gateway URL for agents",
					},
					&cli.StringFlag{Name: "agent-controller-url", Value: "https://backup.example.com/api",
						Usage: "controller URL as the agent reaches it"},
				},
				Action: appAdd,
			}},
		}},
	}
	if err := cmd.Run(context.Background(), os.Args); err != nil {
		fmt.Fprintln(os.Stderr, "error:", err)
		os.Exit(1)
	}
}

func appAdd(ctx context.Context, cmd *cli.Command) error {
	name := cmd.Args().First()
	if name == "" {
		return fmt.Errorf("usage: backupctl app add <name>")
	}
	opts := appadd.Options{
		Name:          name,
		Schedule:      cmd.String("schedule"),
		MaxAge:        cmd.Duration("max-age"),
		OutDir:        cmd.String("out"),
		Repository:    cmd.String("repo"),
		GatewayURL:    cmd.String("gateway-url"),
		ControllerURL: cmd.String("agent-controller-url"),
		Restic:        restic.Runner{Binary: "", Env: nil, RetryLock: 0},
	}

	secrets, err := appadd.Generate()
	if err != nil {
		return err
	}
	dir, err := appadd.WriteFiles(opts, secrets)
	if err != nil {
		return err
	}
	fmt.Fprintln(cmd.Root().Writer, "wrote secrets to", dir)

	if opts.Repository != "" {
		if err = appadd.InitRepo(ctx, opts, secrets, dir); err != nil {
			return fmt.Errorf("init repo: %w", err)
		}
		fmt.Fprintln(cmd.Root().Writer, "initialised", opts.Repository, "with recovery, agent and worker keys")
	}

	transport := connecthttp.NewTransport(
		httpx.NewBearerClient(cmd.String("admin-token")),
		cmd.String("controller-url"),
	)
	client := controllerv1connect.NewAppServiceClient(connect.NewClient(transport))
	maxAge := int32(opts.MaxAge / time.Second) //nolint:gosec // CLI input, far below 2^31 seconds
	res, err := client.AppCreate(ctx, &controllerv1.AppCreateRequest{
		Name:          name,
		TokenHash:     token.Hash(secrets.ControllerToken),
		Schedule:      opts.Schedule,
		MaxAgeSeconds: &maxAge,
	})
	if err != nil {
		return fmt.Errorf("register with controller: %w", err)
	}
	fmt.Fprintln(cmd.Root().Writer, "registered app", res.GetData().GetName(), "id", res.GetData().GetId())
	fmt.Fprintln(
		cmd.Root().Writer,
		"next: append htpasswd.line to the gateway htpasswd, add the repo to the worker config,",
	)
	fmt.Fprintln(cmd.Root().Writer, "      apply agent-secret.yaml, and store recovery.password in the recovery kit")
	return nil
}
