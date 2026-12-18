package agent

import (
	"context"
	"database/sql"
	"time"

	db "backuperrr/controller/internal/db/sqlc"
	"backuperrr/controller/internal/helper"
)

type Repository interface {
	Sync(ctx context.Context, appID string, in SyncInput, now time.Time) (SyncResult, error)
	FindAppIDByTokenHash(ctx context.Context, tokenHash string) (string, error)
}

type sqliteRepo struct {
	conn *sql.DB
	q    *db.Queries
}

func NewSQLiteRepository(conn *sql.DB) Repository {
	return &sqliteRepo{conn: conn, q: db.New(conn)}
}

func (r *sqliteRepo) FindAppIDByTokenHash(ctx context.Context, tokenHash string) (string, error) {
	row, err := r.q.GetAppByTokenHash(ctx, tokenHash)
	if err != nil {
		return "", helper.MapDBError(err, "agent: find app by token", ErrAppNotFound, nil)
	}
	return row.ID, nil
}

func (r *sqliteRepo) Sync(ctx context.Context, appID string, in SyncInput, now time.Time) (SyncResult, error) {
	return helper.WithTx(ctx, r.conn, r.q, func(q *db.Queries) (SyncResult, error) {
		app, err := q.GetAppWithPolicy(ctx, appID)
		if err != nil {
			return SyncResult{}, helper.MapDBError(err, "agent: get app", ErrAppNotFound, nil)
		}
		if app.Name != in.App {
			return SyncResult{}, ErrAppMismatch
		}

		nowUnix := now.Unix()
		err = q.UpdateAppSync(
			ctx,
			db.UpdateAppSyncParams{AgentVersion: &in.AgentVersion, LastSyncAt: &nowUnix, ID: appID},
		)
		if err != nil {
			return SyncResult{}, helper.MapDBError(err, "agent: update sync time", nil, nil)
		}

		if err = insertRuns(ctx, q, appID, in.Runs); err != nil {
			return SyncResult{}, err
		}

		var res SyncResult
		if app.PolicyVersion > in.PolicyVersion {
			res.Policy = &Policy{
				Version:  app.PolicyVersion,
				Schedule: app.Schedule,
				MaxAge:   time.Duration(app.MaxAgeSeconds) * time.Second,
			}
		}
		res.Commands, err = takePendingCommands(ctx, q, appID, nowUnix)
		return res, err
	})
}

func insertRuns(ctx context.Context, q *db.Queries, appID string, runs []RunReport) error {
	for _, run := range runs {
		err := q.InsertRunIgnoringDuplicate(ctx, db.InsertRunIgnoringDuplicateParams{
			ID:         run.ID,
			AppID:      appID,
			Status:     string(run.Status),
			SnapshotID: run.SnapshotID,
			BytesAdded: run.BytesAdded,
			Error:      run.Error,
			StartedAt:  run.StartedAt.Unix(),
			FinishedAt: run.FinishedAt.Unix(),
		})
		if err != nil {
			return helper.MapDBError(err, "agent: insert run", nil, nil)
		}
	}
	return nil
}

func takePendingCommands(ctx context.Context, q *db.Queries, appID string, nowUnix int64) ([]Command, error) {
	rows, err := q.ListPendingCommands(ctx, appID)
	if err != nil {
		return nil, helper.MapDBError(err, "agent: list commands", nil, nil)
	}
	if len(rows) == 0 {
		return []Command{}, nil
	}
	cmds := make([]Command, 0, len(rows))
	ids := make([]string, 0, len(rows))
	for _, row := range rows {
		cmds = append(cmds, Command{ID: row.ID, Type: CommandType(row.Type)})
		ids = append(ids, row.ID)
	}
	err = q.MarkCommandsDelivered(ctx, db.MarkCommandsDeliveredParams{DeliveredAt: &nowUnix, Ids: ids})
	if err != nil {
		return nil, helper.MapDBError(err, "agent: mark commands delivered", nil, nil)
	}
	return cmds, nil
}
