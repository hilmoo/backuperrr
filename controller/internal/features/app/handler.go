package app

import (
	"context"
	"time"

	modelsv1 "proto/models/v1"
	controllerv1 "proto/services/controller/v1"
	"proto/services/controller/v1/controllerv1connect"

	"backuperrr/controller/internal/x/connectx"
	"backuperrr/controller/internal/x/validx"
)

type connectHandler struct {
	controllerv1connect.UnimplementedAppServiceHandler

	svc      Service
	validate *validx.Validator
}

var _ controllerv1connect.AppServiceHandler = (*connectHandler)(nil)

func NewHandler(svc Service, validate *validx.Validator) controllerv1connect.AppServiceHandler {
	return &connectHandler{svc: svc, validate: validate}
}

func (h *connectHandler) AppCreate(
	ctx context.Context,
	req *controllerv1.AppCreateRequest,
) (*controllerv1.AppCreateResponse, error) {
	if errH := h.validate.ValidatePayload(req); errH != nil {
		return nil, connectx.ConnectError(ctx, errH)
	}
	a, err := h.svc.Create(ctx, CreateInput{
		Name:      req.GetName(),
		TokenHash: req.GetTokenHash(),
		Schedule:  req.GetSchedule(),
		MaxAge:    time.Duration(req.GetMaxAgeSeconds()) * time.Second,
	})
	if err != nil {
		return nil, toConnectError(ctx, err)
	}
	return &controllerv1.AppCreateResponse{Data: toProtoApp(a)}, nil
}

func (h *connectHandler) AppList(
	ctx context.Context,
	_ *controllerv1.AppListRequest,
) (*controllerv1.AppListResponse, error) {
	apps, err := h.svc.List(ctx)
	if err != nil {
		return nil, toConnectError(ctx, err)
	}
	data := make([]*modelsv1.AppModelBase, 0, len(apps))
	for _, a := range apps {
		data = append(data, toProtoApp(a))
	}
	return &controllerv1.AppListResponse{Data: data}, nil
}

func (h *connectHandler) AppPolicyUpdate(
	ctx context.Context,
	req *controllerv1.AppPolicyUpdateRequest,
) (*controllerv1.AppPolicyUpdateResponse, error) {
	if errH := h.validate.ValidatePayload(req); errH != nil {
		return nil, connectx.ConnectError(ctx, errH)
	}
	a, err := h.svc.UpdatePolicy(ctx, req.GetAppId(), PolicyInput{
		Schedule: req.GetSchedule(),
		MaxAge:   time.Duration(req.GetMaxAgeSeconds()) * time.Second,
	})
	if err != nil {
		return nil, toConnectError(ctx, err)
	}
	return &controllerv1.AppPolicyUpdateResponse{Data: toProtoApp(a)}, nil
}

func (h *connectHandler) AppRunNow(
	ctx context.Context,
	req *controllerv1.AppRunNowRequest,
) (*controllerv1.AppRunNowResponse, error) {
	if errH := h.validate.ValidatePayload(req); errH != nil {
		return nil, connectx.ConnectError(ctx, errH)
	}
	if err := h.svc.RunNow(ctx, req.GetAppId()); err != nil {
		return nil, toConnectError(ctx, err)
	}
	return &controllerv1.AppRunNowResponse{}, nil
}
