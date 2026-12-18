package alert

import (
	"context"
	"database/sql"
	"time"

	db "backuperrr/controller/internal/db/sqlc"
	"backuperrr/controller/internal/helper"
	"backuperrr/controller/internal/x/timex"
)

type Repository interface {
	List(ctx context.Context, in ListInput) ([]Alert, error)
	Resolve(ctx context.Context, alertID string, now time.Time) error
}

type sqliteRepo struct {
	q *db.Queries
}

func NewSQLiteRepository(conn *sql.DB) Repository {
	return &sqliteRepo{q: db.New(conn)}
}

func (r *sqliteRepo) List(ctx context.Context, in ListInput) ([]Alert, error) {
	rows, err := r.q.ListAlerts(ctx, db.ListAlertsParams{OpenOnly: in.OpenOnly, AgentID: in.AgentID})
	if err != nil {
		return nil, helper.MapDBError(err, "alert: list", nil, nil)
	}
	alerts := make([]Alert, 0, len(rows))
	for _, row := range rows {
		alerts = append(alerts, Alert{
			ID:         row.ID,
			AgentID:    row.AgentID,
			AgentName:  row.AgentName,
			Source:     row.Source,
			Kind:       row.Kind,
			Message:    row.Message,
			Count:      row.Count,
			LastSeenAt: timex.FromUnix(row.LastSeenAt),
			ResolvedAt: timex.FromUnixPtr(row.ResolvedAt),
			CreatedAt:  timex.FromUnix(row.CreatedAt),
		})
	}
	return alerts, nil
}

func (r *sqliteRepo) Resolve(ctx context.Context, alertID string, now time.Time) error {
	n, err := r.q.ResolveAlertByID(ctx, db.ResolveAlertByIDParams{Now: new(now.Unix()), ID: alertID})
	if err != nil {
		return helper.MapDBError(err, "alert: resolve", nil, nil)
	}
	if n == 0 {
		return ErrAlertNotFound
	}
	return nil
}
