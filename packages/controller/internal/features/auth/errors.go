package auth

import (
	"context"
	"errors"

	"backuperrr/controller/internal/x/connectx"
)

var (
	ErrInvalidCredentials = errors.New("invalid credentials")
	ErrSessionNotFound    = errors.New("session not found")
	ErrTooManyAttempts    = errors.New("too many failed logins")
)

func toConnectError(ctx context.Context, err error) error {
	return connectx.ConnectError(ctx, toAppError(err))
}

func toAppError(err error) *connectx.Error {
	switch {
	case errors.Is(err, ErrInvalidCredentials):
		return connectx.Unauthorized().WithID("AUTH_INVALID_CREDENTIALS").
			WithReason("invalid password").WithCause(err).WithDebug(err.Error())
	case errors.Is(err, ErrTooManyAttempts):
		return connectx.TooManyRequests().WithID("AUTH_TOO_MANY_ATTEMPTS").
			WithReason("too many failed logins; try again in a minute").WithCause(err).WithDebug(err.Error())
	case errors.Is(err, ErrSessionNotFound):
		return connectx.Unauthorized().WithID("AUTH_SESSION_NOT_FOUND").
			WithReason("authentication required").WithCause(err).WithDebug(err.Error())
	}
	return connectx.InternalFailure().WithReason("internal error").WithCause(err).WithDebug(err.Error())
}
