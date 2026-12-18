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

// DefaultTimeout bounds a hook or command when its config sets none.
const DefaultTimeout = 5 * time.Minute

const outputTail = 4 << 10

// Vars are the BACKUP_* run variables available to hooks and command drivers.
type Vars map[string]string

// Expand replaces ${NAME} and $NAME in s from vars, then from the process environment.
func (v Vars) Expand(s string) string {
	return os.Expand(s, func(name string) string {
		if val, ok := v[name]; ok {
			return val
		}
		return os.Getenv(name)
	})
}

// RunArgv runs argv without a shell after expanding variables in every element. It returns the
// last 4 KiB of combined output, which callers attach to errors.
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

// Hook is one local command run at a lifecycle point.
type Hook struct {
	Run     []string
	Timeout time.Duration
}

// RunHooks runs hooks in order and stops at the first failure.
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
