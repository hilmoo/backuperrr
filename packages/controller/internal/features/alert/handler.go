package alert

import (
	"context"

	modelsv1 "proto/models/v1"
	controllerv1 "proto/services/controller/v1"
	"proto/services/controller/v1/controllerv1connect"

	"backuperrr/controller/internal/x/connectx"
	"backuperrr/controller/internal/x/validx"
)

type connectHandler struct {
	controllerv1connect.UnimplementedAlertServiceHandler

	svc      Service
	validate *validx.Validator
}

var _ controllerv1connect.AlertServiceHandler = (*connectHandler)(nil)

func NewHandler(svc Service, validate *validx.Validator) controllerv1connect.AlertServiceHandler {
	return &connectHandler{svc: svc, validate: validate}
}

func (h *connectHandler) AlertList(
	ctx context.Context,
	req *controllerv1.AlertListRequest,
) (*controllerv1.AlertListResponse, error) {
	if errH := h.validate.ValidatePayload(req); errH != nil {
		return nil, connectx.ConnectError(ctx, errH)
	}
	alerts, err := h.svc.List(ctx, ListInput{OpenOnly: req.GetOpenOnly(), AgentID: req.AgentId})
	if err != nil {
		return nil, toConnectError(ctx, err)
	}
	data := make([]*modelsv1.AlertModelBase, 0, len(alerts))
	for _, a := range alerts {
		data = append(data, toProtoAlert(a))
	}
	return &controllerv1.AlertListResponse{Data: data}, nil
}

func (h *connectHandler) AlertResolve(
	ctx context.Context,
	req *controllerv1.AlertResolveRequest,
) (*controllerv1.AlertResolveResponse, error) {
	if errH := h.validate.ValidatePayload(req); errH != nil {
		return nil, connectx.ConnectError(ctx, errH)
	}
	if err := h.svc.Resolve(ctx, req.GetAlertId()); err != nil {
		return nil, toConnectError(ctx, err)
	}
	return &controllerv1.AlertResolveResponse{}, nil
}
