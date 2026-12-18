package app

import (
	"context"
	"errors"

	"backuperrr/controller/internal/x/connectx"
)

var (
	ErrAppNotFound      = errors.New("app not found")
	ErrAppAlreadyExists = errors.New("app already exists")
	ErrInvalidSchedule  = errors.New("invalid cron schedule")
	ErrInvalidAppName   = errors.New("invalid app name")
	ErrInvalidMaxAge    = errors.New("max age must be positive")
)

func toConnectError(ctx context.Context, err error) error {
	return connectx.ConnectError(ctx, toAppError(err))
}

func toAppError(err error) *connectx.Error {
	switch {
	case errors.Is(err, ErrAppNotFound):
		return connectx.NotFound().WithID("APP_NOT_FOUND").
			WithReason("app not found").WithCause(err).WithDebug(err.Error())
	case errors.Is(err, ErrAppAlreadyExists):
		return connectx.Conflict().WithID("APP_ALREADY_EXISTS").
			WithReason("an app with this name or token already exists").WithCause(err).WithDebug(err.Error())
	case errors.Is(err, ErrInvalidSchedule), errors.Is(err, ErrInvalidAppName), errors.Is(err, ErrInvalidMaxAge):
		return connectx.BadRequest().WithID("APP_INVALID_INPUT").
			WithReason(err.Error()).WithCause(err).WithDebug(err.Error())
	}
	return connectx.InternalFailure().WithReason("internal error").WithCause(err).WithDebug(err.Error())
}
