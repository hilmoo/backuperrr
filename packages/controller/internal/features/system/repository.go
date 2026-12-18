package system

import (
	"context"
	"database/sql"
	"errors"
	"time"

	db "backuperrr/controller/internal/db/sqlc"
	"backuperrr/controller/internal/helper"
	"backuperrr/controller/internal/x/timex"
)

type Repository interface {
	// WorkerState returns the worker's last sync and version; found is false before the first sync.
	WorkerState(ctx context.Context) (time.Time, string, bool, error)
}

type sqliteRepo struct {
	q *db.Queries
}

func NewSQLiteRepository(conn *sql.DB) Repository {
	return &sqliteRepo{q: db.New(conn)}
}

func (r *sqliteRepo) WorkerState(ctx context.Context) (time.Time, string, bool, error) {
	row, err := r.q.GetWorkerState(ctx)
	if errors.Is(err, sql.ErrNoRows) {
		return time.Time{}, "", false, nil
	}
	if err != nil {
		return time.Time{}, "", false, helper.MapDBError(err, "system: worker state", nil, nil)
	}
	return timex.FromUnix(row.LastSyncAt), row.Version, true, nil
}
