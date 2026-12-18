package agentsync

import (
	"context"
	"errors"

	"backuperrr/controller/internal/x/connectx"
)

var (
	ErrAgentNotFound = errors.New("agent not found")
	ErrAgentDisabled = errors.New("agent is disabled")
	ErrKeyMismatch   = errors.New(
		"agent already enrolled with a different key; reset enrollment for this agent in the UI",
	)
	ErrInvalidKey     = errors.New("invalid public key")
	ErrInvalidReport  = errors.New("invalid report")
	ErrNotEnrolledYet = errors.New("agent has not enrolled")
)

func toConnectError(ctx context.Context, err error) error {
	return connectx.ConnectError(ctx, toAppError(err))
}

func toAppError(err error) *connectx.Error {
	switch {
	case errors.Is(err, ErrAgentNotFound):
		return connectx.Unauthorized().WithID("AGENT_NOT_FOUND").
			WithReason("unknown agent").WithCause(err).WithDebug(err.Error())
	case errors.Is(err, ErrAgentDisabled):
		return connectx.Forbidden().WithID("AGENT_DISABLED").
			WithReason(ErrAgentDisabled.Error()).WithCause(err).WithDebug(err.Error())
	case errors.Is(err, ErrKeyMismatch), errors.Is(err, ErrNotEnrolledYet):
		return connectx.Conflict().WithID("AGENT_ENROLLMENT").
			WithReason(err.Error()).WithCause(err).WithDebug(err.Error())
	case errors.Is(err, ErrInvalidKey), errors.Is(err, ErrInvalidReport):
		return connectx.BadRequest().WithID("AGENT_INVALID_INPUT").
			WithReason(err.Error()).WithCause(err).WithDebug(err.Error())
	}
	return connectx.InternalFailure().WithReason("internal error").WithCause(err).WithDebug(err.Error())
}
