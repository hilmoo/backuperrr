package agent

import (
	"context"

	agentv1 "proto/services/agent/v1"
	"proto/services/agent/v1/agentv1connect"

	"backuperrr/controller/internal/helper"
	"backuperrr/controller/internal/x/connectx"
	"backuperrr/controller/internal/x/validx"
)

type connectHandler struct {
	agentv1connect.UnimplementedAgentServiceHandler

	svc      Service
	validate *validx.Validator
}

var _ agentv1connect.AgentServiceHandler = (*connectHandler)(nil)

func NewHandler(svc Service, validate *validx.Validator) agentv1connect.AgentServiceHandler {
	return &connectHandler{svc: svc, validate: validate}
}

func (h *connectHandler) AgentSync(
	ctx context.Context,
	req *agentv1.AgentSyncRequest,
) (*agentv1.AgentSyncResponse, error) {
	appID, errH := helper.AgentAppIDFromContext(ctx)
	if errH != nil {
		return nil, connectx.ConnectError(ctx, errH)
	}
	if errH = h.validate.ValidatePayload(req); errH != nil {
		return nil, connectx.ConnectError(ctx, errH)
	}
	res, err := h.svc.Sync(ctx, appID, fromProtoSync(req))
	if err != nil {
		return nil, toConnectError(ctx, err)
	}
	return &agentv1.AgentSyncResponse{Data: toProtoSync(res)}, nil
}
