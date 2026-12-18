package system

import (
	"database/sql"

	"proto/services/controller/v1/controllerv1connect"
)

type Deps struct {
	DB       *sql.DB
	Notifier Notifier
	Settings Settings
}

type Bundle struct {
	Handler controllerv1connect.SystemServiceHandler
}

func Provide(d Deps) Bundle {
	return Bundle{Handler: NewHandler(NewService(NewSQLiteRepository(d.DB), d.Notifier, d.Settings))}
}
