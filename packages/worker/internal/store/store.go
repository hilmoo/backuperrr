// Package store is the worker's own SQLite state: when it first saw each snapshot (the only
// clock retention trusts), holds that stop pruning, and the repos it provisioned. Nothing here
// comes from the controller.
package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	_ "modernc.org/sqlite" // registers the "sqlite" database/sql driver

	"backuperrr/pkg/restic"
	"backuperrr/worker/internal/retention"
)

const schema = `
CREATE TABLE IF NOT EXISTS seen_snapshots (
	repo          TEXT    NOT NULL,
	snapshot_id   TEXT    NOT NULL,
	taken_at      INTEGER NOT NULL,
	first_seen_at INTEGER NOT NULL,
	paths         TEXT    NOT NULL DEFAULT '[]',
	tags          TEXT    NOT NULL DEFAULT '[]',
	baseline      INTEGER NOT NULL DEFAULT 0,
	suspicious    INTEGER NOT NULL DEFAULT 0,
	reviewed      INTEGER NOT NULL DEFAULT 0,
	reported      INTEGER NOT NULL DEFAULT 0,
	PRIMARY KEY (repo, snapshot_id)
);
CREATE TABLE IF NOT EXISTS copy_snapshots (
	repo          TEXT    NOT NULL,
	snapshot_id   TEXT    NOT NULL,
	original      TEXT    NOT NULL DEFAULT '',
	first_seen_at INTEGER NOT NULL,
	PRIMARY KEY (repo, snapshot_id)
);
CREATE TABLE IF NOT EXISTS listings (
	repo           TEXT    PRIMARY KEY,
	last_listed_at INTEGER NOT NULL
);
CREATE TABLE IF NOT EXISTS holds (
	repo   TEXT    PRIMARY KEY,
	reason TEXT    NOT NULL,
	since  INTEGER NOT NULL
);
CREATE TABLE IF NOT EXISTS repos (
	name                TEXT    PRIMARY KEY,
	agent_id            TEXT    NOT NULL DEFAULT '',
	repository          TEXT    NOT NULL,
	copy_repository     TEXT    NOT NULL DEFAULT '',
	password            TEXT    NOT NULL,
	copy_password       TEXT    NOT NULL DEFAULT '',
	agent_password      TEXT    NOT NULL DEFAULT '',
	recovery_password   TEXT    NOT NULL DEFAULT '',
	gateway_password    TEXT    NOT NULL DEFAULT '',
	public_key          TEXT    NOT NULL DEFAULT '',
	credentials_version INTEGER NOT NULL DEFAULT 0,
	step                TEXT    NOT NULL,
	sealed_credentials  TEXT    NOT NULL DEFAULT '',
	sealed_recovery     TEXT    NOT NULL DEFAULT '',
	created_at          INTEGER NOT NULL
);`

type Store struct {
	db *sql.DB
}

func Open(ctx context.Context, path string) (*Store, error) {
	db, err := sql.Open("sqlite", "file:"+path+"?_pragma=journal_mode(WAL)&_pragma=busy_timeout(5000)")
	if err != nil {
		return nil, fmt.Errorf("store: %w", err)
	}
	if _, err = db.ExecContext(ctx, schema); err != nil {
		_ = db.Close()
		return nil, fmt.Errorf("store: create schema: %w", err)
	}
	return &Store{db: db}, nil
}

func (s *Store) Close() error { return s.db.Close() }

// Observed is the result of recording one listing of a repo.
type Observed struct {
	All []retention.Snapshot
	// Suspicious are snapshots flagged now or earlier and not yet reviewed by a person.
	Suspicious []retention.Snapshot
}

// Observe records snapshots not seen before with first-seen time now, flags backdated ones,
// and remembers this listing. With baseline, the operator vouches for every listed snapshot:
// its first-seen time becomes its own date and nothing is flagged.
func (s *Store) Observe(
	ctx context.Context,
	repo string,
	listed []restic.Snapshot,
	now time.Time,
	maxSkew time.Duration,
	baseline bool,
) (Observed, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return Observed{}, fmt.Errorf("store: %w", err)
	}
	defer func() { _ = tx.Rollback() }()

	lastListed, err := lastListing(ctx, tx, repo)
	if err != nil {
		return Observed{}, err
	}
	for _, l := range listed {
		if err = insertSeen(ctx, tx, repo, l, now, lastListed, maxSkew, baseline); err != nil {
			return Observed{}, err
		}
	}
	_, err = tx.ExecContext(ctx, `INSERT INTO listings (repo, last_listed_at) VALUES (?, ?)
		ON CONFLICT (repo) DO UPDATE SET last_listed_at = excluded.last_listed_at`, repo, now.Unix())
	if err != nil {
		return Observed{}, fmt.Errorf("store: save listing: %w", err)
	}
	ids := make([]string, 0, len(listed))
	for _, l := range listed {
		ids = append(ids, l.ID)
	}
	out, err := seenFor(ctx, tx, repo, ids)
	if err != nil {
		return Observed{}, err
	}
	if err = tx.Commit(); err != nil {
		return Observed{}, fmt.Errorf("store: %w", err)
	}
	return out, nil
}

func insertSeen(
	ctx context.Context,
	tx *sql.Tx,
	repo string,
	l restic.Snapshot,
	now time.Time,
	lastListed *time.Time,
	maxSkew time.Duration,
	baseline bool,
) error {
	firstSeen, suspicious := now, retention.Suspicious(l.Time, now, lastListed, maxSkew)
	if baseline {
		firstSeen, suspicious = l.Time, false
	}
	paths, _ := json.Marshal(nonNil(l.Paths))
	tags, _ := json.Marshal(nonNil(l.Tags))
	_, err := tx.ExecContext(ctx, `INSERT INTO seen_snapshots
		(repo, snapshot_id, taken_at, first_seen_at, paths, tags, baseline, suspicious)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?) ON CONFLICT (repo, snapshot_id) DO NOTHING`,
		repo, l.ID, l.Time.Unix(), firstSeen.Unix(), string(paths), string(tags), baseline, suspicious)
	if err != nil {
		return fmt.Errorf("store: record %s: %w", l.ID, err)
	}
	return nil
}

func seenFor(ctx context.Context, tx *sql.Tx, repo string, ids []string) (Observed, error) {
	rows, err := tx.QueryContext(ctx, `SELECT snapshot_id, taken_at, first_seen_at, suspicious AND NOT reviewed
		FROM seen_snapshots WHERE repo = ?`, repo)
	if err != nil {
		return Observed{}, fmt.Errorf("store: read snapshots: %w", err)
	}
	defer rows.Close()
	listed := make(map[string]bool, len(ids))
	for _, id := range ids {
		listed[id] = true
	}
	var out Observed
	for rows.Next() {
		var id string
		var taken, seen int64
		var suspicious bool
		if err = rows.Scan(&id, &taken, &seen, &suspicious); err != nil {
			return Observed{}, fmt.Errorf("store: %w", err)
		}
		snap := retention.Snapshot{ID: id, TakenAt: time.Unix(taken, 0).UTC(), FirstSeenAt: time.Unix(seen, 0).UTC()}
		if listed[id] {
			out.All = append(out.All, snap)
		}
		if suspicious {
			out.Suspicious = append(out.Suspicious, snap)
		}
	}
	return out, rows.Err()
}

func lastListing(ctx context.Context, tx *sql.Tx, repo string) (*time.Time, error) {
	var unix int64
	err := tx.QueryRowContext(ctx, `SELECT last_listed_at FROM listings WHERE repo = ?`, repo).Scan(&unix)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil //nolint:nilnil // never listed
	}
	if err != nil {
		return nil, fmt.Errorf("store: read listing: %w", err)
	}
	t := time.Unix(unix, 0).UTC()
	return &t, nil
}

// SeenSnapshot is a first-seen record waiting to be reported to the controller.
type SeenSnapshot struct {
	Repo        string
	SnapshotID  string
	TakenAt     time.Time
	FirstSeenAt time.Time
	Paths       []string
	Tags        []string
}

// Unreported returns up to limit snapshots the controller has not acknowledged yet.
func (s *Store) Unreported(ctx context.Context, limit int) ([]SeenSnapshot, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT repo, snapshot_id, taken_at, first_seen_at, paths, tags
		FROM seen_snapshots WHERE reported = 0 ORDER BY first_seen_at LIMIT ?`, limit)
	if err != nil {
		return nil, fmt.Errorf("store: unreported: %w", err)
	}
	defer rows.Close()
	var out []SeenSnapshot
	for rows.Next() {
		var r SeenSnapshot
		var taken, seen int64
		var paths, tags string
		if err = rows.Scan(&r.Repo, &r.SnapshotID, &taken, &seen, &paths, &tags); err != nil {
			return nil, fmt.Errorf("store: %w", err)
		}
		r.TakenAt, r.FirstSeenAt = time.Unix(taken, 0).UTC(), time.Unix(seen, 0).UTC()
		_ = json.Unmarshal([]byte(paths), &r.Paths)
		_ = json.Unmarshal([]byte(tags), &r.Tags)
		out = append(out, r)
	}
	return out, rows.Err()
}

func (s *Store) MarkReported(ctx context.Context, snaps []SeenSnapshot) error {
	for _, r := range snaps {
		_, err := s.db.ExecContext(ctx, `UPDATE seen_snapshots SET reported = 1 WHERE repo = ? AND snapshot_id = ?`,
			r.Repo, r.SnapshotID)
		if err != nil {
			return fmt.Errorf("store: mark reported: %w", err)
		}
	}
	return nil
}

// FirstSeen returns the first-seen time of a main-repo snapshot, and false if unknown.
func (s *Store) FirstSeen(ctx context.Context, repo, snapshotID string) (time.Time, bool, error) {
	var unix int64
	err := s.db.QueryRowContext(ctx, `SELECT first_seen_at FROM seen_snapshots WHERE repo = ? AND snapshot_id = ?`,
		repo, snapshotID).Scan(&unix)
	if errors.Is(err, sql.ErrNoRows) {
		return time.Time{}, false, nil
	}
	if err != nil {
		return time.Time{}, false, fmt.Errorf("store: first seen: %w", err)
	}
	return time.Unix(unix, 0).UTC(), true, nil
}

// ObserveCopy records the copy repo's snapshots. A copied snapshot inherits the first-seen time
// of its original in the main repo, so both copies age the same way.
func (s *Store) ObserveCopy(ctx context.Context, repo string, listed []restic.Snapshot, now time.Time) (
	[]retention.Snapshot, error,
) {
	out := make([]retention.Snapshot, 0, len(listed))
	for _, l := range listed {
		seen := now
		if l.Original != "" {
			if t, ok, err := s.FirstSeen(ctx, repo, l.Original); err != nil {
				return nil, err
			} else if ok {
				seen = t
			}
		}
		_, err := s.db.ExecContext(ctx, `INSERT INTO copy_snapshots (repo, snapshot_id, original, first_seen_at)
			VALUES (?, ?, ?, ?) ON CONFLICT (repo, snapshot_id) DO NOTHING`, repo, l.ID, l.Original, seen.Unix())
		if err != nil {
			return nil, fmt.Errorf("store: record copy %s: %w", l.ID, err)
		}
		var unix int64
		err = s.db.QueryRowContext(ctx, `SELECT first_seen_at FROM copy_snapshots WHERE repo = ? AND snapshot_id = ?`,
			repo, l.ID).Scan(&unix)
		if err != nil {
			return nil, fmt.Errorf("store: read copy %s: %w", l.ID, err)
		}
		out = append(out, retention.Snapshot{ID: l.ID, TakenAt: l.Time, FirstSeenAt: time.Unix(unix, 0).UTC()})
	}
	return out, nil
}

func nonNil(s []string) []string {
	if s == nil {
		return []string{}
	}
	return s
}
