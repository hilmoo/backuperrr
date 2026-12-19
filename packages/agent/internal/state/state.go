package state

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"syscall"
	"time"

	"backuperrr/pkg/seal"
)

const (
	queueDir   = "queue"
	resultsDir = "results"
)

var ErrLocked = errors.New("state: locked by another process")

var ErrInvalidID = errors.New("state: id cannot be a file name")

type Policy struct {
	Version  int64  `json:"version"`
	Schedule string `json:"schedule"`
	Enabled  bool   `json:"enabled"`
}

type RunReport struct {
	// ID is a UUIDv7, so the queue sorts by start time.
	ID           string    `json:"id"`
	Kind         string    `json:"kind"`
	Trigger      string    `json:"trigger"`
	CommandID    string    `json:"command_id,omitempty"`
	Status       string    `json:"status"`
	FailedStep   string    `json:"failed_step,omitempty"`
	SnapshotID   string    `json:"snapshot_id,omitempty"`
	BytesAdded   int64     `json:"bytes_added"`
	FilesNew     int64     `json:"files_new"`
	FilesChanged int64     `json:"files_changed"`
	TotalFiles   int64     `json:"total_files"`
	TotalBytes   int64     `json:"total_bytes"`
	DurationMs   int64     `json:"duration_ms"`
	RestorePath  string    `json:"restore_path,omitempty"`
	Error        string    `json:"error,omitempty"`
	Warnings     string    `json:"warnings,omitempty"`
	StartedAt    time.Time `json:"started_at"`
	FinishedAt   time.Time `json:"finished_at"`
}

type CommandResult struct {
	ID     string `json:"id"`
	Status string `json:"status"`
	Result string `json:"result,omitempty"`
}

// Store is safe for several processes sharing one state directory.
type Store struct {
	dir string
}

func Open(dir string) (*Store, error) {
	for _, sub := range []string{queueDir, resultsDir} {
		if err := os.MkdirAll(filepath.Join(dir, sub), 0o700); err != nil {
			return nil, fmt.Errorf("state: %w", err)
		}
	}
	return &Store{dir: dir}, nil
}

func (s *Store) Path(name string) string { return filepath.Join(s.dir, name) }

func (s *Store) Policy() (Policy, bool, error) {
	var p Policy
	found, err := readJSONIfExists(s.Path("policy.json"), &p)
	return p, found, err
}

func (s *Store) SavePolicy(p Policy) error {
	return writeJSON(s.Path("policy.json"), p)
}

func (s *Store) Credentials() (seal.AgentCredentials, bool, error) {
	var c seal.AgentCredentials
	found, err := readJSONIfExists(s.Path("credentials.json"), &c)
	return c, found, err
}

func (s *Store) SaveCredentials(c seal.AgentCredentials) error {
	return writeJSON(s.Path("credentials.json"), c)
}

func (s *Store) Enqueue(r RunReport) error {
	return writeJSON(filepath.Join(s.dir, queueDir, r.ID+".json"), r)
}

// Pending returns the oldest report first.
func (s *Store) Pending() ([]RunReport, error) {
	return readAll[RunReport](filepath.Join(s.dir, queueDir))
}

func (s *Store) Ack(ids ...string) error {
	return removeAll(filepath.Join(s.dir, queueDir), ids)
}

func (s *Store) EnqueueResult(r CommandResult) error {
	if err := checkFileID(r.ID); err != nil {
		return err
	}
	return writeJSON(filepath.Join(s.dir, resultsDir, r.ID+".json"), r)
}

func (s *Store) PendingResults() ([]CommandResult, error) {
	return readAll[CommandResult](filepath.Join(s.dir, resultsDir))
}

func (s *Store) AckResults(ids ...string) error {
	for _, id := range ids {
		if err := checkFileID(id); err != nil {
			return err
		}
	}
	return removeAll(filepath.Join(s.dir, resultsDir), ids)
}

// TryLock does not wait. The lock is held until the returned func runs or the process exits.
func (s *Store) TryLock(name string) (func(), error) {
	f, err := os.OpenFile(s.Path(name), os.O_CREATE|os.O_RDWR, 0o600)
	if err != nil {
		return nil, fmt.Errorf("state: %w", err)
	}
	if err = syscall.Flock(int(f.Fd()), syscall.LOCK_EX|syscall.LOCK_NB); err != nil {
		_ = f.Close()
		if errors.Is(err, syscall.EWOULDBLOCK) {
			return nil, fmt.Errorf("%w: %s", ErrLocked, name)
		}
		return nil, fmt.Errorf("state: lock %s: %w", name, err)
	}
	return func() {
		_ = syscall.Flock(int(f.Fd()), syscall.LOCK_UN)
		_ = f.Close()
	}, nil
}

func readAll[T any](dir string) ([]T, error) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil, fmt.Errorf("state: %w", err)
	}
	names := make([]string, 0, len(entries))
	for _, e := range entries {
		if strings.HasSuffix(e.Name(), ".json") {
			names = append(names, e.Name())
		}
	}
	slices.Sort(names)
	out := make([]T, 0, len(names))
	for _, name := range names {
		var v T
		if _, err = readJSONIfExists(filepath.Join(dir, name), &v); err != nil {
			return nil, err
		}
		out = append(out, v)
	}
	return out, nil
}

func removeAll(dir string, ids []string) error {
	for _, id := range ids {
		err := os.Remove(filepath.Join(dir, id+".json"))
		if err != nil && !errors.Is(err, fs.ErrNotExist) {
			return fmt.Errorf("state: %w", err)
		}
	}
	return nil
}

func readJSONIfExists(path string, v any) (bool, error) {
	b, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		return false, nil
	}
	if err != nil {
		return false, fmt.Errorf("state: %w", err)
	}
	if err = json.Unmarshal(b, v); err != nil {
		return false, fmt.Errorf("state: decode %s: %w", path, err)
	}
	return true, nil
}

func writeJSON(path string, v any) error {
	b, err := json.Marshal(v)
	if err != nil {
		return fmt.Errorf("state: encode: %w", err)
	}
	tmp := path + ".tmp"
	if err = os.WriteFile(tmp, b, 0o600); err != nil {
		return fmt.Errorf("state: %w", err)
	}
	if err = os.Rename(tmp, path); err != nil {
		return fmt.Errorf("state: %w", err)
	}
	return nil
}

type identity struct {
	Name string `json:"name"`
}

// AgentName is nil before the controller first named the agent.
func (s *Store) AgentName() (*string, error) {
	var id identity
	found, err := readJSONIfExists(s.Path("agent.json"), &id)
	if err != nil || !found {
		return nil, err
	}
	return &id.Name, nil
}

func (s *Store) SaveAgentName(name string) error {
	return writeJSON(s.Path("agent.json"), identity{Name: name})
}

func checkFileID(id string) error {
	if id == "" || id == "." || id == ".." || filepath.Base(id) != id {
		return fmt.Errorf("%w: %q", ErrInvalidID, id)
	}
	return nil
}
