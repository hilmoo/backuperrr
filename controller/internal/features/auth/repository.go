package auth

import (
	"context"
	"database/sql"
	"time"

	"github.com/google/uuid"

	db "backuperrr/controller/internal/db/sqlc"
	"backuperrr/controller/internal/helper"
)

type Repository interface {
	CreateSession(ctx context.Context, s newSession) (Session, error)
	FindSession(ctx context.Context, tokenHash string, now time.Time) (Session, error)
	DeleteSessionByTokenHash(ctx context.Context, tokenHash string) error
}

type sqliteRepo struct {
	q *db.Queries
}

func NewSQLiteRepository(conn *sql.DB) Repository {
	return &sqliteRepo{q: db.New(conn)}
}

func (r *sqliteRepo) CreateSession(ctx context.Context, s newSession) (Session, error) {
	id, err := uuid.NewV7()
	if err != nil {
		return Session{}, err
	}
	err = r.q.CreateSession(ctx, db.CreateSessionParams{
		ID:        id.String(),
		TokenHash: s.TokenHash,
		ExpiresAt: s.ExpiresAt.Unix(),
		IpAddress: s.Meta.IPAddress,
		UserAgent: s.Meta.UserAgent,
	})
	if err != nil {
		return Session{}, helper.MapDBError(err, "auth: create session", nil, nil)
	}
	return Session{ExpiresAt: s.ExpiresAt, CreatedAt: s.CreatedAt}, nil
}

func (r *sqliteRepo) FindSession(ctx context.Context, tokenHash string, now time.Time) (Session, error) {
	row, err := r.q.GetSessionByTokenHash(ctx, db.GetSessionByTokenHashParams{TokenHash: tokenHash, Now: now.Unix()})
	if err != nil {
		return Session{}, helper.MapDBError(err, "auth: find session", ErrSessionNotFound, nil)
	}
	return Session{ExpiresAt: time.Unix(row.ExpiresAt, 0), CreatedAt: time.Unix(row.CreatedAt, 0)}, nil
}

func (r *sqliteRepo) DeleteSessionByTokenHash(ctx context.Context, tokenHash string) error {
	return helper.MapDBError(r.q.DeleteSessionByTokenHash(ctx, tokenHash), "auth: delete session", nil, nil)
}
