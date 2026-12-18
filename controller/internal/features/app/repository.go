package app

import (
	"context"
	"database/sql"
	"time"

	"github.com/google/uuid"

	db "backuperrr/controller/internal/db/sqlc"
	"backuperrr/controller/internal/helper"
	"backuperrr/controller/internal/x/timex"
)

type Repository interface {
	Create(ctx context.Context, in CreateInput) (App, error)
	List(ctx context.Context) ([]App, error)
	UpdatePolicy(ctx context.Context, appID string, in PolicyInput) (App, error)
	QueueRunNow(ctx context.Context, appID string) error
}

type sqliteRepo struct {
	conn *sql.DB
	q    *db.Queries
}

func NewSQLiteRepository(conn *sql.DB) Repository {
	return &sqliteRepo{conn: conn, q: db.New(conn)}
}

func (r *sqliteRepo) Create(ctx context.Context, in CreateInput) (App, error) {
	return helper.WithTx(ctx, r.conn, r.q, func(q *db.Queries) (App, error) {
		appID, err := uuid.NewV7()
		if err != nil {
			return App{}, err
		}
		_, err = q.CreateApp(ctx, db.CreateAppParams{ID: appID.String(), Name: in.Name, TokenHash: in.TokenHash})
		if err != nil {
			return App{}, helper.MapDBError(err, "app: create app", nil, ErrAppAlreadyExists)
		}
		if err = createPolicy(
			ctx,
			q,
			appID.String(),
			1,
			PolicyInput{Schedule: in.Schedule, MaxAge: in.MaxAge},
		); err != nil {
			return App{}, err
		}
		return getApp(ctx, q, appID.String())
	})
}

func (r *sqliteRepo) List(ctx context.Context) ([]App, error) {
	rows, err := r.q.ListAppsWithPolicy(ctx)
	if err != nil {
		return nil, helper.MapDBError(err, "app: list apps", nil, nil)
	}
	apps := make([]App, 0, len(rows))
	for _, row := range rows {
		apps = append(apps, App{
			ID:           row.ID,
			Name:         row.Name,
			AgentVersion: row.AgentVersion,
			LastSyncAt:   timex.FromUnixPtr(row.LastSyncAt),
			CreatedAt:    timex.FromUnix(row.CreatedAt),
			Policy: Policy{
				Version:  row.PolicyVersion,
				Schedule: row.Schedule,
				MaxAge:   time.Duration(row.MaxAgeSeconds) * time.Second,
			},
		})
	}
	return apps, nil
}

func (r *sqliteRepo) UpdatePolicy(ctx context.Context, appID string, in PolicyInput) (App, error) {
	return helper.WithTx(ctx, r.conn, r.q, func(q *db.Queries) (App, error) {
		current, err := q.GetLatestPolicy(ctx, appID)
		if err != nil {
			return App{}, helper.MapDBError(err, "app: get policy", ErrAppNotFound, nil)
		}
		if err = createPolicy(ctx, q, appID, current.Version+1, in); err != nil {
			return App{}, err
		}
		return getApp(ctx, q, appID)
	})
}

func (r *sqliteRepo) QueueRunNow(ctx context.Context, appID string) error {
	id, err := uuid.NewV7()
	if err != nil {
		return err
	}
	err = r.q.CreateCommand(ctx, db.CreateCommandParams{ID: id.String(), AppID: appID, Type: commandRunNow})
	return helper.MapDBError(err, "app: queue run_now", nil, nil)
}

const commandRunNow = "run_now"

func createPolicy(ctx context.Context, q *db.Queries, appID string, version int64, in PolicyInput) error {
	id, err := uuid.NewV7()
	if err != nil {
		return err
	}
	err = q.CreatePolicy(ctx, db.CreatePolicyParams{
		ID:            id.String(),
		AppID:         appID,
		Version:       version,
		Schedule:      in.Schedule,
		MaxAgeSeconds: int64(in.MaxAge / time.Second),
	})
	return helper.MapDBError(err, "app: create policy", nil, nil)
}

func getApp(ctx context.Context, q *db.Queries, appID string) (App, error) {
	row, err := q.GetAppWithPolicy(ctx, appID)
	if err != nil {
		return App{}, helper.MapDBError(err, "app: get app", ErrAppNotFound, nil)
	}
	return App{
		ID:           row.ID,
		Name:         row.Name,
		AgentVersion: row.AgentVersion,
		LastSyncAt:   timex.FromUnixPtr(row.LastSyncAt),
		CreatedAt:    timex.FromUnix(row.CreatedAt),
		Policy: Policy{
			Version:  row.PolicyVersion,
			Schedule: row.Schedule,
			MaxAge:   time.Duration(row.MaxAgeSeconds) * time.Second,
		},
	}, nil
}
