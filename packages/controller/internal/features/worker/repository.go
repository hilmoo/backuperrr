package worker

import (
	"context"
	"database/sql"
	"fmt"

	"github.com/google/uuid"

	db "backuperrr/controller/internal/db/sqlc"
	"backuperrr/controller/internal/helper"
)

const alertSourceWorker = "worker"

type Repository interface {
	SaveReport(ctx context.Context, in ReportInput) error
}

type sqliteRepo struct {
	conn *sql.DB
	q    *db.Queries
}

func NewSQLiteRepository(conn *sql.DB) Repository {
	return &sqliteRepo{conn: conn, q: db.New(conn)}
}

func (r *sqliteRepo) SaveReport(ctx context.Context, in ReportInput) error {
	_, err := helper.WithTx(ctx, r.conn, r.q, func(q *db.Queries) (struct{}, error) {
		apps := appResolver{q: q, ids: map[string]string{}}
		if err := saveSnapshots(ctx, q, apps, in.Snapshots); err != nil {
			return struct{}{}, err
		}
		return struct{}{}, saveAlerts(ctx, q, apps, in.Alerts)
	})
	return err
}

func saveSnapshots(ctx context.Context, q *db.Queries, apps appResolver, snaps []SnapshotReport) error {
	for _, s := range snaps {
		appID, err := apps.resolve(ctx, s.App)
		if err != nil {
			return err
		}
		id, err := uuid.NewV7()
		if err != nil {
			return err
		}
		err = q.InsertSnapshotIgnoringDuplicate(ctx, db.InsertSnapshotIgnoringDuplicateParams{
			ID:          id.String(),
			AppID:       appID,
			SnapshotID:  s.SnapshotID,
			TakenAt:     s.TakenAt.Unix(),
			FirstSeenAt: s.FirstSeenAt.Unix(),
		})
		if err != nil {
			return helper.MapDBError(err, "worker: insert snapshot", nil, nil)
		}
	}
	return nil
}

func saveAlerts(ctx context.Context, q *db.Queries, apps appResolver, alerts []AlertReport) error {
	for _, a := range alerts {
		var appID *string
		if a.App != "" {
			id, err := apps.resolve(ctx, a.App)
			if err != nil {
				return err
			}
			appID = &id
		}
		id, err := uuid.NewV7()
		if err != nil {
			return err
		}
		err = q.CreateAlert(ctx, db.CreateAlertParams{
			ID:      id.String(),
			AppID:   appID,
			Source:  alertSourceWorker,
			Kind:    a.Kind,
			Message: a.Message,
		})
		if err != nil {
			return helper.MapDBError(err, "worker: create alert", nil, nil)
		}
	}
	return nil
}

type appResolver struct {
	q   *db.Queries
	ids map[string]string
}

func (r appResolver) resolve(ctx context.Context, name string) (string, error) {
	if id, ok := r.ids[name]; ok {
		return id, nil
	}
	row, err := r.q.GetAppByName(ctx, name)
	if err != nil {
		return "", helper.MapDBError(err, "worker: resolve app", fmt.Errorf("%w: %q", ErrUnknownApp, name), nil)
	}
	r.ids[name] = row.ID
	return row.ID, nil
}
