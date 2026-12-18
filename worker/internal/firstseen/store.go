// Package firstseen records when the worker first listed each snapshot. These records are the
// worker's own and are the only clock retention trusts.
package firstseen

import (
	"context"
	"database/sql"
	"fmt"
	"time"

	_ "modernc.org/sqlite" // registers the "sqlite" database/sql driver

	"backuperrr/pkg/restic"
	"backuperrr/worker/internal/retention"
)

const schema = `
CREATE TABLE IF NOT EXISTS snapshots (
	app           TEXT    NOT NULL,
	snapshot_id   TEXT    NOT NULL,
	taken_at      INTEGER NOT NULL,
	first_seen_at INTEGER NOT NULL,
	PRIMARY KEY (app, snapshot_id)
);`

type Store struct {
	db *sql.DB
}

func Open(ctx context.Context, path string) (*Store, error) {
	db, err := sql.Open("sqlite", "file:"+path+"?_pragma=journal_mode(WAL)&_pragma=busy_timeout(5000)")
	if err != nil {
		return nil, fmt.Errorf("firstseen: %w", err)
	}
	if _, err = db.ExecContext(ctx, schema); err != nil {
		_ = db.Close()
		return nil, fmt.Errorf("firstseen: create schema: %w", err)
	}
	return &Store{db: db}, nil
}

func (s *Store) Close() error { return s.db.Close() }

// Observe records snapshots not seen before with first-seen time now. It returns every listed
// snapshot with its first-seen time, and separately the ones that are new.
// TODO: the first listing of an existing repo marks every old snapshot as skewed; record a
// trusted baseline instead.
func (s *Store) Observe(
	ctx context.Context,
	app string,
	listed []restic.Snapshot,
	now time.Time,
) ([]retention.Snapshot, []retention.Snapshot, error) {
	var all, added []retention.Snapshot
	for _, l := range listed {
		res, err := s.db.ExecContext(ctx,
			`INSERT INTO snapshots (app, snapshot_id, taken_at, first_seen_at) VALUES (?, ?, ?, ?)
			 ON CONFLICT (app, snapshot_id) DO NOTHING`,
			app, l.ID, l.Time.Unix(), now.Unix())
		if err != nil {
			return nil, nil, fmt.Errorf("firstseen: record %s: %w", l.ID, err)
		}
		snap, getErr := s.get(ctx, app, l.ID)
		if getErr != nil {
			return nil, nil, getErr
		}
		all = append(all, snap)
		if n, _ := res.RowsAffected(); n > 0 {
			added = append(added, snap)
		}
	}
	return all, added, nil
}

func (s *Store) get(ctx context.Context, app, id string) (retention.Snapshot, error) {
	var taken, seen int64
	err := s.db.QueryRowContext(ctx,
		`SELECT taken_at, first_seen_at FROM snapshots WHERE app = ? AND snapshot_id = ?`, app, id,
	).Scan(&taken, &seen)
	if err != nil {
		return retention.Snapshot{}, fmt.Errorf("firstseen: read %s: %w", id, err)
	}
	return retention.Snapshot{ID: id, TakenAt: time.Unix(taken, 0).UTC(), FirstSeenAt: time.Unix(seen, 0).UTC()}, nil
}
