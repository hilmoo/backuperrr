package command

import (
	"context"

	modelsv1 "proto/models/v1"
	controllerv1 "proto/services/controller/v1"
	"proto/services/controller/v1/controllerv1connect"

	"backuperrr/controller/internal/x/connectx"
	"backuperrr/controller/internal/x/validx"
)

type connectHandler struct {
	controllerv1connect.UnimplementedCommandServiceHandler

	svc      Service
	validate *validx.Validator
}

var _ controllerv1connect.CommandServiceHandler = (*connectHandler)(nil)

func NewHandler(svc Service, validate *validx.Validator) controllerv1connect.CommandServiceHandler {
	return &connectHandler{svc: svc, validate: validate}
}

func (h *connectHandler) CommandList(
	ctx context.Context,
	req *controllerv1.CommandListRequest,
) (*controllerv1.CommandListResponse, error) {
	if errH := h.validate.ValidatePayload(req); errH != nil {
		return nil, connectx.ConnectError(ctx, errH)
	}
	cmds, err := h.svc.List(ctx, req.GetAgentId(), int(req.GetLimit()))
	if err != nil {
		return nil, toConnectError(ctx, err)
	}
	data := make([]*modelsv1.CommandModelBase, 0, len(cmds))
	for _, c := range cmds {
		data = append(data, toProtoCommand(c))
	}
	return &controllerv1.CommandListResponse{Data: data}, nil
}
