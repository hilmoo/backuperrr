package lifecycle

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"time"
)

const DefaultTimeout = 5 * time.Minute

const outputTail = 4 << 10

type Vars map[string]string

// Expand looks names up in vars first, then in the process environment.
func (v Vars) Expand(s string) string {
	return os.Expand(s, func(name string) string {
		if val, ok := v[name]; ok {
			return val
		}
		return os.Getenv(name)
	})
}

// RunArgv runs without a shell and returns at most the last 4 KiB of combined output.
func RunArgv(ctx context.Context, argv []string, vars Vars, timeout time.Duration) (string, error) {
	if len(argv) == 0 {
		return "", errors.New("empty command")
	}
	if timeout <= 0 {
		timeout = DefaultTimeout
	}
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()

	args := make([]string, len(argv))
	for i, a := range argv {
		args[i] = vars.Expand(a)
	}
	cmd := exec.CommandContext(ctx, args[0], args[1:]...) //nolint:gosec // argv comes from the host's own agent.yaml
	env := os.Environ()
	for k, val := range vars {
		env = append(env, k+"="+val)
	}
	cmd.Env = env
	var out bytes.Buffer
	cmd.Stdout = &out
	cmd.Stderr = &out
	err := cmd.Run()
	tail := out.String()
	if len(tail) > outputTail {
		tail = tail[len(tail)-outputTail:]
	}
	if errors.Is(ctx.Err(), context.DeadlineExceeded) {
		return tail, fmt.Errorf("%s: timed out after %s", args[0], timeout)
	}
	if err != nil {
		return tail, fmt.Errorf("%s: %w", args[0], err)
	}
	return tail, nil
}

type Hook struct {
	Run     []string
	Timeout time.Duration
}

func RunHooks(ctx context.Context, hooks []Hook, vars Vars) error {
	for _, h := range hooks {
		if out, err := RunArgv(ctx, h.Run, vars, h.Timeout); err != nil {
			return withOutput(err, out)
		}
	}
	return nil
}

func withOutput(err error, out string) error {
	if out == "" {
		return err
	}
	return fmt.Errorf("%w\n--- output ---\n%s", err, out)
}
