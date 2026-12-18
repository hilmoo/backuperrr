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
	// Original is the ID of the snapshot this one was copied from, set by restic copy.
	Original string `json:"original,omitempty"`
}

const (
	initialLineBuffer = 64 << 10
	maxLineBytes      = 1 << 20
)

var ErrNoSummary = errors.New("restic: backup finished without a summary")

// Exit codes restic documents for scripting.
const (
	ExitRepoNotFound  = 10
	ExitRepoLocked    = 11
	ExitWrongPassword = 12
)

// ExitCode returns restic's exit code from an error returned by a Runner method, or -1.
func ExitCode(err error) int {
	if exitErr, ok := errors.AsType[*exec.ExitError](err); ok {
		return exitErr.ExitCode()
	}
	return -1
}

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

// InitCopyOf creates this repository with the chunker parameters of the repository in fromEnv
// (RESTIC_FROM_REPOSITORY, RESTIC_FROM_PASSWORD_FILE), so restic copy deduplicates well.
func (r Runner) InitCopyOf(ctx context.Context, fromEnv []string) error {
	runner := r
	runner.Env = append(append([]string{}, r.Env...), fromEnv...)
	_, err := runner.run(ctx, "init", "--copy-chunker-params")
	return err
}

// Exists reports whether a repository answers at RESTIC_REPOSITORY with the configured
// password. Any failure, including a wrong password, reports false with the error.
func (r Runner) Exists(ctx context.Context) (bool, error) {
	if _, err := r.run(ctx, "cat", "config"); err != nil {
		return false, err
	}
	return true, nil
}

// Restore restores snapshot (an ID or "latest") into target. Paths keep their absolute layout
// below target, e.g. /data/x lands in <target>/data/x.
func (r Runner) Restore(ctx context.Context, snapshot, target string, includes ...string) error {
	args := []string{"restore", "--target", target}
	for _, inc := range includes {
		args = append(args, "--include", inc)
	}
	args = append(args, "--", snapshot)
	_, err := r.run(ctx, args...)
	return err
}

// Unlock removes stale locks only; it never passes --remove-all.
func (r Runner) Unlock(ctx context.Context) error {
	_, err := r.run(ctx, "unlock")
	return err
}

// Lock is a repository lock as restic stores it.
type Lock struct {
	ID       string    `json:"-"`
	Time     time.Time `json:"time"`
	Hostname string    `json:"hostname"`
	Username string    `json:"username"`
	PID      int       `json:"pid"`
	// Exclusive is true for locks held by prune, forget and similar.
	Exclusive bool `json:"exclusive"`
}

// Locks lists the repository's locks with their holder.
func (r Runner) Locks(ctx context.Context) ([]Lock, error) {
	out, err := r.run(ctx, "list", "locks", "--no-lock")
	if err != nil {
		return nil, err
	}
	var locks []Lock
	for id := range strings.FieldsSeq(string(out)) {
		raw, catErr := r.run(ctx, "cat", "lock", id, "--no-lock")
		if catErr != nil {
			return nil, catErr
		}
		var l Lock
		if err = json.Unmarshal(raw, &l); err != nil {
			return nil, fmt.Errorf("restic: decode lock %s: %w", id, err)
		}
		l.ID = id
		locks = append(locks, l)
	}
	return locks, nil
}

// Stats is the restore size of a snapshot.
type Stats struct {
	TotalSize      int64 `json:"total_size"`
	TotalFileCount int64 `json:"total_file_count"`
}

// RestoreSize returns how many files and bytes restoring snapshot would write.
func (r Runner) RestoreSize(ctx context.Context, snapshot string) (Stats, error) {
	out, err := r.run(ctx, "stats", "--json", "--mode", "restore-size", "--", snapshot)
	if err != nil {
		return Stats{}, err
	}
	var s Stats
	if err = json.Unmarshal(out, &s); err != nil {
		return Stats{}, fmt.Errorf("restic: decode stats: %w", err)
	}
	return s, nil
}

// Node is one entry of a snapshot listing.
type Node struct {
	Type string `json:"type"`
	Path string `json:"path"`
	Size int64  `json:"size"`
}

// Ls lists every file and directory in snapshot.
func (r Runner) Ls(ctx context.Context, snapshot string) ([]Node, error) {
	out, err := r.run(ctx, "ls", "--json", "--", snapshot)
	if err != nil {
		return nil, err
	}
	var nodes []Node
	sc := bufio.NewScanner(bytes.NewReader(out))
	sc.Buffer(make([]byte, 0, initialLineBuffer), maxLineBytes)
	for sc.Scan() {
		var line struct {
			Node

			StructType  string `json:"struct_type"`
			MessageType string `json:"message_type"`
		}
		if json.Unmarshal(sc.Bytes(), &line) != nil {
			continue
		}
		if line.StructType == "node" || line.MessageType == "node" {
			nodes = append(nodes, line.Node)
		}
	}
	return nodes, sc.Err()
}
