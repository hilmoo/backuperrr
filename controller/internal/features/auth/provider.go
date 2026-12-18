package auth

import (
	"database/sql"

	"proto/services/controller/v1/controllerv1connect"

	"backuperrr/controller/internal/x/validx"
)

type Deps struct {
	DB            *sql.DB
	Validate      *validx.Validator
	Secret        string
	AdminPassword string
	IsProd        bool
}

type Bundle struct {
	Handler controllerv1connect.AuthServiceHandler
	Svc     Service
}

func Provide(d Deps) Bundle {
	repo := NewSQLiteRepository(d.DB)
	svc := NewService(repo, d.Secret, d.AdminPassword)
	return Bundle{Handler: NewHandler(svc, d.Validate, d.IsProd), Svc: svc}
}
