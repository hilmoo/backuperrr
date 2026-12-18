package postgres

import (
	"bufio"
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"os/exec"
	"strconv"
	"strings"
	"time"

	"backuperrr/agent/internal/lifecycle"
)

const (
	// pg_restore 17 and newer emit this line, and servers before 17 reject the parameter.
	transactionTimeoutLine = "SET transaction_timeout = 0;"
	firstWithTxTimeout     = 170000
)

// load turns the dump into SQL with pg_restore --clean --if-exists and runs it with psql in a
// single transaction that stops at the first error.
func (s *Source) load(ctx context.Context, dump string) error {
	env, err := s.env()
	if err != nil {
		return err
	}
	version, err := s.serverVersion(ctx, env)
	if err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(ctx, s.timeout())
	defer cancel()

	childEnv := lifecycle.ChildEnv(env, isPGVar)
	render := exec.CommandContext(ctx, "pg_restore", "--clean", "--if-exists", "--file=-", dump)
	render.Env = childEnv
	var renderErr bytes.Buffer
	render.Stderr = &renderErr
	sql, err := render.StdoutPipe()
	if err != nil {
		return fmt.Errorf("postgres: %w", err)
	}
	apply := exec.CommandContext(ctx, "psql", "-X", "--quiet", "--single-transaction",
		"--set=ON_ERROR_STOP=1", "--file=-")
	apply.Env = childEnv
	var applyOut bytes.Buffer
	apply.Stdout = &applyOut
	apply.Stderr = &applyOut
	in, err := apply.StdinPipe()
	if err != nil {
		return fmt.Errorf("postgres: %w", err)
	}
	if err = apply.Start(); err != nil {
		return fmt.Errorf("postgres: psql: %w", err)
	}
	if err = render.Start(); err != nil {
		_ = in.Close()
		_ = apply.Wait()
		return fmt.Errorf("postgres: pg_restore: %w", err)
	}

	copyErr := copySQL(in, sql, version < firstWithTxTimeout)
	if copyErr != nil {
		_ = render.Process.Kill()
	}
	_ = in.Close()
	renderWait, applyWait := render.Wait(), apply.Wait()

	if errors.Is(ctx.Err(), context.DeadlineExceeded) {
		return fmt.Errorf("postgres: restore timed out after %s", s.timeout())
	}
	if applyWait != nil {
		return withOutput(fmt.Errorf("postgres: psql: %w", applyWait), lifecycle.Tail(applyOut.String()))
	}
	if renderWait != nil {
		return withOutput(fmt.Errorf("postgres: pg_restore: %w", renderWait), lifecycle.Tail(renderErr.String()))
	}
	if copyErr != nil {
		return fmt.Errorf("postgres: %w", copyErr)
	}
	return nil
}

// copySQL reads line by line because COPY data lines can be longer than any scanner buffer.
func copySQL(dst io.Writer, src io.Reader, dropTransactionTimeout bool) error {
	r := bufio.NewReader(src)
	for {
		line, err := r.ReadString('\n')
		if !dropTransactionTimeout || strings.TrimSpace(line) != transactionTimeoutLine {
			if _, werr := io.WriteString(dst, line); werr != nil {
				return werr
			}
		}
		if errors.Is(err, io.EOF) {
			return nil
		}
		if err != nil {
			return err
		}
	}
}

func (s *Source) serverVersion(ctx context.Context, env lifecycle.Vars) (int, error) {
	out, err := lifecycle.RunArgvDroppingEnv(ctx,
		[]string{"psql", "-X", "-A", "-t", "-c", "SHOW server_version_num"}, env, s.cfg.Timeout, isPGVar)
	if err != nil {
		return 0, withOutput(fmt.Errorf("postgres: server version: %w", err), out)
	}
	v, err := strconv.Atoi(strings.TrimSpace(out))
	if err != nil {
		return 0, fmt.Errorf("postgres: server version %q: %w", strings.TrimSpace(out), err)
	}
	return v, nil
}

func (s *Source) timeout() time.Duration {
	if s.cfg.Timeout > 0 {
		return s.cfg.Timeout
	}
	return lifecycle.DefaultTimeout
}
