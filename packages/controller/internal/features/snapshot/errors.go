package snapshot

import (
	"context"

	"backuperrr/controller/internal/x/connectx"
)

func toConnectError(ctx context.Context, err error) error {
	return connectx.ConnectError(ctx,
		connectx.InternalFailure().WithReason("internal error").WithCause(err).WithDebug(err.Error()))
}
