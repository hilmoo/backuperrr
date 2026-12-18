package alert

import (
	"context"

	modelsv1 "proto/models/v1"
	controllerv1 "proto/services/controller/v1"
	"proto/services/controller/v1/controllerv1connect"
)

type connectHandler struct {
	controllerv1connect.UnimplementedAlertServiceHandler

	svc Service
}

var _ controllerv1connect.AlertServiceHandler = (*connectHandler)(nil)

func NewHandler(svc Service) controllerv1connect.AlertServiceHandler {
	return &connectHandler{svc: svc}
}

func (h *connectHandler) AlertList(
	ctx context.Context,
	_ *controllerv1.AlertListRequest,
) (*controllerv1.AlertListResponse, error) {
	alerts, err := h.svc.ListOpen(ctx)
	if err != nil {
		return nil, toConnectError(ctx, err)
	}
	data := make([]*modelsv1.AlertModelBase, 0, len(alerts))
	for _, a := range alerts {
		data = append(data, toProtoAlert(a))
	}
	return &controllerv1.AlertListResponse{Data: data}, nil
}
