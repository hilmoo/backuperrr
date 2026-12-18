package worker

import (
	"database/sql"

	"proto/services/worker/v1/workerv1connect"

	"backuperrr/controller/internal/x/validx"
)

type Deps struct {
	DB       *sql.DB
	Validate *validx.Validator
}

type Bundle struct {
	Handler workerv1connect.WorkerServiceHandler
}

func Provide(d Deps) Bundle {
	return Bundle{Handler: NewHandler(NewService(NewSQLiteRepository(d.DB)), d.Validate)}
}
