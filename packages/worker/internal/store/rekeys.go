package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"
)

var ErrRekeyKeyChanged = errors.New("store: the pending re-key now has a different key")

// PendingRekey is a new agent key for an existing repo, waiting for approval on the backup box.
type PendingRekey struct {
	Repo               string
	AgentID            string
	PublicKey          string
	CredentialsVersion int64
	RequestedAt        time.Time
	Approved           bool
}

// RequestRekey records a request. A request with a different key than the stored one replaces
// it and withdraws its approval; one with the same key keeps both.
func (s *Store) RequestRekey(ctx context.Context, r PendingRekey) error {
	_, err := s.db.ExecContext(ctx, `INSERT INTO pending_rekeys
		(repo, agent_id, public_key, credentials_version, requested_at, approved) VALUES (?, ?, ?, ?, ?, 0)
		ON CONFLICT (repo) DO UPDATE SET agent_id = excluded.agent_id,
			credentials_version = excluded.credentials_version,
			approved = CASE WHEN public_key = excluded.public_key THEN approved ELSE 0 END,
			requested_at = CASE WHEN public_key = excluded.public_key THEN requested_at
				ELSE excluded.requested_at END,
			public_key = excluded.public_key`,
		r.Repo, r.AgentID, r.PublicKey, r.CredentialsVersion, r.RequestedAt.Unix())
	if err != nil {
		return fmt.Errorf("store: request re-key %s: %w", r.Repo, err)
	}
	return nil
}

func (s *Store) PendingRekey(ctx context.Context, repo string) (PendingRekey, bool, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT `+rekeyColumns+` FROM pending_rekeys WHERE repo = ?`, repo)
	if err != nil {
		return PendingRekey{}, false, fmt.Errorf("store: read re-key: %w", err)
	}
	rekeys, err := scanRekeys(rows)
	if err != nil || len(rekeys) == 0 {
		return PendingRekey{}, false, err
	}
	return rekeys[0], true, nil
}

func (s *Store) PendingRekeys(ctx context.Context) ([]PendingRekey, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT `+rekeyColumns+` FROM pending_rekeys ORDER BY repo`)
	if err != nil {
		return nil, fmt.Errorf("store: list re-keys: %w", err)
	}
	return scanRekeys(rows)
}

// ApproveRekey approves the pending key only if it is still publicKey; otherwise it returns
// ErrRekeyKeyChanged, or ErrRepoNotFound when nothing is pending.
func (s *Store) ApproveRekey(ctx context.Context, repo, publicKey string) error {
	var stored string
	err := s.db.QueryRowContext(ctx, `SELECT public_key FROM pending_rekeys WHERE repo = ?`, repo).Scan(&stored)
	if errors.Is(err, sql.ErrNoRows) {
		return fmt.Errorf("%w: no pending re-key for %s", ErrRepoNotFound, repo)
	}
	if err != nil {
		return fmt.Errorf("store: read re-key: %w", err)
	}
	res, err := s.db.ExecContext(ctx,
		`UPDATE pending_rekeys SET approved = 1 WHERE repo = ? AND public_key = ?`, repo, publicKey)
	if err != nil {
		return fmt.Errorf("store: approve re-key: %w", err)
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return fmt.Errorf("%w: %s", ErrRekeyKeyChanged, repo)
	}
	return nil
}

func (s *Store) DeletePendingRekey(ctx context.Context, repo string) error {
	if _, err := s.db.ExecContext(ctx, `DELETE FROM pending_rekeys WHERE repo = ?`, repo); err != nil {
		return fmt.Errorf("store: delete re-key: %w", err)
	}
	return nil
}

const rekeyColumns = `repo, agent_id, public_key, credentials_version, requested_at, approved`

func scanRekeys(rows *sql.Rows) ([]PendingRekey, error) {
	defer rows.Close()
	var out []PendingRekey
	for rows.Next() {
		var r PendingRekey
		var requested int64
		if err := rows.Scan(&r.Repo, &r.AgentID, &r.PublicKey, &r.CredentialsVersion, &requested,
			&r.Approved); err != nil {
			return nil, fmt.Errorf("store: %w", err)
		}
		r.RequestedAt = time.Unix(requested, 0).UTC()
		out = append(out, r)
	}
	return out, rows.Err()
}
