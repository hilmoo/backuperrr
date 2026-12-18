package agent

import (
	"context"
	"errors"

	"backuperrr/controller/internal/x/connectx"
)

var (
	ErrAgentNotFound       = errors.New("agent not found")
	ErrAgentAlreadyExists  = errors.New("an agent with this name already exists")
	ErrInvalidSchedule     = errors.New("invalid cron schedule")
	ErrInvalidAgentName    = errors.New("invalid agent name")
	ErrInvalidMaxAge       = errors.New("max age must be positive")
	ErrInvalidRetention    = errors.New("retention requests must not be negative")
	ErrAgentDisabled       = errors.New("agent is disabled")
	ErrAgentNotDisabled    = errors.New("disable the agent before deleting it")
	ErrAgentNotReady       = errors.New("agent has no credentials yet")
	ErrSnapshotNotFound    = errors.New("snapshot not found for this agent")
	ErrRecoveryKitNotFound = errors.New("no recovery kit yet; the worker has not provisioned this agent")
)

func toConnectError(ctx context.Context, err error) error {
	return connectx.ConnectError(ctx, toAppError(err))
}

func toAppError(err error) *connectx.Error {
	switch {
	case errors.Is(err, ErrAgentNotFound), errors.Is(err, ErrSnapshotNotFound), errors.Is(err, ErrRecoveryKitNotFound):
		return connectx.NotFound().WithID("AGENT_NOT_FOUND").
			WithReason(rootReason(err)).WithCause(err).WithDebug(err.Error())
	case errors.Is(err, ErrAgentAlreadyExists):
		return connectx.Conflict().WithID("AGENT_ALREADY_EXISTS").
			WithReason(ErrAgentAlreadyExists.Error()).WithCause(err).WithDebug(err.Error())
	case errors.Is(err, ErrAgentDisabled), errors.Is(err, ErrAgentNotDisabled), errors.Is(err, ErrAgentNotReady):
		return connectx.Conflict().WithID("AGENT_WRONG_STATE").
			WithReason(rootReason(err)).WithCause(err).WithDebug(err.Error())
	case errors.Is(err, ErrInvalidSchedule), errors.Is(err, ErrInvalidAgentName),
		errors.Is(err, ErrInvalidMaxAge), errors.Is(err, ErrInvalidRetention):
		return connectx.BadRequest().WithID("AGENT_INVALID_INPUT").
			WithReason(err.Error()).WithCause(err).WithDebug(err.Error())
	}
	return connectx.InternalFailure().WithReason("internal error").WithCause(err).WithDebug(err.Error())
}

func rootReason(err error) string {
	for _, sentinel := range []error{
		ErrAgentNotFound, ErrSnapshotNotFound, ErrRecoveryKitNotFound,
		ErrAgentDisabled, ErrAgentNotDisabled, ErrAgentNotReady,
	} {
		if errors.Is(err, sentinel) {
			return sentinel.Error()
		}
	}
	return err.Error()
}
