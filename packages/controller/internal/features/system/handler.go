package system

import (
	"context"

	modelsv1 "proto/models/v1"
	controllerv1 "proto/services/controller/v1"
	"proto/services/controller/v1/controllerv1connect"

	"backuperrr/controller/internal/x/timex"
)

type connectHandler struct {
	controllerv1connect.UnimplementedSystemServiceHandler

	svc Service
}

var _ controllerv1connect.SystemServiceHandler = (*connectHandler)(nil)

func NewHandler(svc Service) controllerv1connect.SystemServiceHandler {
	return &connectHandler{svc: svc}
}

func (h *connectHandler) SystemStatus(
	ctx context.Context,
	_ *controllerv1.SystemStatusRequest,
) (*controllerv1.SystemStatusResponse, error) {
	st, err := h.svc.Status(ctx)
	if err != nil {
		return nil, toConnectError(ctx, err)
	}
	return &controllerv1.SystemStatusResponse{Data: &modelsv1.SystemModelStatus{
		WorkerLastSyncAt:  timex.ProtoPtr(st.WorkerLastSyncAt),
		WorkerVersion:     st.WorkerVersion,
		WorkerMissing:     st.WorkerMissing,
		ControllerVersion: st.ControllerVersion,
		NotifierChannels:  st.NotifierChannels,
		PublicUrl:         st.PublicURL,
		AgentImage:        st.AgentImage,
	}}, nil
}

func (h *connectHandler) SystemNotificationTest(
	ctx context.Context,
	_ *controllerv1.SystemNotificationTestRequest,
) (*controllerv1.SystemNotificationTestResponse, error) {
	if err := h.svc.NotificationTest(ctx); err != nil {
		return nil, toConnectError(ctx, err)
	}
	return &controllerv1.SystemNotificationTestResponse{}, nil
}
