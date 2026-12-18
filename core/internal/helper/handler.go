package helper

import (
	"log/slog"

	"backuperrr-core/internal/config"
	db "backuperrr-core/internal/db/sqlc"
	"backuperrr-core/internal/x/connectx"
	"backuperrr-core/internal/x/validx"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
)

type HandlerParams struct {
	Validate *validx.Validator
	Pool     *pgxpool.Pool
	Queries  *db.Queries
	Config   config.Config
	Logger   *slog.Logger
}

func StrToUUIDHTTP(s string) (uuid.UUID, *connectx.Error) {
	uuid, err := uuid.Parse(s)
	if err != nil {
		return uuid, connectx.BadRequest().WithReasonf("invalid id: %s", s)
	}
	return uuid, nil
}
