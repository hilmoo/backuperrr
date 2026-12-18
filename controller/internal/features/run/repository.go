package run

import (
	"context"
	"database/sql"

	db "backuperrr/controller/internal/db/sqlc"
	"backuperrr/controller/internal/helper"
	"backuperrr/controller/internal/x/timex"
)

type Repository interface {
	ListByApp(ctx context.Context, appID string, limit int) ([]Run, error)
}

type sqliteRepo struct {
	q *db.Queries
}

func NewSQLiteRepository(conn *sql.DB) Repository {
	return &sqliteRepo{q: db.New(conn)}
}

func (r *sqliteRepo) ListByApp(ctx context.Context, appID string, limit int) ([]Run, error) {
	rows, err := r.q.ListRunsByApp(ctx, db.ListRunsByAppParams{AppID: appID, Limit: int64(limit)})
	if err != nil {
		return nil, helper.MapDBError(err, "run: list runs", nil, nil)
	}
	runs := make([]Run, 0, len(rows))
	for _, row := range rows {
		runs = append(runs, Run{
			ID:         row.ID,
			AppID:      row.AppID,
			Status:     Status(row.Status),
			SnapshotID: row.SnapshotID,
			BytesAdded: row.BytesAdded,
			Error:      row.Error,
			StartedAt:  timex.FromUnix(row.StartedAt),
			FinishedAt: timex.FromUnix(row.FinishedAt),
			ReceivedAt: timex.FromUnix(row.ReceivedAt),
		})
	}
	return runs, nil
}
