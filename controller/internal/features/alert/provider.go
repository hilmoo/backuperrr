package alert

import (
	"database/sql"

	"proto/services/controller/v1/controllerv1connect"
)

type Deps struct {
	DB *sql.DB
}

type Bundle struct {
	Handler controllerv1connect.AlertServiceHandler
}

func Provide(d Deps) Bundle {
	return Bundle{Handler: NewHandler(NewService(NewSQLiteRepository(d.DB)))}
}
