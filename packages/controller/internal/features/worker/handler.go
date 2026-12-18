package worker

import (
	"context"

	workerv1 "proto/services/worker/v1"
	"proto/services/worker/v1/workerv1connect"

	"backuperrr/controller/internal/x/connectx"
	"backuperrr/controller/internal/x/validx"
)

type connectHandler struct {
	workerv1connect.UnimplementedWorkerServiceHandler

	svc      Service
	validate *validx.Validator
}

var _ workerv1connect.WorkerServiceHandler = (*connectHandler)(nil)

func NewHandler(svc Service, validate *validx.Validator) workerv1connect.WorkerServiceHandler {
	return &connectHandler{svc: svc, validate: validate}
}

func (h *connectHandler) WorkerSync(
	ctx context.Context,
	req *workerv1.WorkerSyncRequest,
) (*workerv1.WorkerSyncResponse, error) {
	if errH := h.validate.ValidatePayload(req); errH != nil {
		return nil, connectx.ConnectError(ctx, errH)
	}
	res, err := h.svc.Sync(ctx, fromProtoSync(req))
	if err != nil {
		return nil, toConnectError(ctx, err)
	}
	return &workerv1.WorkerSyncResponse{Data: toProtoSync(res)}, nil
}
