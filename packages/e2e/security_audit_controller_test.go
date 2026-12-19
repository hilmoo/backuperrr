//go:build e2e

package e2e_test

import (
	"fmt"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"connectrpc.com/connect/v2"
	"connectrpc.com/connect/v2/connecthttp"
	tc "github.com/testcontainers/testcontainers-go"
	"github.com/testcontainers/testcontainers-go/network"

	agentv1 "proto/services/agent/v1"
	"proto/services/agent/v1/agentv1connect"
	controllerv1 "proto/services/controller/v1"
	workerv1 "proto/services/worker/v1"
	"proto/services/worker/v1/workerv1connect"

	"backuperrr/e2e/harness"
	"backuperrr/pkg/httpx"
	"backuperrr/pkg/seal"
)

const (
	auditControllerPort = "8080/tcp"
	// auditGraceWindow is long enough for several worker and agent syncs (2s each in the stack).
	auditGraceWindow = 45 * time.Second
	auditPollEvery   = time.Second
	auditMarker      = "/tmp/audit-controller-ran-this"
)

func auditControllerAPI(t *testing.T) string {
	t.Helper()
	endpoint, err := stack.Controller.PortEndpoint(t.Context(), auditControllerPort, "http")
	if err != nil {
		t.Fatal(err)
	}
	return endpoint + "/api"
}

func auditAgentClient(t *testing.T, token string) agentv1connect.AgentServiceClient {
	t.Helper()
	c := connect.NewClient(connecthttp.NewTransport(httpx.NewBearerClient(token), auditControllerAPI(t)))
	return agentv1connect.NewAgentServiceClient(c)
}

// auditWorkerToken reads WORKER_TOKEN from the controller's environment, where an attacker who
// controls the controller finds it.
func auditWorkerToken(t *testing.T) string {
	t.Helper()
	info, err := stack.Controller.Inspect(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	for _, kv := range info.Config.Env {
		if v, ok := strings.CutPrefix(kv, "WORKER_TOKEN="); ok {
			return v
		}
	}
	t.Fatal("WORKER_TOKEN not in the controller's environment")
	return ""
}

func auditIdentity(t *testing.T) (string, string, func(string) (seal.AgentCredentials, error)) {
	t.Helper()
	id, _, err := seal.LoadOrCreateHybrid(filepath.Join(t.TempDir(), "identity.age"))
	if err != nil {
		t.Fatal(err)
	}
	file := fmt.Sprintf("# public key: %s\n%s\n", id.Recipient(), id)
	open := func(sealed string) (seal.AgentCredentials, error) {
		var c seal.AgentCredentials
		return c, seal.Open(sealed, &c, id)
	}
	return id.Recipient().String(), file, open
}

func auditSync(t *testing.T, client agentv1connect.AgentServiceClient) (string, error) {
	t.Helper()
	zero := int64(0)
	res, err := client.AgentSync(t.Context(), &agentv1.AgentSyncRequest{
		AgentVersion: "audit", Hostname: "audit", PolicyVersion: &zero, CredentialsVersion: &zero,
		ConfigHash: "audit",
	})
	if err != nil {
		return "", err
	}
	return res.GetData().GetCredentials().GetSealed(), nil
}

// TestAudit_AdminSessionObtainsRepoPasswordViaEnrollmentReset uses only admin RPCs (what a
// stolen session cookie or ADMIN_TOKEN can do) to get a working password for a ready agent's
// repo, then reads its snapshots through the gateway.
func TestAudit_AdminSessionObtainsRepoPasswordViaEnrollmentReset(t *testing.T) {
	t.Parallel()
	a := newFilesAgent(t, true)
	genuine := a.RunNowAndWait(t).GetSnapshotId()

	rotated, err := stack.API.Agents.AgentTokenRotate(t.Context(), &controllerv1.AgentTokenRotateRequest{
		AgentId: a.ID,
	})
	if err != nil {
		t.Fatalf("AgentTokenRotate: %v", err)
	}
	if _, err = stack.API.Agents.AgentEnrollmentReset(t.Context(), &controllerv1.AgentEnrollmentResetRequest{
		AgentId: a.ID,
	}); err != nil {
		t.Fatalf("AgentEnrollmentReset: %v", err)
	}
	pub, _, open := auditIdentity(t)
	client := auditAgentClient(t, rotated.GetData().GetToken())
	if _, err = client.AgentEnroll(t.Context(), &agentv1.AgentEnrollRequest{
		PublicKey: pub, Hostname: "attacker", AgentVersion: "audit",
	}); err != nil {
		t.Logf("attacker enrollment refused (the claim holds): %v", err)
		return
	}

	var creds seal.AgentCredentials
	got := false
	for deadline := time.Now().Add(auditGraceWindow); time.Now().Before(deadline) && !got; {
		sealed, syncErr := auditSync(t, client)
		if syncErr == nil && sealed != "" {
			creds, err = open(sealed)
			got = err == nil
		}
		time.Sleep(auditPollEvery)
	}
	if !got {
		return
	}

	out := stack.Script(t, harness.ContainerSpec{
		Image: harness.AgentImage(), Entrypoint: nil, Cmd: nil,
		Env: map[string]string{
			"RESTIC_REPOSITORY": creds.Repository, "RESTIC_PASSWORD": creds.Password,
			"RESTIC_CACHE_DIR": "/tmp/cache",
		},
		Mounts: nil, User: "", Aliases: nil, ExposedPorts: nil, WaitFor: nil,
	}, "restic snapshots --json && restic ls --json latest /data/app")
	if !strings.Contains(out, genuine) {
		t.Fatalf("got credentials but they did not list snapshot %s:\n%s", genuine, out)
	}
	t.Errorf("an admin session obtained a working password for agent %s's repo "+
		"(rotate token + reset enrollment + enroll own key) and listed its snapshots and files:\n%s",
		a.Name, tail(out, 6))
}

// TestAudit_CompromisedControllerRunsCommandOnAgentViaForgedCredentials plays a controller under
// attacker control: it knows each agent's public key and holds WORKER_TOKEN, so it can store
// credentials it sealed itself. The agent opens them and probes the repository string inside.
func TestAudit_CompromisedControllerRunsCommandOnAgentViaForgedCredentials(t *testing.T) {
	t.Parallel()
	created := stack.CreateAgent(t)
	pub, identityFile, open := auditIdentity(t)
	client := auditAgentClient(t, created.Token)
	if _, err := client.AgentEnroll(t.Context(), &agentv1.AgentEnrollRequest{
		PublicKey: pub, Hostname: "victim", AgentVersion: "audit",
	}); err != nil {
		t.Fatalf("AgentEnroll: %v", err)
	}

	payload := fmt.Sprintf(`rclone::sftp,ssh="sh -c id>%s":`, auditMarker)
	forged, err := seal.Seal(seal.AgentCredentials{
		Version: 1, Agent: created.Name, Repository: payload, Password: "chosen-by-the-controller",
	}, pub)
	if err != nil {
		t.Fatal(err)
	}
	version := int64(1)
	worker := workerv1connect.NewWorkerServiceClient(connect.NewClient(
		connecthttp.NewTransport(httpx.NewBearerClient(auditWorkerToken(t)), auditControllerAPI(t))))
	if _, err = worker.WorkerSync(t.Context(), &workerv1.WorkerSyncRequest{
		Version: "audit",
		Provisioned: []*workerv1.WorkerSyncRequest_WorkerSyncModelProvisioned{{
			AgentId: created.ID, CredentialsVersion: &version, SealedCredentials: forged, SealedRecovery: forged,
		}},
	}); err != nil {
		t.Fatalf("WorkerSync: %v", err)
	}
	sealed, err := auditSync(t, client)
	if err != nil {
		t.Fatal(err)
	}
	if stored, openErr := open(sealed); openErr != nil || stored.Repository != payload {
		t.Skipf("the real worker provisioned the agent first; rerun (stored %q, %v)", stored.Repository, openErr)
	}

	c, err := tc.Run(t.Context(), harness.AgentImage(),
		network.WithNetwork(nil, stack.Network),
		tc.WithEnv(map[string]string{
			"AGENT_CONTROLLER_URL": harness.ControllerAPI, "AGENT_TOKEN": created.Token, "AGENT_SYNC_INTERVAL": "2s",
		}),
		tc.WithFiles(
			tc.ContainerFile{
				HostFilePath: "", Reader: strings.NewReader(agentYAML(
					"  - {name: etc, driver: files, files: {paths: [/etc/alpine-release]}}\n")),
				ContainerFilePath: "/etc/backup-agent/agent.yaml", FileMode: 0o644,
			},
			tc.ContainerFile{
				HostFilePath: "", Reader: strings.NewReader(identityFile),
				ContainerFilePath: "/state/identity.age", FileMode: 0o644,
			},
		),
	)
	t.Cleanup(func() {
		if c != nil {
			_ = c.Terminate(t.Context())
		}
	})
	if err != nil {
		t.Fatalf("start agent: %v", err)
	}

	for deadline := time.Now().Add(auditGraceWindow); time.Now().Before(deadline); time.Sleep(auditPollEvery) {
		code, out, execErr := harness.Exec(t.Context(), c, "1000:1000", nil, "cat", auditMarker)
		if execErr == nil && code == 0 && strings.Contains(out, "uid=") {
			t.Fatalf("the agent ran a command the controller chose, via the repository string in forged "+
				"sealed credentials:\n%s\nagent log:\n%s", out, tail(harness.Logs(t.Context(), c), 8))
		}
	}
}

func tail(s string, n int) string {
	lines := strings.Split(strings.TrimRight(s, "\n"), "\n")
	return strings.Join(lines[max(len(lines)-n, 0):], "\n")
}
