package helper

import (
	"context"
	"crypto/subtle"
	"maps"
	"net/http"
	"strings"

	"connectrpc.com/connect/v2"

	"backuperrr/controller/internal/x/connectx"
)

const SessionCookieName = "session"

// Access says which credential a procedure accepts. Each level accepts exactly one kind of
// caller, so an agent token can never reach the admin API and vice versa.
type Access int

const (
	// AccessAdmin accepts an admin session cookie or the ADMIN_TOKEN bearer (backupctl).
	AccessAdmin Access = iota
	AccessPublic
	// AccessAgent accepts an app's agent token as a bearer.
	AccessAgent
	// AccessWorker accepts the WORKER_TOKEN bearer.
	AccessWorker
)

// AccessPolicy overrides the default (AccessAdmin) per procedure. Procedures that are not
// listed are admin-only, so new services are protected by default.
type AccessPolicy map[string]Access

type PrincipalKind int

const (
	PrincipalAdmin PrincipalKind = iota + 1
	PrincipalAgent
	PrincipalWorker
)

type Principal struct {
	Kind PrincipalKind
	// AppID is the app the agent token belongs to. Set only for PrincipalAgent.
	AppID string
}

type principalCtxKey struct{}

// PrincipalFromContext returns the caller authenticated by the interceptor. It is false on
// public procedures.
func PrincipalFromContext(ctx context.Context) (Principal, bool) {
	p, ok := ctx.Value(principalCtxKey{}).(Principal)
	return p, ok
}

// AgentAppIDFromContext returns the app of the calling agent, failing for any other caller.
func AgentAppIDFromContext(ctx context.Context) (string, *connectx.Error) {
	p, ok := PrincipalFromContext(ctx)
	if !ok || p.Kind != PrincipalAgent {
		return "", connectx.Unauthorized().WithReason("agent token required")
	}
	return p.AppID, nil
}

// SessionResolver validates an admin session token. Any error means it is not a valid,
// unexpired session.
type SessionResolver interface {
	ValidateSession(ctx context.Context, token string) error
}

// AgentResolver maps an agent token to the id of its app. Any error means the token is unknown.
type AgentResolver interface {
	AppIDByAgentToken(ctx context.Context, token string) (string, error)
}

type authenticator struct {
	sessions    SessionResolver
	agents      AgentResolver
	adminToken  string
	workerToken string
	policy      AccessPolicy
}

// NewAuthInterceptor returns a Connect interceptor that authenticates every call against the
// access level of its procedure. Procedures missing from policy are admin-only.
func NewAuthInterceptor(
	arg HandlerParams,
	sessions SessionResolver,
	agents AgentResolver,
	policy ...AccessPolicy,
) connect.ServerInterceptor {
	p := make(AccessPolicy)
	for _, v := range policy {
		maps.Copy(p, v)
	}
	a := &authenticator{
		sessions:    sessions,
		agents:      agents,
		adminToken:  arg.Config.AdminToken,
		workerToken: arg.Config.WorkerToken,
		policy:      p,
	}
	return func(next connect.ServerFunc) connect.ServerFunc {
		return func(ctx context.Context, spec connect.Spec, stream connect.ServerStream) error {
			info, ok := connect.CallInfoForServerContext(ctx)
			if !ok {
				return connectx.ConnectError(ctx, connectx.InternalFailure().WithReason("missing request metadata"))
			}
			principal, errH := a.authenticate(ctx, a.policy[spec.Procedure], info.RequestHeader())
			if errH != nil {
				return connectx.ConnectError(ctx, errH)
			}
			if principal != nil {
				ctx = context.WithValue(ctx, principalCtxKey{}, *principal)
			}
			return next(ctx, spec, stream)
		}
	}
}

func (a *authenticator) authenticate(
	ctx context.Context,
	access Access,
	header *connect.Header,
) (*Principal, *connectx.Error) {
	bearer, hasBearer := bearerToken(header)
	switch access {
	case AccessPublic:
		return nil, nil
	case AccessAgent:
		if !hasBearer {
			return nil, connectx.Unauthorized().WithReason("agent token required")
		}
		appID, err := a.agents.AppIDByAgentToken(ctx, bearer)
		if err != nil {
			return nil, connectx.Unauthorized().WithReason("invalid agent token").WithDebug(err.Error())
		}
		return &Principal{Kind: PrincipalAgent, AppID: appID}, nil
	case AccessWorker:
		if !hasBearer || !secretEqual(bearer, a.workerToken) {
			return nil, connectx.Unauthorized().WithReason("worker token required")
		}
		return &Principal{Kind: PrincipalWorker, AppID: ""}, nil
	case AccessAdmin:
	}

	if hasBearer {
		if !secretEqual(bearer, a.adminToken) {
			return nil, connectx.Unauthorized().WithReason("invalid admin token")
		}
		return &Principal{Kind: PrincipalAdmin, AppID: ""}, nil
	}
	token, errH := SessionTokenFromHeader(header)
	if errH != nil {
		return nil, errH
	}
	if err := a.sessions.ValidateSession(ctx, token); err != nil {
		return nil, connectx.Unauthorized().WithReason("authentication required").WithDebug(err.Error())
	}
	return &Principal{Kind: PrincipalAdmin, AppID: ""}, nil
}

// secretEqual compares in constant time and never matches an unset secret.
func secretEqual(got, want string) bool {
	return want != "" && subtle.ConstantTimeCompare([]byte(got), []byte(want)) == 1
}

func bearerToken(h *connect.Header) (string, bool) {
	const prefix = "Bearer "
	v := h.Get("Authorization")
	if len(v) <= len(prefix) || !strings.EqualFold(v[:len(prefix)], prefix) {
		return "", false
	}
	return strings.TrimSpace(v[len(prefix):]), true
}

// SessionTokenFromHeader returns the raw session token from the request's Cookie header.
func SessionTokenFromHeader(h *connect.Header) (string, *connectx.Error) {
	req := http.Request{Header: http.Header{"Cookie": h.Values("Cookie")}}
	cookie, err := req.Cookie(SessionCookieName)
	if err != nil || cookie.Value == "" {
		return "", connectx.Unauthorized().WithReason("authentication required").WithDebug("missing session cookie")
	}
	return cookie.Value, nil
}
