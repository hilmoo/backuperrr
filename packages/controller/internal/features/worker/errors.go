package worker

import (
	"context"
	"errors"

	"backuperrr/controller/internal/x/connectx"
)

var ErrInvalidReport = errors.New("invalid report")

func toConnectError(ctx context.Context, err error) error {
	return connectx.ConnectError(ctx, toAppError(err))
}

func toAppError(err error) *connectx.Error {
	if errors.Is(err, ErrInvalidReport) {
		return connectx.BadRequest().WithID("WORKER_INVALID_REPORT").
			WithReason(err.Error()).WithCause(err).WithDebug(err.Error())
	}
	return connectx.InternalFailure().WithReason("internal error").WithCause(err).WithDebug(err.Error())
}
