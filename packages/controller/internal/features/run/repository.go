package run

import (
	"context"
	"database/sql"

	db "backuperrr/controller/internal/db/sqlc"
	"backuperrr/controller/internal/helper"
	"backuperrr/controller/internal/x/timex"
)

type Repository interface {
	ListByAgent(ctx context.Context, in ListInput) ([]Run, error)
	FindByID(ctx context.Context, runID string) (Run, error)
}

type sqliteRepo struct {
	q *db.Queries
}

func NewSQLiteRepository(conn *sql.DB) Repository {
	return &sqliteRepo{q: db.New(conn)}
}

func (r *sqliteRepo) ListByAgent(ctx context.Context, in ListInput) ([]Run, error) {
	rows, err := r.q.ListRunsByAgent(ctx, db.ListRunsByAgentParams{
		AgentID: in.AgentID, Kind: in.Kind, RowLimit: int64(in.Limit),
	})
	if err != nil {
		return nil, helper.MapDBError(err, "run: list", nil, nil)
	}
	runs := make([]Run, 0, len(rows))
	for _, row := range rows {
		runs = append(runs, toRun(row))
	}
	return runs, nil
}

func (r *sqliteRepo) FindByID(ctx context.Context, runID string) (Run, error) {
	row, err := r.q.GetRun(ctx, runID)
	if err != nil {
		return Run{}, helper.MapDBError(err, "run: get", ErrRunNotFound, nil)
	}
	return toRun(row), nil
}

func toRun(row db.Run) Run {
	return Run{
		ID:           row.ID,
		AgentID:      row.AgentID,
		Kind:         row.Kind,
		Trigger:      row.Trigger,
		CommandID:    row.CommandID,
		Status:       row.Status,
		FailedStep:   row.FailedStep,
		SnapshotID:   row.SnapshotID,
		BytesAdded:   row.BytesAdded,
		FilesNew:     row.FilesNew,
		FilesChanged: row.FilesChanged,
		TotalFiles:   row.TotalFiles,
		TotalBytes:   row.TotalBytes,
		DurationMs:   row.DurationMs,
		RestorePath:  row.RestorePath,
		Error:        row.Error,
		Warnings:     row.Warnings,
		StartedAt:    timex.FromUnix(row.StartedAt),
		FinishedAt:   timex.FromUnix(row.FinishedAt),
		ReceivedAt:   timex.FromUnix(row.ReceivedAt),
	}
}
