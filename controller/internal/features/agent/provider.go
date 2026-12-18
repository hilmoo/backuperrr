package agent

import (
	"database/sql"

	"proto/services/agent/v1/agentv1connect"

	"backuperrr/controller/internal/x/validx"
)

type Deps struct {
	DB       *sql.DB
	Validate *validx.Validator
}

type Bundle struct {
	Handler agentv1connect.AgentServiceHandler
	Svc     Service
}

func Provide(d Deps) Bundle {
	svc := NewService(NewSQLiteRepository(d.DB))
	return Bundle{Handler: NewHandler(svc, d.Validate), Svc: svc}
}
