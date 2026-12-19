package auth

import (
	"context"
	"log/slog"

	controllerv1 "proto/services/controller/v1"
	"proto/services/controller/v1/controllerv1connect"

	"connectrpc.com/connect/v2"

	"backuperrr/controller/internal/helper"
	"backuperrr/controller/internal/x/connectx"
	"backuperrr/controller/internal/x/validx"
)

type connectHandler struct {
	controllerv1connect.UnimplementedAuthServiceHandler

	svc      Service
	validate *validx.Validator
	isProd   bool
	logger   *slog.Logger
}

var _ controllerv1connect.AuthServiceHandler = (*connectHandler)(nil)

func NewHandler(
	svc Service,
	validate *validx.Validator,
	isProd bool,
	logger *slog.Logger,
) controllerv1connect.AuthServiceHandler {
	return &connectHandler{svc: svc, validate: validate, isProd: isProd, logger: logger}
}

func (h *connectHandler) AuthLogin(
	ctx context.Context,
	req *controllerv1.AuthLoginRequest,
) (*controllerv1.AuthLoginResponse, error) {
	callInfo, errH := handlerCallInfo(ctx)
	if errH != nil {
		return nil, connectx.ConnectError(ctx, errH)
	}
	if errH = h.validate.ValidatePayload(req); errH != nil {
		return nil, connectx.ConnectError(ctx, errH)
	}
	res, err := h.svc.Login(ctx, LoginInput{Password: req.GetPassword(), Meta: sessionMeta(callInfo)})
	if err != nil {
		h.logger.WarnContext(ctx, "admin login failed", "peer", callInfo.PeerAddr, "error", err)
		return nil, toConnectError(ctx, err)
	}
	setSessionCookie(callInfo.ResponseHeader(), res.Token, h.isProd)
	return &controllerv1.AuthLoginResponse{Data: toProtoSession(res.Session)}, nil
}

func (h *connectHandler) AuthLogout(
	ctx context.Context,
	_ *controllerv1.AuthLogoutRequest,
) (*controllerv1.AuthLogoutResponse, error) {
	callInfo, errH := handlerCallInfo(ctx)
	if errH != nil {
		return nil, connectx.ConnectError(ctx, errH)
	}
	clearSessionCookie(callInfo.ResponseHeader(), h.isProd)
	token, errH := helper.SessionTokenFromHeader(callInfo.RequestHeader())
	if errH != nil {
		return &controllerv1.AuthLogoutResponse{}, nil //nolint:nilerr // bearer callers have no session to end
	}
	if err := h.svc.Logout(ctx, token); err != nil {
		return nil, toConnectError(ctx, err)
	}
	return &controllerv1.AuthLogoutResponse{}, nil
}

func (h *connectHandler) AuthMe(
	ctx context.Context,
	_ *controllerv1.AuthMeRequest,
) (*controllerv1.AuthMeResponse, error) {
	callInfo, errH := handlerCallInfo(ctx)
	if errH != nil {
		return nil, connectx.ConnectError(ctx, errH)
	}
	token, errH := helper.SessionTokenFromHeader(callInfo.RequestHeader())
	if errH != nil {
		return nil, connectx.ConnectError(ctx, errH)
	}
	sess, err := h.svc.Me(ctx, token)
	if err != nil {
		return nil, toConnectError(ctx, err)
	}
	return &controllerv1.AuthMeResponse{Data: toProtoSession(sess)}, nil
}

func handlerCallInfo(ctx context.Context) (*connect.CallInfo, *connectx.Error) {
	callInfo, ok := connect.CallInfoForServerContext(ctx)
	if !ok {
		return nil, connectx.InternalFailure().WithReason("missing request metadata")
	}
	return callInfo, nil
}

func sessionMeta(callInfo *connect.CallInfo) SessionMeta {
	return SessionMeta{
		IPAddress: peerIP(callInfo.PeerAddr),
		UserAgent: strPtr(callInfo.RequestHeader().Get("User-Agent")),
	}
}
