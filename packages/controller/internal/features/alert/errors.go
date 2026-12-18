package alert

import (
	"context"
	"errors"

	"backuperrr/controller/internal/x/connectx"
)

var ErrAlertNotFound = errors.New("open alert not found")

func toConnectError(ctx context.Context, err error) error {
	return connectx.ConnectError(ctx, toAppError(err))
}

func toAppError(err error) *connectx.Error {
	if errors.Is(err, ErrAlertNotFound) {
		return connectx.NotFound().WithID("ALERT_NOT_FOUND").
			WithReason(ErrAlertNotFound.Error()).WithCause(err).WithDebug(err.Error())
	}
	return connectx.InternalFailure().WithReason("internal error").WithCause(err).WithDebug(err.Error())
}
