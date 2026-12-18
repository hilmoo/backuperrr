package run

import (
	"context"

	modelsv1 "proto/models/v1"
	controllerv1 "proto/services/controller/v1"
	"proto/services/controller/v1/controllerv1connect"

	"backuperrr/controller/internal/x/connectx"
	"backuperrr/controller/internal/x/enumx"
	"backuperrr/controller/internal/x/validx"
)

type connectHandler struct {
	controllerv1connect.UnimplementedRunServiceHandler

	svc      Service
	validate *validx.Validator
}

var _ controllerv1connect.RunServiceHandler = (*connectHandler)(nil)

func NewHandler(svc Service, validate *validx.Validator) controllerv1connect.RunServiceHandler {
	return &connectHandler{svc: svc, validate: validate}
}

func (h *connectHandler) RunList(
	ctx context.Context,
	req *controllerv1.RunListRequest,
) (*controllerv1.RunListResponse, error) {
	if errH := h.validate.ValidatePayload(req); errH != nil {
		return nil, connectx.ConnectError(ctx, errH)
	}
	var kind *string
	if req.Kind != nil {
		kind = new(enumx.ToDB(req.GetKind().String(), kindPrefix))
	}
	runs, err := h.svc.List(ctx, ListInput{AgentID: req.GetAgentId(), Kind: kind, Limit: int(req.GetLimit())})
	if err != nil {
		return nil, toConnectError(ctx, err)
	}
	data := make([]*modelsv1.RunModelBase, 0, len(runs))
	for _, r := range runs {
		data = append(data, toProtoRun(r))
	}
	return &controllerv1.RunListResponse{Data: data}, nil
}

func (h *connectHandler) RunGet(
	ctx context.Context,
	req *controllerv1.RunGetRequest,
) (*controllerv1.RunGetResponse, error) {
	if errH := h.validate.ValidatePayload(req); errH != nil {
		return nil, connectx.ConnectError(ctx, errH)
	}
	r, err := h.svc.Get(ctx, req.GetRunId())
	if err != nil {
		return nil, toConnectError(ctx, err)
	}
	return &controllerv1.RunGetResponse{Data: toProtoRun(r)}, nil
}
