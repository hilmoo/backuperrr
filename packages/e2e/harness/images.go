package harness

import (
	"context"
	"errors"
	"fmt"
	"os"

	tc "github.com/testcontainers/testcontainers-go"
)

const (
	RcloneImage      = "rclone/rclone:1.75.0"
	BusyboxImage     = "busybox:1.37"
	PostgresOldest   = "postgres:15-alpine"
	PostgresNewest   = "postgres:19-alpine"
	VaultwardenImage = "vaultwarden/server:1.37.5"
)

const defaultImageTag = "e2e"

func Image(name string) string {
	tag := os.Getenv("E2E_IMAGE_TAG")
	if tag == "" {
		tag = defaultImageTag
	}
	return "backuperrr-" + name + ":" + tag
}

func ControllerImage() string    { return Image("controller") }
func WorkerImage() string        { return Image("worker") }
func AgentImage() string         { return Image("agent") }
func AgentPostgresImage() string { return Image("agent-postgres") }
func SQLiteWriterImage() string  { return Image("sqlite-writer") }

func VaultwardenClientImage() string { return Image("vaultwarden-client") }

func checkImages(ctx context.Context, docker *tc.DockerClient) error {
	var missing []error
	for _, img := range []string{
		ControllerImage(), WorkerImage(), AgentImage(), AgentPostgresImage(), SQLiteWriterImage(), VaultwardenClientImage(),
	} {
		if _, err := docker.ImageInspect(ctx, img); err != nil {
			missing = append(missing, fmt.Errorf("%s: %w", img, err))
		}
	}
	if len(missing) > 0 {
		return fmt.Errorf("images missing, run task e2e:images: %w", errors.Join(missing...))
	}
	return nil
}
