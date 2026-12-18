package harness

import (
	"context"
	"testing"

	tc "github.com/testcontainers/testcontainers-go"
	"github.com/testcontainers/testcontainers-go/network"
	"github.com/testcontainers/testcontainers-go/wait"
)

// ContainerSpec is a helper container on the stack network. Empty fields keep the image's
// defaults.
type ContainerSpec struct {
	Image        string
	Entrypoint   []string
	Cmd          []string
	Env          map[string]string
	Mounts       []Mount
	User         string
	Aliases      []string
	ExposedPorts []string
	WaitFor      wait.Strategy
}

func (s *Stack) options(spec ContainerSpec) []tc.ContainerCustomizer {
	opts := []tc.ContainerCustomizer{
		network.WithNetwork(spec.Aliases, s.Network),
		tc.WithEnv(spec.Env),
		withMounts(spec.Mounts),
	}
	if spec.Entrypoint != nil {
		opts = append(opts, tc.WithEntrypoint(spec.Entrypoint...))
	}
	if spec.Cmd != nil {
		opts = append(opts, tc.WithCmd(spec.Cmd...))
	}
	if spec.User != "" {
		opts = append(opts, withUser(spec.User))
	}
	if spec.ExposedPorts != nil {
		opts = append(opts, tc.WithExposedPorts(spec.ExposedPorts...))
	}
	if spec.WaitFor != nil {
		opts = append(opts, tc.WithWaitStrategy(spec.WaitFor))
	}
	return opts
}

// Start runs a helper container until the test ends.
func (s *Stack) Start(t testing.TB, spec ContainerSpec) *tc.DockerContainer {
	t.Helper()
	c, err := tc.Run(t.Context(), spec.Image, s.options(spec)...)
	t.Cleanup(func() {
		if t.Failed() && c != nil {
			logs := Logs(context.WithoutCancel(t.Context()), c)
			t.Logf("--- %s (last %d lines)\n%s", spec.Image, logTailLines, tail(logs, logTailLines))
		}
		terminate(t, c)
	})
	if err != nil {
		t.Fatalf("start %s: %v", spec.Image, err)
	}
	return c
}

// Script runs a shell script in a helper container and fails the test unless it exits 0.
func (s *Stack) Script(t testing.TB, spec ContainerSpec, script string) string {
	t.Helper()
	spec.Entrypoint = []string{"sh", "-c", script}
	spec.Cmd = []string{}
	c, code, err := RunToExit(t.Context(), spec.Image, s.options(spec)...)
	t.Cleanup(func() { terminate(t, c) })
	if err != nil {
		t.Fatalf("script in %s: %v", spec.Image, err)
	}
	out := Logs(t.Context(), c)
	if code != 0 {
		t.Fatalf("script in %s exited %d:\n%s\n%s", spec.Image, code, script, out)
	}
	return out
}
