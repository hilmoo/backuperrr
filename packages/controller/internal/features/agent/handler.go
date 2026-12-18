package agent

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
	controllerv1connect.UnimplementedAgentServiceHandler

	svc      Service
	validate *validx.Validator
}

var _ controllerv1connect.AgentServiceHandler = (*connectHandler)(nil)

func NewHandler(svc Service, validate *validx.Validator) controllerv1connect.AgentServiceHandler {
	return &connectHandler{svc: svc, validate: validate}
}

func (h *connectHandler) AgentCreate(
	ctx context.Context,
	req *controllerv1.AgentCreateRequest,
) (*controllerv1.AgentCreateResponse, error) {
	if errH := h.validate.ValidatePayload(req); errH != nil {
		return nil, connectx.ConnectError(ctx, errH)
	}
	created, err := h.svc.Create(ctx, CreateInput{
		Name:     req.GetName(),
		Schedule: req.GetSchedule(),
		MaxAge:   time.Duration(req.GetMaxAgeSeconds()) * time.Second,
	})
	if err != nil {
		return nil, toConnectError(ctx, err)
	}
	return &controllerv1.AgentCreateResponse{Data: &modelsv1.AgentModelCreateResponse{
		Agent: toProtoAgent(created.Agent),
		Token: created.Token,
	}}, nil
}

func (h *connectHandler) AgentList(
	ctx context.Context,
	_ *controllerv1.AgentListRequest,
) (*controllerv1.AgentListResponse, error) {
	agents, err := h.svc.List(ctx)
	if err != nil {
		return nil, toConnectError(ctx, err)
	}
	data := make([]*modelsv1.AgentModelBase, 0, len(agents))
	for _, a := range agents {
		data = append(data, toProtoAgent(a))
	}
	return &controllerv1.AgentListResponse{Data: data}, nil
}

func (h *connectHandler) AgentGet(
	ctx context.Context,
	req *controllerv1.AgentGetRequest,
) (*controllerv1.AgentGetResponse, error) {
	a, err := h.agentOp(ctx, req, req.GetAgentId(), h.svc.Get)
	if err != nil {
		return nil, err
	}
	return &controllerv1.AgentGetResponse{Data: a}, nil
}

func (h *connectHandler) AgentPolicyUpdate(
	ctx context.Context,
	req *controllerv1.AgentPolicyUpdateRequest,
) (*controllerv1.AgentPolicyUpdateResponse, error) {
	if errH := h.validate.ValidatePayload(req); errH != nil {
		return nil, connectx.ConnectError(ctx, errH)
	}
	a, err := h.svc.UpdatePolicy(ctx, req.GetAgentId(), fromProtoPolicy(req))
	if err != nil {
		return nil, toConnectError(ctx, err)
	}
	return &controllerv1.AgentPolicyUpdateResponse{Data: toProtoAgent(a)}, nil
}

func (h *connectHandler) AgentRunNow(
	ctx context.Context,
	req *controllerv1.AgentRunNowRequest,
) (*controllerv1.AgentRunNowResponse, error) {
	cmd, err := h.commandOp(ctx, req, func() (string, error) { return h.svc.RunNow(ctx, req.GetAgentId()) })
	if err != nil {
		return nil, err
	}
	return &controllerv1.AgentRunNowResponse{Data: cmd}, nil
}

func (h *connectHandler) AgentCancel(
	ctx context.Context,
	req *controllerv1.AgentCancelRequest,
) (*controllerv1.AgentCancelResponse, error) {
	cmd, err := h.commandOp(ctx, req, func() (string, error) { return h.svc.Cancel(ctx, req.GetAgentId()) })
	if err != nil {
		return nil, err
	}
	return &controllerv1.AgentCancelResponse{Data: cmd}, nil
}

func (h *connectHandler) AgentRestore(
	ctx context.Context,
	req *controllerv1.AgentRestoreRequest,
) (*controllerv1.AgentRestoreResponse, error) {
	cmd, err := h.commandOp(ctx, req, func() (string, error) {
		return h.svc.Restore(ctx, req.GetAgentId(), req.GetSnapshotId())
	})
	if err != nil {
		return nil, err
	}
	return &controllerv1.AgentRestoreResponse{Data: cmd}, nil
}

func (h *connectHandler) AgentDisable(
	ctx context.Context,
	req *controllerv1.AgentDisableRequest,
) (*controllerv1.AgentDisableResponse, error) {
	a, err := h.agentOp(ctx, req, req.GetAgentId(), h.svc.Disable)
	if err != nil {
		return nil, err
	}
	return &controllerv1.AgentDisableResponse{Data: a}, nil
}

func (h *connectHandler) AgentEnable(
	ctx context.Context,
	req *controllerv1.AgentEnableRequest,
) (*controllerv1.AgentEnableResponse, error) {
	a, err := h.agentOp(ctx, req, req.GetAgentId(), h.svc.Enable)
	if err != nil {
		return nil, err
	}
	return &controllerv1.AgentEnableResponse{Data: a}, nil
}

func (h *connectHandler) AgentTokenRotate(
	ctx context.Context,
	req *controllerv1.AgentTokenRotateRequest,
) (*controllerv1.AgentTokenRotateResponse, error) {
	if errH := h.validate.ValidatePayload(req); errH != nil {
		return nil, connectx.ConnectError(ctx, errH)
	}
	tok, err := h.svc.RotateToken(ctx, req.GetAgentId())
	if err != nil {
		return nil, toConnectError(ctx, err)
	}
	return &controllerv1.AgentTokenRotateResponse{Data: &modelsv1.AgentModelTokenResponse{Token: tok}}, nil
}

func (h *connectHandler) AgentEnrollmentReset(
	ctx context.Context,
	req *controllerv1.AgentEnrollmentResetRequest,
) (*controllerv1.AgentEnrollmentResetResponse, error) {
	a, err := h.agentOp(ctx, req, req.GetAgentId(), h.svc.ResetEnrollment)
	if err != nil {
		return nil, err
	}
	return &controllerv1.AgentEnrollmentResetResponse{Data: a}, nil
}

func (h *connectHandler) AgentRecoveryKitGet(
	ctx context.Context,
	req *controllerv1.AgentRecoveryKitGetRequest,
) (*controllerv1.AgentRecoveryKitGetResponse, error) {
	if errH := h.validate.ValidatePayload(req); errH != nil {
		return nil, connectx.ConnectError(ctx, errH)
	}
	kit, err := h.svc.RecoveryKit(ctx, req.GetAgentId())
	if err != nil {
		return nil, toConnectError(ctx, err)
	}
	return &controllerv1.AgentRecoveryKitGetResponse{Data: toProtoRecoveryKit(kit)}, nil
}

func (h *connectHandler) AgentRecoveryKitMarkSaved(
	ctx context.Context,
	req *controllerv1.AgentRecoveryKitMarkSavedRequest,
) (*controllerv1.AgentRecoveryKitMarkSavedResponse, error) {
	if errH := h.validate.ValidatePayload(req); errH != nil {
		return nil, connectx.ConnectError(ctx, errH)
	}
	if err := h.svc.MarkRecoveryKitSaved(ctx, req.GetAgentId()); err != nil {
		return nil, toConnectError(ctx, err)
	}
	return &controllerv1.AgentRecoveryKitMarkSavedResponse{}, nil
}

func (h *connectHandler) AgentDelete(
	ctx context.Context,
	req *controllerv1.AgentDeleteRequest,
) (*controllerv1.AgentDeleteResponse, error) {
	if errH := h.validate.ValidatePayload(req); errH != nil {
		return nil, connectx.ConnectError(ctx, errH)
	}
	if err := h.svc.Delete(ctx, req.GetAgentId()); err != nil {
		return nil, toConnectError(ctx, err)
	}
	return &controllerv1.AgentDeleteResponse{}, nil
}

func (h *connectHandler) agentOp[T any](
	ctx context.Context,
	req *T,
	agentID string,
	op func(context.Context, string) (Agent, error),
) (*modelsv1.AgentModelBase, error) {
	if errH := h.validate.ValidatePayload(req); errH != nil {
		return nil, connectx.ConnectError(ctx, errH)
	}
	a, err := op(ctx, agentID)
	if err != nil {
		return nil, toConnectError(ctx, err)
	}
	return toProtoAgent(a), nil
}

func (h *connectHandler) commandOp[T any](
	ctx context.Context,
	req *T,
	op func() (string, error),
) (*modelsv1.AgentModelQueuedCommand, error) {
	if errH := h.validate.ValidatePayload(req); errH != nil {
		return nil, connectx.ConnectError(ctx, errH)
	}
	id, err := op()
	if err != nil {
		return nil, toConnectError(ctx, err)
	}
	return &modelsv1.AgentModelQueuedCommand{CommandId: id}, nil
}
