package alert

import (
	"context"
	"database/sql"

	db "backuperrr/controller/internal/db/sqlc"
	"backuperrr/controller/internal/helper"
	"backuperrr/controller/internal/x/timex"
)

type Repository interface {
	FindOpen(ctx context.Context) ([]Alert, error)
}

type sqliteRepo struct {
	q *db.Queries
}

func NewSQLiteRepository(conn *sql.DB) Repository {
	return &sqliteRepo{q: db.New(conn)}
}

func (r *sqliteRepo) FindOpen(ctx context.Context) ([]Alert, error) {
	rows, err := r.q.ListOpenAlerts(ctx)
	if err != nil {
		return nil, helper.MapDBError(err, "alert: list open alerts", nil, nil)
	}
	alerts := make([]Alert, 0, len(rows))
	for _, row := range rows {
		alerts = append(alerts, Alert{
			ID:         row.ID,
			AppID:      row.AppID,
			Source:     row.Source,
			Kind:       row.Kind,
			Message:    row.Message,
			ResolvedAt: timex.FromUnixPtr(row.ResolvedAt),
			CreatedAt:  timex.FromUnix(row.CreatedAt),
		})
	}
	return alerts, nil
}
