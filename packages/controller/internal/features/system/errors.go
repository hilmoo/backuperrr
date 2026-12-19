package system

import (
	"context"
	"errors"

	"backuperrr/controller/internal/x/connectx"
)

var (
	ErrNoNotifier       = errors.New("no notification channel is configured")
	ErrNotificationSend = errors.New("test notification failed")
)

func toConnectError(ctx context.Context, err error) error {
	return connectx.ConnectError(ctx, toAppError(err))
}

func toAppError(err error) *connectx.Error {
	switch {
	case errors.Is(err, ErrNoNotifier):
		return connectx.Conflict().WithID("SYSTEM_NO_NOTIFIER").
			WithReason(ErrNoNotifier.Error()).WithCause(err).WithDebug(err.Error())
	case errors.Is(err, ErrNotificationSend):
		return connectx.InternalFailure().WithID("SYSTEM_NOTIFY_FAILED").
			WithReason("test notification failed; see the controller log").WithCause(err).WithDebug(err.Error())
	}
	return connectx.InternalFailure().WithReason("internal error").WithCause(err).WithDebug(err.Error())
}
