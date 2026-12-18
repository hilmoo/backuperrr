package helper_test

import (
	"context"
	"errors"
	"testing"

	"connectrpc.com/connect/v2"
	"connectrpc.com/connect/v2/connectinprocess"
	"google.golang.org/protobuf/types/known/emptypb"

	"backuperrr/controller/internal/config"
	"backuperrr/controller/internal/helper"
)

const (
	adminProcedure  = "/test.v1/Admin"
	publicProcedure = "/test.v1/Public"
	agentProcedure  = "/test.v1/Agent"
	workerProcedure = "/test.v1/Worker"
	adminToken      = "admin-token"
	workerToken     = "worker-token"
	agentToken      = "agent-token"
	agentID         = "agent-1"
)

var errUnknown = errors.New("unknown")

type fakeSessions map[string]bool

func (f fakeSessions) ValidateSession(_ context.Context, token string) error {
	if !f[token] {
		return errUnknown
	}
	return nil
}

type fakeAgents map[string]string

func (f fakeAgents) AgentIDByAgentToken(_ context.Context, token string) (string, error) {
	id, ok := f[token]
	if !ok {
		return "", errUnknown
	}
	return id, nil
}

func newClient(t *testing.T, procedure string, seen *helper.Principal) *connect.Client {
	t.Helper()

	interceptor := helper.NewAuthInterceptor(
		helper.HandlerParams{
			Logger:   nil,
			Validate: nil,
			DB:       nil,
			Queries:  nil,
			Config:   config.Config{AdminToken: adminToken, WorkerToken: workerToken},
			Notifier: nil,
		},
		fakeSessions{"good": true},
		fakeAgents{agentToken: agentID},
		helper.AccessPolicy{
			publicProcedure: helper.AccessPublic,
			agentProcedure:  helper.AccessAgent,
			workerProcedure: helper.AccessWorker,
		},
	)

	server := connect.NewServer(interceptor)
	server.Register(connect.Method{
		Spec: spec(procedure),
		Handler: func(ctx context.Context, _ connect.Spec, stream connect.ServerStream) error {
			if err := stream.Receive(&emptypb.Empty{}); err != nil {
				return err
			}
			if p, ok := helper.PrincipalFromContext(ctx); ok {
				*seen = p
			}
			return stream.Send(&emptypb.Empty{})
		},
	})

	return connect.NewClient(connectinprocess.New(server))
}

func spec(procedure string) connect.Spec {
	return connect.Spec{
		Procedure:        procedure,
		StreamType:       connect.StreamTypeUnary,
		IdempotencyLevel: connect.IdempotencyUnknown,
		Schema:           nil,
	}
}

func call(c *connect.Client, procedure string, headers map[string]string) error {
	ctx, info := connect.NewClientContext(context.Background())
	for k, v := range headers {
		info.RequestHeader().Set(k, v)
	}
	return c.CallUnary(ctx, spec(procedure), &emptypb.Empty{}, &emptypb.Empty{})
}

func bearer(token string) map[string]string {
	return map[string]string{"Authorization": "Bearer " + token}
}

func TestAuthInterceptor(t *testing.T) {
	t.Parallel()

	admin := helper.Principal{Kind: helper.PrincipalAdmin, AgentID: ""}
	agent := helper.Principal{Kind: helper.PrincipalAgent, AgentID: agentID}
	worker := helper.Principal{Kind: helper.PrincipalWorker, AgentID: ""}
	none := helper.Principal{Kind: 0, AgentID: ""}

	tests := []struct {
		name      string
		procedure string
		headers   map[string]string
		wantCode  connect.Code // 0 means success
		want      helper.Principal
	}{
		{"admin session", adminProcedure, map[string]string{"Cookie": "session=good"}, 0, admin},
		{"admin token", adminProcedure, bearer(adminToken), 0, admin},
		{
			"unknown session",
			adminProcedure,
			map[string]string{"Cookie": "session=bad"},
			connect.CodeUnauthenticated,
			none,
		},
		{"no credentials", adminProcedure, nil, connect.CodeUnauthenticated, none},
		{"agent token on admin", adminProcedure, bearer(agentToken), connect.CodeUnauthenticated, none},
		{"worker token on admin", adminProcedure, bearer(workerToken), connect.CodeUnauthenticated, none},
		{"public without credentials", publicProcedure, nil, 0, none},
		{"public ignores stale cookie", publicProcedure, map[string]string{"Cookie": "session=bad"}, 0, none},
		{"agent token", agentProcedure, bearer(agentToken), 0, agent},
		{"admin token on agent", agentProcedure, bearer(adminToken), connect.CodeUnauthenticated, none},
		{
			"session on agent",
			agentProcedure,
			map[string]string{"Cookie": "session=good"},
			connect.CodeUnauthenticated,
			none,
		},
		{"worker token", workerProcedure, bearer(workerToken), 0, worker},
		{"agent token on worker", workerProcedure, bearer(agentToken), connect.CodeUnauthenticated, none},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			var seen helper.Principal
			err := call(newClient(t, tt.procedure, &seen), tt.procedure, tt.headers)

			if tt.wantCode == 0 {
				if err != nil {
					t.Fatalf("unexpected error: %v", err)
				}
			} else if got := connect.CodeOf(err); got != tt.wantCode {
				t.Fatalf("code = %v (err %v), want %v", got, err, tt.wantCode)
			}
			if seen != tt.want {
				t.Errorf("handler saw %+v, want %+v", seen, tt.want)
			}
		})
	}
}
