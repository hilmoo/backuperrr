// Package restic runs the restic binary with --json and decodes its output. Repository and
// password come from the environment (RESTIC_REPOSITORY, RESTIC_PASSWORD or their *_FILE
// variants), so callers never pass secrets on the command line.
package restic

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os/exec"
	"strconv"
	"strings"
	"time"
)

// Runner runs restic against one repository.
type Runner struct {
	// Binary is the restic executable; "restic" from PATH when empty.
	Binary string
	// Env is appended to the process environment, e.g. RESTIC_REPOSITORY=rest:https://...
	Env []string
	// RetryLock is passed as --retry-lock so a backup waits while the worker prunes.
	RetryLock time.Duration
}

type BackupOptions struct {
	Paths    []string
	Excludes []string
	Tags     []string
	Host     string
}

// BackupSummary is restic's final "summary" message for a backup.
type BackupSummary struct {
	SnapshotID      string  `json:"snapshot_id"`
	DataAdded       int64   `json:"data_added"`
	FilesNew        int64   `json:"files_new"`
	FilesChanged    int64   `json:"files_changed"`
	TotalFiles      int64   `json:"total_files_processed"`
	TotalBytes      int64   `json:"total_bytes_processed"`
	DurationSeconds float64 `json:"total_duration"`
}

type Snapshot struct {
	ID       string    `json:"id"`
	ShortID  string    `json:"short_id"`
	Time     time.Time `json:"time"`
	Hostname string    `json:"hostname"`
	Paths    []string  `json:"paths"`
	Tags     []string  `json:"tags"`
}

const (
	initialLineBuffer = 64 << 10
	maxLineBytes      = 1 << 20
)

var ErrNoSummary = errors.New("restic: backup finished without a summary")

func (r Runner) Backup(ctx context.Context, opts BackupOptions) (BackupSummary, error) {
	args := []string{"backup", "--json"}
	if r.RetryLock > 0 {
		args = append(args, "--retry-lock", r.RetryLock.String())
	}
	if opts.Host != "" {
		args = append(args, "--host", opts.Host)
	}
	for _, e := range opts.Excludes {
		args = append(args, "--exclude", e)
	}
	for _, t := range opts.Tags {
		args = append(args, "--tag", t)
	}
	args = append(args, "--")
	args = append(args, opts.Paths...)

	out, err := r.run(ctx, args...)
	if err != nil {
		return BackupSummary{}, err
	}
	return parseBackupSummary(bytes.NewReader(out))
}

func (r Runner) Snapshots(ctx context.Context) ([]Snapshot, error) {
	out, err := r.run(ctx, "snapshots", "--json")
	if err != nil {
		return nil, err
	}
	var snaps []Snapshot
	if err = json.Unmarshal(out, &snaps); err != nil {
		return nil, fmt.Errorf("restic: decode snapshots: %w", err)
	}
	return snaps, nil
}

// Forget removes exactly the given snapshots. Retention is decided by the caller from its own
// first-seen records, never by restic's --keep-* rules, because snapshot dates are client-chosen.
func (r Runner) Forget(ctx context.Context, ids ...string) error {
	if len(ids) == 0 {
		return nil
	}
	_, err := r.run(ctx, append([]string{"forget", "--"}, ids...)...)
	return err
}

func (r Runner) Prune(ctx context.Context) error {
	_, err := r.run(ctx, "prune")
	return err
}

// Check verifies the repository, reading the n-th of total slices of pack data
// (restic check --read-data-subset=n/total). total of 0 skips reading data.
func (r Runner) Check(ctx context.Context, n, total int) error {
	args := []string{"check"}
	if total > 0 {
		args = append(args, fmt.Sprintf("--read-data-subset=%d/%d", n, total))
	}
	_, err := r.run(ctx, args...)
	return err
}

// Copy copies snapshots from the repository in fromEnv (RESTIC_FROM_REPOSITORY,
// RESTIC_FROM_PASSWORD) into this one.
func (r Runner) Copy(ctx context.Context, fromEnv []string, packSizeMiB int) error {
	args := []string{"copy"}
	if packSizeMiB > 0 {
		args = append(args, "--pack-size", strconv.Itoa(packSizeMiB))
	}
	runner := r
	runner.Env = append(append([]string{}, r.Env...), fromEnv...)
	_, err := runner.run(ctx, args...)
	return err
}

func (r Runner) run(ctx context.Context, args ...string) ([]byte, error) {
	bin := r.Binary
	if bin == "" {
		bin = "restic"
	}
	cmd := exec.CommandContext(ctx, bin, args...)
	cmd.Env = append(cmd.Environ(), r.Env...)
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		return nil, fmt.Errorf("restic %s: %w: %s", args[0], err, strings.TrimSpace(stderr.String()))
	}
	return stdout.Bytes(), nil
}

func parseBackupSummary(r io.Reader) (BackupSummary, error) {
	sc := bufio.NewScanner(r)
	sc.Buffer(make([]byte, 0, initialLineBuffer), maxLineBytes)
	for sc.Scan() {
		var msg struct {
			MessageType string `json:"message_type"`
		}
		if json.Unmarshal(sc.Bytes(), &msg) != nil || msg.MessageType != "summary" {
			continue
		}
		var s BackupSummary
		if err := json.Unmarshal(sc.Bytes(), &s); err != nil {
			return BackupSummary{}, fmt.Errorf("restic: decode summary: %w", err)
		}
		return s, nil
	}
	if err := sc.Err(); err != nil {
		return BackupSummary{}, fmt.Errorf("restic: read output: %w", err)
	}
	return BackupSummary{}, ErrNoSummary
}

func (r Runner) Init(ctx context.Context) error {
	_, err := r.run(ctx, "init")
	return err
}

// AddKey adds the password in newPasswordFile as another key for the same repository.
func (r Runner) AddKey(ctx context.Context, newPasswordFile string) error {
	_, err := r.run(ctx, "key", "add", "--new-password-file", newPasswordFile)
	return err
}
