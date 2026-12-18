package run

import (
	"context"
	"errors"

	"backuperrr/controller/internal/x/connectx"
)

var ErrRunNotFound = errors.New("run not found")

func toConnectError(ctx context.Context, err error) error {
	return connectx.ConnectError(ctx, toAppError(err))
}

func toAppError(err error) *connectx.Error {
	if errors.Is(err, ErrRunNotFound) {
		return connectx.NotFound().WithID("RUN_NOT_FOUND").
			WithReason(ErrRunNotFound.Error()).WithCause(err).WithDebug(err.Error())
	}
	return connectx.InternalFailure().WithReason("internal error").WithCause(err).WithDebug(err.Error())
}
