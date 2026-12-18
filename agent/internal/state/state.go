// Package state keeps what the agent must not lose across restarts on the state volume: the
// last policy from the controller and the queue of run reports not yet acknowledged.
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
	"time"
)

type Policy struct {
	Version  int64         `json:"version"`
	Schedule string        `json:"schedule"`
	MaxAge   time.Duration `json:"max_age"`
}

type RunStatus string

const (
	RunStatusOK     RunStatus = "ok"
	RunStatusFailed RunStatus = "failed"
)

type RunReport struct {
	// ID is a UUIDv7, so sorting by ID sorts by start time.
	ID         string    `json:"id"`
	Status     RunStatus `json:"status"`
	SnapshotID string    `json:"snapshot_id,omitempty"`
	BytesAdded int64     `json:"bytes_added"`
	Error      string    `json:"error,omitempty"`
	StartedAt  time.Time `json:"started_at"`
	FinishedAt time.Time `json:"finished_at"`
}

// Store is safe for one process. Writes go to a temp file and are renamed into place, so a
// crash never leaves a half-written file.
type Store struct {
	dir string
}

func Open(dir string) (*Store, error) {
	if err := os.MkdirAll(filepath.Join(dir, "queue"), 0o700); err != nil {
		return nil, fmt.Errorf("state: %w", err)
	}
	return &Store{dir: dir}, nil
}

// Policy returns the cached policy and false when none has been saved yet.
func (s *Store) Policy() (Policy, bool, error) {
	var p Policy
	err := readJSON(filepath.Join(s.dir, "policy.json"), &p)
	if errors.Is(err, fs.ErrNotExist) {
		return Policy{}, false, nil
	}
	return p, err == nil, err
}

func (s *Store) SavePolicy(p Policy) error {
	return writeJSON(filepath.Join(s.dir, "policy.json"), p)
}

func (s *Store) Enqueue(r RunReport) error {
	return writeJSON(filepath.Join(s.dir, "queue", r.ID+".json"), r)
}

// Pending returns queued reports, oldest first.
func (s *Store) Pending() ([]RunReport, error) {
	entries, err := os.ReadDir(filepath.Join(s.dir, "queue"))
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
	reports := make([]RunReport, 0, len(names))
	for _, name := range names {
		var r RunReport
		if err = readJSON(filepath.Join(s.dir, "queue", name), &r); err != nil {
			return nil, err
		}
		reports = append(reports, r)
	}
	return reports, nil
}

// Ack removes reports the controller has stored.
func (s *Store) Ack(ids ...string) error {
	for _, id := range ids {
		err := os.Remove(filepath.Join(s.dir, "queue", id+".json"))
		if err != nil && !errors.Is(err, fs.ErrNotExist) {
			return fmt.Errorf("state: %w", err)
		}
	}
	return nil
}

func readJSON(path string, v any) error {
	b, err := os.ReadFile(path)
	if err != nil {
		return fmt.Errorf("state: %w", err)
	}
	if err = json.Unmarshal(b, v); err != nil {
		return fmt.Errorf("state: decode %s: %w", path, err)
	}
	return nil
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
