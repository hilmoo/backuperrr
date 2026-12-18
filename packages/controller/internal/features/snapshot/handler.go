package snapshot

import (
	"context"

	modelsv1 "proto/models/v1"
	controllerv1 "proto/services/controller/v1"
	"proto/services/controller/v1/controllerv1connect"

	"backuperrr/controller/internal/x/connectx"
	"backuperrr/controller/internal/x/validx"
)

type connectHandler struct {
	controllerv1connect.UnimplementedSnapshotServiceHandler

	svc      Service
	validate *validx.Validator
}

var _ controllerv1connect.SnapshotServiceHandler = (*connectHandler)(nil)

func NewHandler(svc Service, validate *validx.Validator) controllerv1connect.SnapshotServiceHandler {
	return &connectHandler{svc: svc, validate: validate}
}

func (h *connectHandler) SnapshotList(
	ctx context.Context,
	req *controllerv1.SnapshotListRequest,
) (*controllerv1.SnapshotListResponse, error) {
	if errH := h.validate.ValidatePayload(req); errH != nil {
		return nil, connectx.ConnectError(ctx, errH)
	}
	snaps, err := h.svc.List(ctx, req.GetAgentId(), int(req.GetLimit()))
	if err != nil {
		return nil, toConnectError(ctx, err)
	}
	data := make([]*modelsv1.SnapshotModelBase, 0, len(snaps))
	for _, s := range snaps {
		data = append(data, toProtoSnapshot(s))
	}
	return &controllerv1.SnapshotListResponse{Data: data}, nil
}
