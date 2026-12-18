package harness

import (
	"context"
	"path"
	"testing"

	tc "github.com/testcontainers/testcontainers-go"
)

// Seed fills a volume: Files (paths relative to the volume root) are copied in, then Script runs
// in the volume root as root. Everything ends up owned by uid 1000.
type Seed struct {
	Files  []File
	Script string
}

func (s *Stack) SeedVolume(t testing.TB, volume string, seed Seed) {
	t.Helper()
	files := make([]File, 0, len(seed.Files))
	for _, f := range seed.Files {
		f.Path = path.Join("/seed", f.Path)
		files = append(files, f)
	}
	script := "set -e; cd /v; if [ -d /seed ]; then cp -a /seed/. /v/; fi\n" + seed.Script +
		"\nchown -R 1000:1000 /v"
	c, code, err := RunToExit(t.Context(), BusyboxImage,
		tc.WithCmd("sh", "-c", script),
		withFiles(files),
		withMounts([]Mount{{Volume: volume, Target: "/v", ReadOnly: false}}),
	)
	t.Cleanup(func() { terminate(t, c) })
	if err != nil {
		t.Fatalf("seed %s: %v", volume, err)
	}
	if code != 0 {
		t.Fatalf("seed %s: exit %d\n%s", volume, code, Logs(t.Context(), c))
	}
}

// VolumeTree copies the whole volume out through a stopped helper container.
func (s *Stack) VolumeTree(ctx context.Context, volume string) (Tree, error) {
	c, _, err := RunToExit(ctx, BusyboxImage,
		tc.WithCmd("true"),
		withMounts([]Mount{{Volume: volume, Target: "/v", ReadOnly: true}}),
	)
	defer func() {
		if c != nil {
			_ = c.Terminate(context.WithoutCancel(ctx))
		}
	}()
	if err != nil {
		return nil, err
	}
	return CopyTree(ctx, c, "/v")
}
