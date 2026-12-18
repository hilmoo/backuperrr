package snapshot

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"

	db "backuperrr/controller/internal/db/sqlc"
	"backuperrr/controller/internal/helper"
	"backuperrr/controller/internal/x/timex"
)

type Repository interface {
	ListByAgent(ctx context.Context, agentID string, limit int) ([]Snapshot, error)
}

type sqliteRepo struct {
	q *db.Queries
}

func NewSQLiteRepository(conn *sql.DB) Repository {
	return &sqliteRepo{q: db.New(conn)}
}

func (r *sqliteRepo) ListByAgent(ctx context.Context, agentID string, limit int) ([]Snapshot, error) {
	rows, err := r.q.ListSnapshotsByAgent(ctx, db.ListSnapshotsByAgentParams{AgentID: agentID, RowLimit: int64(limit)})
	if err != nil {
		return nil, helper.MapDBError(err, "snapshot: list", nil, nil)
	}
	out := make([]Snapshot, 0, len(rows))
	for _, row := range rows {
		s := Snapshot{
			ID:          row.ID,
			AgentID:     row.AgentID,
			SnapshotID:  row.SnapshotID,
			TakenAt:     timex.FromUnix(row.TakenAt),
			FirstSeenAt: timex.FromUnix(row.FirstSeenAt),
			Paths:       []string{},
			Tags:        []string{},
			CreatedAt:   timex.FromUnix(row.CreatedAt),
		}
		if err = json.Unmarshal([]byte(row.PathsJson), &s.Paths); err != nil {
			return nil, fmt.Errorf("snapshot: decode paths of %s: %w", row.SnapshotID, err)
		}
		if err = json.Unmarshal([]byte(row.TagsJson), &s.Tags); err != nil {
			return nil, fmt.Errorf("snapshot: decode tags of %s: %w", row.SnapshotID, err)
		}
		out = append(out, s)
	}
	return out, nil
}
