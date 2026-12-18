package main

import (
	"context"
	"errors"
	"fmt"
	"os"
	"strings"
	"time"

	controllerv1 "proto/services/controller/v1"
	"proto/services/controller/v1/controllerv1connect"

	"connectrpc.com/connect/v2"
	"connectrpc.com/connect/v2/connecthttp"
	"github.com/urfave/cli/v3"

	"backuperrr/pkg/httpx"
	"backuperrr/pkg/seal"
)

const defaultMaxAge = 3 * time.Hour

func main() {
	os.Exit(run())
}

func run() int {
	cmd := &cli.Command{
		Name:  "backupctl",
		Usage: "Operator tool for the backup system, run on your own machine",
		Flags: []cli.Flag{
			&cli.StringFlag{Name: "controller-url", Sources: cli.EnvVars("BACKUPCTL_CONTROLLER_URL"),
				Value: "http://localhost:8080/api", Usage: "controller API base URL"},
			&cli.StringFlag{Name: "admin-token", Sources: cli.EnvVars("ADMIN_TOKEN"), Usage: "controller ADMIN_TOKEN"},
		},
		Commands: []*cli.Command{
			{Name: "agent", Usage: "Manage agents", Commands: []*cli.Command{{
				Name:      "create",
				Usage:     "Create an agent and print its token once (the same as the UI wizard)",
				ArgsUsage: "<name>",
				Flags: []cli.Flag{
					&cli.StringFlag{Name: "schedule", Value: "15 * * * *", Usage: "cron schedule"},
					&cli.DurationFlag{Name: "max-age", Value: defaultMaxAge, Usage: "alert when no backup is newer"},
					&cli.BoolFlag{Name: "token-only", Usage: "print only the token, for scripts"},
				},
				Action: agentCreate,
			}}},
			{
				Name:  "keygen",
				Usage: "Create an age key pair (post-quantum hybrid) for the operator or the worker",
				Flags: []cli.Flag{
					&cli.StringFlag{Name: "out", Required: true, Usage: "private key file to create (mode 0600)"},
					&cli.StringFlag{Name: "pub", Usage: "also write the public key to this file"},
				},
				Action: keygen,
			},
			{Name: "recovery", Usage: "Recovery kits", Commands: []*cli.Command{{
				Name:      "open",
				Usage:     "Decrypt a recovery kit with your operator key and print plain restic commands",
				ArgsUsage: "<kit.age>",
				Flags: []cli.Flag{&cli.StringFlag{
					Name: "identity", Sources: cli.EnvVars("BACKUPCTL_IDENTITY"), Required: true,
					Usage: "your operator age identity file",
				}},
				Action: recoveryOpen,
			}}},
		},
	}
	if err := cmd.Run(context.Background(), os.Args); err != nil {
		fmt.Fprintln(os.Stderr, "error:", err)
		return 1
	}
	return 0
}

func agentCreate(ctx context.Context, cmd *cli.Command) error {
	name := cmd.Args().First()
	if name == "" {
		return errors.New("usage: backupctl agent create <name>")
	}
	transport := connecthttp.NewTransport(
		httpx.NewBearerClient(cmd.String("admin-token")),
		cmd.String("controller-url"),
	)
	client := controllerv1connect.NewAgentServiceClient(connect.NewClient(transport))
	maxAge := int32(cmd.Duration("max-age") / time.Second) //nolint:gosec // CLI input, far below 2^31 seconds
	res, err := client.AgentCreate(ctx, &controllerv1.AgentCreateRequest{
		Name:          name,
		Schedule:      cmd.String("schedule"),
		MaxAgeSeconds: &maxAge,
	})
	if err != nil {
		return fmt.Errorf("create agent: %w", err)
	}
	w := cmd.Root().Writer
	token := res.GetData().GetToken()
	if cmd.Bool("token-only") {
		fmt.Fprintln(w, token)
		return nil
	}
	fmt.Fprintf(w, "created agent %s (%s)\n\n", res.GetData().GetAgent().GetName(), res.GetData().GetAgent().GetId())
	fmt.Fprintln(w, "Start it with these variables; the token is not shown again:")
	fmt.Fprintf(w, "  AGENT_CONTROLLER_URL=%s\n  AGENT_TOKEN=%s\n", cmd.String("controller-url"), token)
	return nil
}

func recoveryOpen(_ context.Context, cmd *cli.Command) error {
	path := cmd.Args().First()
	if path == "" {
		return errors.New("usage: backupctl recovery open <kit.age> --identity <operator.key>")
	}
	ids, err := seal.LoadIdentities(cmd.String("identity"))
	if err != nil {
		return err
	}
	armored, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	var kit seal.RecoveryKit
	if err = seal.Open(string(armored), &kit, ids...); err != nil {
		return err
	}
	w := cmd.Root().Writer
	fmt.Fprintf(w, "Recovery kit for %s (credentials version %d)\n\n", kit.Agent, kit.CredentialsVersion)
	fmt.Fprintln(w, "These commands need only restic and, for rclone: repos, an rclone remote with read access.")
	fmt.Fprintln(w, "The password opens the repos directly; keep it as safe as the kit.")
	fmt.Fprintln(w)
	fmt.Fprintf(w, "  export RESTIC_PASSWORD=%s\n", shellQuote(kit.RecoveryPassword))
	if kit.GatewayRepository != "" {
		fmt.Fprintln(w, "\n  # Gateway: the URL holds the agent's append-only login; restoring only needs to read.")
		fmt.Fprintf(w, "  export RESTIC_REPOSITORY=%s\n", shellQuote(kit.GatewayRepository))
		fmt.Fprintln(w, "  restic snapshots")
		fmt.Fprintln(w, "  restic restore latest --target ./restore")
	}
	for _, repo := range []string{kit.Repository, kit.CopyRepository} {
		if repo == "" {
			continue
		}
		fmt.Fprintf(w, "\n  export RESTIC_REPOSITORY=%s\n", shellQuote(repo))
		fmt.Fprintln(w, "  restic snapshots")
		fmt.Fprintln(w, "  restic restore latest --target ./restore")
	}
	return nil
}

func shellQuote(s string) string {
	return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'"
}

func keygen(_ context.Context, cmd *cli.Command) error {
	out := cmd.String("out")
	if _, err := os.Stat(out); err == nil {
		return fmt.Errorf("%s exists; refusing to overwrite a key", out)
	}
	id, _, err := seal.LoadOrCreateHybrid(out)
	if err != nil {
		return err
	}
	pub := id.Recipient().String()
	if p := cmd.String("pub"); p != "" {
		if err = os.WriteFile(p, []byte(pub+"\n"), 0o644); err != nil { //nolint:gosec // a public key
			return err
		}
	}
	fmt.Fprintln(cmd.Root().Writer, pub)
	return nil
}
