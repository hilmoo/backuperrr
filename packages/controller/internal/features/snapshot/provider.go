package snapshot

import (
	"database/sql"

	"proto/services/controller/v1/controllerv1connect"

	"backuperrr/controller/internal/x/validx"
)

type Deps struct {
	DB       *sql.DB
	Validate *validx.Validator
}

type Bundle struct {
	Handler controllerv1connect.SnapshotServiceHandler
}

func Provide(d Deps) Bundle {
	return Bundle{Handler: NewHandler(NewService(NewSQLiteRepository(d.DB)), d.Validate)}
}
