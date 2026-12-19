package app_test

import (
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"connectrpc.com/connect/v2"
	"connectrpc.com/connect/v2/connecthttp"
	"google.golang.org/protobuf/reflect/protoreflect"
	"google.golang.org/protobuf/reflect/protoregistry"

	"backuperrr/controller/internal/app"
	"backuperrr/controller/internal/config"
	db "backuperrr/controller/internal/db/sqlc"
	"backuperrr/controller/internal/helper"
	"backuperrr/controller/internal/notify"
	"backuperrr/controller/internal/testdb"
	"backuperrr/controller/internal/x/validx"
	"backuperrr/pkg/httpx"

	modelsv1 "proto/models/v1"
	agentv1 "proto/services/agent/v1"
	"proto/services/agent/v1/agentv1connect"

	"google.golang.org/protobuf/types/known/timestamppb"
)

const (
	auditAdminToken    = "audit-admin-token-0123456789abcdef0123456789"
	auditWorkerToken   = "audit-worker-token-0123456789abcdef012345678"
	auditAdminPassword = "correct horse battery"
	auditWebhookSecret = "WEBHOOK-SECRET-TOKEN"
	auditLoginAttempts = 50
	auditLogin         = "/api/services.controller.v1.AuthService/AuthLogin"
)

func auditServer(t *testing.T) (*httptest.Server, string) {
	t.Helper()
	conn := testdb.Open(t)
	_, agentToken := testdb.CreateAgent(t, conn, "audit")
	params := helper.HandlerParams{
		Validate: validx.NewValidator(),
		DB:       conn,
		Queries:  db.New(conn),
		Config: config.Config{
			Secret: "audit-secret-0123456789abcdef0123456789", AdminPassword: auditAdminPassword,
			AdminToken: auditAdminToken, WorkerToken: auditWorkerToken, IsProd: true,
		},
		Logger: slog.New(slog.DiscardHandler),
		// A closed port stands in for an unreachable Discord.
		Notifier: notify.New(notify.NewDiscord("http://127.0.0.1:1/api/webhooks/1234/" + auditWebhookSecret)),
	}
	srv := httptest.NewUnstartedServer(app.Handler(params))
	srv.Config.Protocols = new(http.Protocols)
	srv.Config.Protocols.SetHTTP1(true)
	srv.Config.Protocols.SetUnencryptedHTTP2(true)
	srv.Start()
	t.Cleanup(srv.Close)
	return srv, agentToken
}

func auditPost(t *testing.T, url, contentType, body string, header http.Header) (int, string, http.Header) {
	t.Helper()
	req, err := http.NewRequestWithContext(t.Context(), http.MethodPost, url, strings.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Content-Type", contentType)
	for k, vs := range header {
		for _, v := range vs {
			req.Header.Add(k, v)
		}
	}
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	b, _ := io.ReadAll(res.Body)
	return res.StatusCode, string(b), res.Header
}

func auditProcedures(t *testing.T) []string {
	t.Helper()
	var out []string
	for _, pkg := range []string{"services.controller.v1", "services.agent.v1", "services.worker.v1"} {
		protoregistry.GlobalFiles.RangeFilesByPackage(
			protoreflect.FullName(pkg),
			func(fd protoreflect.FileDescriptor) bool {
				for i := range fd.Services().Len() {
					s := fd.Services().Get(i)
					for j := range s.Methods().Len() {
						out = append(out, "/"+string(s.FullName())+"/"+string(s.Methods().Get(j).Name()))
					}
				}
				return true
			},
		)
	}
	if len(out) == 0 {
		t.Fatal("no procedures found")
	}
	return out
}

func bearer(token string) http.Header { return http.Header{"Authorization": {"Bearer " + token}} }

// TestAudit_EveryProcedureChecksItsCaller is a regression test for the access table: with no
// credential, an agent token or the worker token, only the procedures meant for that caller
// get past authentication.
func TestAudit_EveryProcedureChecksItsCaller(t *testing.T) {
	t.Parallel()
	srv, agentToken := auditServer(t)
	login := "/services.controller.v1.AuthService/AuthLogin"
	allowed := map[string]map[string]bool{
		"none": {login: true},
		"agent": {
			login: true,
			"/services.agent.v1.AgentService/AgentEnroll": true,
			"/services.agent.v1.AgentService/AgentSync":   true,
		},
		"worker": {login: true, "/services.worker.v1.WorkerService/WorkerSync": true},
	}
	callers := map[string]http.Header{"none": nil, "agent": bearer(agentToken), "worker": bearer(auditWorkerToken)}
	h2c := &http.Client{Transport: &http.Transport{Protocols: new(http.Protocols)}}
	h2c.Transport.(*http.Transport).Protocols.SetUnencryptedHTTP2(true)
	for who, header := range callers {
		for _, p := range auditProcedures(t) {
			code, body, _ := auditPost(t, srv.URL+"/api"+p, "application/json", "{}", header)
			if code != http.StatusUnauthorized && !allowed[who][p] {
				t.Errorf("%s caller reached %s: %d %.120s", who, p, code, body)
			}
		}
		if status := auditGRPCStatus(t, h2c, srv.URL+"/api/grpc.reflection.v1.ServerReflection/ServerReflectionInfo",
			header); status != "16" {
			t.Errorf("%s caller opened gRPC reflection: grpc-status %q", who, status)
		}
	}
}

func auditGRPCStatus(t *testing.T, c *http.Client, url string, header http.Header) string {
	t.Helper()
	req, err := http.NewRequestWithContext(t.Context(), http.MethodPost, url, strings.NewReader(""))
	if err != nil {
		t.Fatal(err)
	}
	req.Header = header.Clone()
	if req.Header == nil {
		req.Header = http.Header{}
	}
	req.Header.Set("Content-Type", "application/grpc")
	req.Header.Set("TE", "trailers")
	res, err := c.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	_, _ = io.ReadAll(res.Body)
	if s := res.Header.Get("Grpc-Status"); s != "" {
		return s
	}
	return res.Trailer.Get("Grpc-Status")
}

// TestAudit_LoginIsNotRateLimited makes many wrong-password logins from one client.
func TestAudit_LoginIsNotRateLimited(t *testing.T) {
	t.Parallel()
	srv, _ := auditServer(t)
	for i := range auditLoginAttempts {
		code, _, _ := auditPost(t, srv.URL+auditLogin, "application/json", `{"password":"guess"}`, nil)
		if code == http.StatusTooManyRequests || code == http.StatusServiceUnavailable {
			return
		}
		if code != http.StatusUnauthorized {
			t.Fatalf("attempt %d: %d", i, code)
		}
	}
	t.Errorf("%d wrong-password logins in a row were all answered 401: no throttling or lockout", auditLoginAttempts)
}

// TestAudit_CrossSiteSimpleRequestsDoNotReachHandlers sends the content types an HTML form or a
// no-cors fetch can send cross-site, with a valid session cookie.
func TestAudit_CrossSiteSimpleRequestsDoNotReachHandlers(t *testing.T) {
	t.Parallel()
	srv, _ := auditServer(t)
	_, _, h := auditPost(t, srv.URL+auditLogin, "application/json",
		`{"password":"`+auditAdminPassword+`"}`, nil)
	cookie := h.Get("Set-Cookie")
	if !strings.Contains(cookie, "HttpOnly") || !strings.Contains(cookie, "Secure") ||
		!strings.Contains(cookie, "SameSite=Lax") {
		t.Errorf("session cookie flags: %s", cookie)
	}
	session := http.Header{"Cookie": {strings.Split(cookie, ";")[0]}}
	for _, ct := range []string{"text/plain", "application/x-www-form-urlencoded", "multipart/form-data; boundary=x"} {
		code, body, _ := auditPost(t, srv.URL+"/api/services.controller.v1.AgentService/AgentList", ct, "{}", session)
		if code != http.StatusUnsupportedMediaType {
			t.Errorf("Content-Type %s with a session cookie: %d %.120s", ct, code, body)
		}
	}
}

// TestAudit_UIServedWithoutSecurityHeaders checks the headers that stop the admin UI being framed
// (clickjacking on Reset enrollment, Rotate token) or content-sniffed.
func TestAudit_UIServedWithoutSecurityHeaders(t *testing.T) {
	t.Parallel()
	srv, _ := auditServer(t)
	req, err := http.NewRequestWithContext(t.Context(), http.MethodGet, srv.URL+"/", nil)
	if err != nil {
		t.Fatal(err)
	}
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	_ = res.Body.Close()
	framing := res.Header.Get("X-Frame-Options") != "" ||
		strings.Contains(res.Header.Get("Content-Security-Policy"), "frame-ancestors")
	if !framing || res.Header.Get("X-Content-Type-Options") != "nosniff" {
		t.Errorf("GET / headers lack framing protection or nosniff: %v", res.Header)
	}
}

// TestAudit_NotificationTestLeaksWebhookURL fails the Discord send and reads the RPC error.
func TestAudit_NotificationTestLeaksWebhookURL(t *testing.T) {
	t.Parallel()
	srv, _ := auditServer(t)
	_, body, _ := auditPost(t, srv.URL+"/api/services.controller.v1.SystemService/SystemNotificationTest",
		"application/json", "{}", bearer(auditAdminToken))
	if strings.Contains(body, auditWebhookSecret) {
		t.Errorf("the RPC error returns the webhook URL with its token: %s", body)
	}
}

const (
	auditFloodRuns   = 5000
	auditFloodSyncs  = 4
	auditRunLimitMax = 100
)

// TestAudit_AgentTokenFloodsControllerWithRuns sends a few syncs that each carry thousands of
// run reports with distinct IDs. The controller keeps every row forever.
func TestAudit_AgentTokenFloodsControllerWithRuns(t *testing.T) {
	t.Parallel()
	srv, agentToken := auditServer(t)
	client := agentv1connect.NewAgentServiceClient(connect.NewClient(
		connecthttp.NewTransport(httpx.NewBearerClient(agentToken), srv.URL+"/api")))
	zero := int64(0)
	stored := 0
	for sync := range auditFloodSyncs {
		runs := make([]*agentv1.AgentSyncRequest_SyncModelRun, 0, auditFloodRuns)
		for i := range auditFloodRuns {
			runs = append(runs, &agentv1.AgentSyncRequest_SyncModelRun{
				Id:         fmt.Sprintf("flood-%d-%d", sync, i),
				Kind:       modelsv1.DbSchemaRunKind_DB_SCHEMA_RUN_KIND_RESTORE,
				Trigger:    modelsv1.DbSchemaRunTrigger_DB_SCHEMA_RUN_TRIGGER_MANUAL,
				Status:     modelsv1.DbSchemaRunStatus_DB_SCHEMA_RUN_STATUS_FAILED,
				Error:      new(strings.Repeat("x", 400)),
				StartedAt:  timestamppb.Now(),
				FinishedAt: timestamppb.Now(),
			})
		}
		_, err := client.AgentSync(t.Context(), &agentv1.AgentSyncRequest{
			AgentVersion: "audit", Hostname: "audit", PolicyVersion: &zero, CredentialsVersion: &zero,
			ConfigHash: "audit", Runs: runs,
		})
		if err != nil {
			t.Logf("sync %d refused: %v", sync, err)
			break
		}
		stored += auditFloodRuns
	}
	if stored > auditRunLimitMax*auditFloodSyncs {
		t.Errorf("one agent token stored %d run reports in %d syncs (no per-sync cap, no rate limit, no retention)",
			stored, auditFloodSyncs)
	}
}
