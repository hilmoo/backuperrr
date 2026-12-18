package auth

import (
	"proto/services/controller/v1/controllerv1connect"

	"backuperrr/controller/internal/helper"
)

//nolint:gochecknoglobals // static policy table
var Access = helper.AccessPolicy{
	controllerv1connect.AuthServiceAuthLoginProcedure: helper.AccessPublic,
}
