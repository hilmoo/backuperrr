package command

import (
	"context"
	"database/sql"

	db "backuperrr/controller/internal/db/sqlc"
	"backuperrr/controller/internal/helper"
	"backuperrr/controller/internal/x/timex"
)

type Repository interface {
	ListByAgent(ctx context.Context, agentID string, limit int) ([]Command, error)
}

type sqliteRepo struct {
	q *db.Queries
}

func NewSQLiteRepository(conn *sql.DB) Repository {
	return &sqliteRepo{q: db.New(conn)}
}

func (r *sqliteRepo) ListByAgent(ctx context.Context, agentID string, limit int) ([]Command, error) {
	rows, err := r.q.ListCommandsByAgent(ctx, db.ListCommandsByAgentParams{AgentID: agentID, RowLimit: int64(limit)})
	if err != nil {
		return nil, helper.MapDBError(err, "command: list", nil, nil)
	}
	out := make([]Command, 0, len(rows))
	for _, row := range rows {
		out = append(out, Command{
			ID:          row.ID,
			AgentID:     row.AgentID,
			Type:        row.Type,
			SnapshotID:  row.SnapshotID,
			Status:      row.Status,
			Result:      row.Result,
			DeliveredAt: timex.FromUnixPtr(row.DeliveredAt),
			FinishedAt:  timex.FromUnixPtr(row.FinishedAt),
			CreatedAt:   timex.FromUnix(row.CreatedAt),
		})
	}
	return out, nil
}
