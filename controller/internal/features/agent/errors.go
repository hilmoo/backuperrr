package agent

import (
	"context"
	"errors"

	"backuperrr/controller/internal/x/connectx"
)

var (
	ErrAppNotFound   = errors.New("app not found")
	ErrAppMismatch   = errors.New("app name does not match the agent token")
	ErrInvalidReport = errors.New("invalid run report")
)

func toConnectError(ctx context.Context, err error) error {
	return connectx.ConnectError(ctx, toAppError(err))
}

func toAppError(err error) *connectx.Error {
	switch {
	case errors.Is(err, ErrAppNotFound):
		return connectx.Unauthorized().WithID("AGENT_APP_NOT_FOUND").
			WithReason("unknown agent").WithCause(err).WithDebug(err.Error())
	case errors.Is(err, ErrAppMismatch):
		return connectx.Forbidden().WithID("AGENT_APP_MISMATCH").
			WithReason(ErrAppMismatch.Error()).WithCause(err).WithDebug(err.Error())
	case errors.Is(err, ErrInvalidReport):
		return connectx.BadRequest().WithID("AGENT_INVALID_REPORT").
			WithReason(err.Error()).WithCause(err).WithDebug(err.Error())
	}
	return connectx.InternalFailure().WithReason("internal error").WithCause(err).WithDebug(err.Error())
}
