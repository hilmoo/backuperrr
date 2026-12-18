package auth

import (
	"proto/services/core/v1/corev1connect"

	"backuperrr-core/internal/helper"
)

//nolint:gochecknoglobals // static policy table
var Access = helper.AccessPolicy{
	corev1connect.AuthServiceAuthLoginProcedure:    helper.AccessPublic,
	corev1connect.AuthServiceAuthRegisterProcedure: helper.AccessPublic,
}
