package helper

import (
	"database/sql"
	"log/slog"

	"backuperrr/controller/internal/config"
	db "backuperrr/controller/internal/db/sqlc"
	"backuperrr/controller/internal/notify"
	"backuperrr/controller/internal/x/validx"
)

type HandlerParams struct {
	Validate *validx.Validator
	DB       *sql.DB
	Queries  *db.Queries
	Config   config.Config
	Logger   *slog.Logger
	Notifier *notify.Notifier
}
