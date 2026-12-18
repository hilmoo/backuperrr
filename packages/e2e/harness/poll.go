package harness

import (
	"testing"
	"time"
)

const (
	pollEvery = 500 * time.Millisecond

	// ReadyTimeout covers enrollment and provisioning, a few agent and worker syncs.
	ReadyTimeout = 90 * time.Second
	// RunTimeout covers a sync to pick up the command, the run itself and the report.
	RunTimeout = 3 * time.Minute
	// AlertTimeout covers a few checker intervals and worker syncs.
	AlertTimeout = 60 * time.Second
	// PruneTickTimeout covers a few prune ticks of the worker.
	PruneTickTimeout = 60 * time.Second
)

// Until calls fn until it reports done, and fails the test after timeout with fn's last error.
func Until(t testing.TB, timeout time.Duration, what string, fn func() (bool, error)) {
	t.Helper()
	deadline := time.Now().Add(timeout)
	var lastErr error
	for {
		done, err := fn()
		if done && err == nil {
			return
		}
		lastErr = err
		if time.Now().After(deadline) {
			t.Fatalf("timed out after %s waiting for %s (last error: %v)", timeout, what, lastErr)
		}
		select {
		case <-t.Context().Done():
			t.Fatalf("waiting for %s: %v", what, t.Context().Err())
		case <-time.After(pollEvery):
		}
	}
}
