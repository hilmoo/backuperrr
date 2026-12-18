package harness

import (
	"archive/tar"
	"bufio"
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"path"
	"strings"
	"testing"

	"github.com/moby/moby/api/types/container"
	"github.com/moby/moby/client"
	tc "github.com/testcontainers/testcontainers-go"
	tcexec "github.com/testcontainers/testcontainers-go/exec"
	"github.com/testcontainers/testcontainers-go/wait"
)

const (
	// readableByAppUser lets uid 1000 read files that File copies in as root.
	readableByAppUser = 0o644
	logTailLines      = 50
	logLineMaxSize    = 1 << 20
	logLineInitial    = 64 << 10
)

type Entry struct {
	Mode    fs.FileMode
	Link    string
	Content string
}

// Tree maps paths relative to the copied root ("." is the root itself) to their entries.
type Tree map[string]Entry

// CopyTree copies dir out of c, which may be stopped.
func CopyTree(ctx context.Context, c *tc.DockerContainer, dir string) (Tree, error) {
	docker, err := tc.NewDockerClientWithOpts(ctx)
	if err != nil {
		return nil, err
	}
	defer docker.Close()
	res, copyErr := docker.CopyFromContainer(ctx, c.GetContainerID(), client.CopyFromContainerOptions{SourcePath: dir})
	if copyErr != nil {
		return nil, fmt.Errorf("copy %s: %w", dir, copyErr)
	}
	defer res.Content.Close()

	tree := Tree{}
	tr := tar.NewReader(res.Content)
	for {
		hdr, nextErr := tr.Next()
		if errors.Is(nextErr, io.EOF) {
			return tree, nil
		}
		if nextErr != nil {
			return nil, nextErr
		}
		rel := "."
		if _, rest, ok := strings.Cut(strings.TrimSuffix(hdr.Name, "/"), "/"); ok {
			rel = path.Clean(rest)
		}
		e := Entry{Mode: hdr.FileInfo().Mode(), Link: hdr.Linkname, Content: ""}
		if hdr.Typeflag == tar.TypeReg {
			b, readErr := io.ReadAll(tr)
			if readErr != nil {
				return nil, readErr
			}
			e.Content = string(b)
		}
		tree[rel] = e
	}
}

// ReadFile copies one file out of c, which may be stopped.
func ReadFile(ctx context.Context, c *tc.DockerContainer, file string) ([]byte, error) {
	r, err := c.CopyFileFromContainer(ctx, file)
	if err != nil {
		return nil, fmt.Errorf("copy %s: %w", file, err)
	}
	defer r.Close()
	return io.ReadAll(r)
}

// Exec runs cmd in c as user and returns its exit code and combined output.
func Exec(ctx context.Context, c *tc.DockerContainer, user string, env []string, cmd ...string) (int, string, error) {
	opts := []tcexec.ProcessOption{tcexec.Multiplexed(), tcexec.WithUser(user)}
	if len(env) > 0 {
		opts = append(opts, tcexec.WithEnv(env))
	}
	code, r, err := c.Exec(ctx, cmd, opts...)
	if err != nil {
		return code, "", fmt.Errorf("exec %q: %w", cmd, err)
	}
	out, err := io.ReadAll(r)
	return code, string(out), err
}

func Logs(ctx context.Context, c *tc.DockerContainer) string {
	r, err := c.Logs(ctx)
	if err != nil {
		return fmt.Sprintf("(logs: %v)", err)
	}
	defer r.Close()
	b, _ := io.ReadAll(r)
	return string(b)
}

func tail(s string, n int) string {
	var lines []string
	sc := bufio.NewScanner(strings.NewReader(s))
	sc.Buffer(make([]byte, 0, logLineInitial), logLineMaxSize)
	for sc.Scan() {
		lines = append(lines, sc.Text())
	}
	return strings.Join(lines[max(len(lines)-n, 0):], "\n")
}

// RunToExit starts a container, waits until it exits and returns its exit code. The caller
// terminates the container.
func RunToExit(ctx context.Context, img string, opts ...tc.ContainerCustomizer) (*tc.DockerContainer, int, error) {
	opts = append(opts, tc.WithWaitStrategy(wait.ForExit().WithExitTimeout(RunTimeout)))
	c, err := tc.Run(ctx, img, opts...)
	if err != nil {
		return c, -1, err
	}
	st, err := c.State(ctx)
	if err != nil {
		return c, -1, err
	}
	return c, st.ExitCode, nil
}

// File is copied into a container before it starts, owned by root with Mode.
type File struct {
	Path    string
	Content []byte
	Mode    int64
}

func withFiles(files []File) tc.CustomizeRequestOption {
	cf := make([]tc.ContainerFile, 0, len(files))
	for _, f := range files {
		cf = append(cf, tc.ContainerFile{
			HostFilePath: "", Reader: bytes.NewReader(f.Content), ContainerFilePath: f.Path, FileMode: f.Mode,
		})
	}
	return tc.WithFiles(cf...)
}

type Mount struct {
	Volume   string
	Target   string
	ReadOnly bool
}

func withMounts(mounts []Mount) tc.CustomizeRequestOption {
	cm := make([]tc.ContainerMount, 0, len(mounts))
	for _, m := range mounts {
		cm = append(cm, tc.ContainerMount{
			Source:   tc.GenericVolumeMountSource{Name: m.Volume},
			Target:   tc.ContainerMountTarget(m.Target),
			ReadOnly: m.ReadOnly,
		})
	}
	return tc.WithMounts(cm...)
}

func withUser(user string) tc.CustomizeRequestOption {
	return tc.WithConfigModifier(func(c *container.Config) { c.User = user })
}

func terminate(t testing.TB, c *tc.DockerContainer) {
	t.Helper()
	if c == nil || Keep() {
		return
	}
	if err := c.Terminate(context.WithoutCancel(t.Context())); err != nil {
		t.Logf("terminate: %v", err)
	}
}

func containerName(ctx context.Context, c *tc.DockerContainer) string {
	info, err := c.Inspect(ctx)
	if err != nil {
		return c.GetContainerID()
	}
	return strings.TrimPrefix(info.Name, "/")
}
