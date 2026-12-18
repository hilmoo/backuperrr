package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"
)

type Hold struct {
	Repo   string
	Reason string
	Since  time.Time
}

// AddHold stops pruning a repo. An existing hold keeps its first reason and time.
func (s *Store) AddHold(ctx context.Context, repo, reason string, now time.Time) error {
	_, err := s.db.ExecContext(ctx, `INSERT INTO holds (repo, reason, since) VALUES (?, ?, ?)
		ON CONFLICT (repo) DO NOTHING`, repo, reason, now.Unix())
	if err != nil {
		return fmt.Errorf("store: add hold: %w", err)
	}
	return nil
}

// Held reports whether the repo has a hold.
func (s *Store) Held(ctx context.Context, repo string) (bool, error) {
	var one int
	err := s.db.QueryRowContext(ctx, `SELECT 1 FROM holds WHERE repo = ?`, repo).Scan(&one)
	if errors.Is(err, sql.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, fmt.Errorf("store: read hold: %w", err)
	}
	return true, nil
}

func (s *Store) Holds(ctx context.Context) ([]Hold, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT repo, reason, since FROM holds ORDER BY repo`)
	if err != nil {
		return nil, fmt.Errorf("store: list holds: %w", err)
	}
	defer rows.Close()
	var out []Hold
	for rows.Next() {
		var h Hold
		var since int64
		if err = rows.Scan(&h.Repo, &h.Reason, &since); err != nil {
			return nil, fmt.Errorf("store: %w", err)
		}
		h.Since = time.Unix(since, 0).UTC()
		out = append(out, h)
	}
	return out, rows.Err()
}

// ClearHold removes the hold and marks the repo's suspicious snapshots reviewed, so they do not
// raise it again. Only the worker CLI calls this.
func (s *Store) ClearHold(ctx context.Context, repo string) (int64, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return 0, fmt.Errorf("store: %w", err)
	}
	defer func() { _ = tx.Rollback() }()
	res, err := tx.ExecContext(ctx, `UPDATE seen_snapshots SET reviewed = 1 WHERE repo = ? AND suspicious = 1`, repo)
	if err != nil {
		return 0, fmt.Errorf("store: review snapshots: %w", err)
	}
	reviewed, _ := res.RowsAffected()
	if _, err = tx.ExecContext(ctx, `DELETE FROM holds WHERE repo = ?`, repo); err != nil {
		return 0, fmt.Errorf("store: clear hold: %w", err)
	}
	return reviewed, tx.Commit()
}
