package helper

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"

	db "backuperrr/controller/internal/db/sqlc"
)

// AlertSource names the part of the system that observed a condition.
type AlertSource string

const (
	AlertSourceController AlertSource = "controller"
	AlertSourceWorker     AlertSource = "worker"
	AlertSourceAgent      AlertSource = "agent"
)

// AlertKey identifies the single open alert for a condition. AgentID is nil for system-wide
// alerts.
type AlertKey struct {
	AgentID *string
	Kind    string
}

// OpenAlert records that the condition holds: it bumps the open alert for key, or opens one.
// Call it inside the caller's transaction.
func OpenAlert(
	ctx context.Context,
	q *db.Queries,
	key AlertKey,
	source AlertSource,
	message string,
	now time.Time,
) error {
	open, err := q.GetOpenAlert(ctx, db.GetOpenAlertParams{AgentID: key.AgentID, Kind: key.Kind})
	switch {
	case err == nil:
		err = q.BumpAlert(ctx, db.BumpAlertParams{Now: now.Unix(), Message: message, ID: open.ID})
		return MapDBError(err, "alert: bump", nil, nil)
	case !errors.Is(err, sql.ErrNoRows):
		return fmt.Errorf("alert: get open: %w", err)
	}
	id, err := uuid.NewV7()
	if err != nil {
		return err
	}
	err = q.CreateAlert(ctx, db.CreateAlertParams{
		ID:      id.String(),
		AgentID: key.AgentID,
		Source:  string(source),
		Kind:    key.Kind,
		Message: message,
		Now:     now.Unix(),
	})
	return MapDBError(err, "alert: create", nil, nil)
}

// ResolveAlert marks the open alert for key resolved, if there is one. Call it inside the
// caller's transaction.
func ResolveAlert(ctx context.Context, q *db.Queries, key AlertKey, now time.Time) error {
	resolvedAt := now.Unix()
	err := q.ResolveOpenAlert(ctx, db.ResolveOpenAlertParams{Now: &resolvedAt, AgentID: key.AgentID, Kind: key.Kind})
	return MapDBError(err, "alert: resolve", nil, nil)
}
