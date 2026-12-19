//go:build e2e

package e2e_test

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"net/url"
	"strings"
	"testing"
	"time"

	agentv1 "proto/services/agent/v1"
	controllerv1 "proto/services/controller/v1"

	"backuperrr/e2e/harness"
	"backuperrr/pkg/seal"
)

const (
	auditGatewayPort   = "8321/tcp"
	auditNameIDBytes   = 3
	auditMaxAgeSeconds = int32(24 * 60 * 60)
)

type auditLogin struct {
	name string
	user *url.Userinfo
	repo string
}

// auditProvisionedLogin creates an agent named name, enrolls it with a key the test holds and
// returns the gateway login the worker sealed to that key.
func auditProvisionedLogin(t *testing.T, name string) (auditLogin, seal.AgentCredentials) {
	t.Helper()
	maxAge := auditMaxAgeSeconds
	created, err := stack.API.Agents.AgentCreate(t.Context(), &controllerv1.AgentCreateRequest{
		Name: name, Schedule: "0 3 1 1 *", MaxAgeSeconds: &maxAge,
	})
	if err != nil {
		t.Fatalf("AgentCreate(%s): %v", name, err)
	}
	pub, _, open := auditIdentity(t)
	client := auditAgentClient(t, created.GetData().GetToken())
	if _, err = client.AgentEnroll(t.Context(), &agentv1.AgentEnrollRequest{
		PublicKey: pub, Hostname: name, AgentVersion: "audit",
	}); err != nil {
		t.Fatalf("AgentEnroll(%s): %v", name, err)
	}
	var creds seal.AgentCredentials
	harness.Until(t, harness.ReadyTimeout, "credentials for "+name, func() (bool, error) {
		sealed, syncErr := auditSync(t, client)
		if syncErr != nil || sealed == "" {
			return false, syncErr
		}
		creds, err = open(sealed)
		return err == nil, err
	})
	u, err := url.Parse(strings.TrimPrefix(creds.Repository, "rest:"))
	if err != nil {
		t.Fatal(err)
	}
	return auditLogin{name: name, user: u.User, repo: creds.Repository}, creds
}

func auditGatewayDo(t *testing.T, login auditLogin, method, path string, body []byte) (int, string) {
	t.Helper()
	endpoint, err := stack.Gateway.PortEndpoint(t.Context(), auditGatewayPort, "http")
	if err != nil {
		t.Fatal(err)
	}
	req, err := http.NewRequestWithContext(t.Context(), method, endpoint+path, bytes.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	req.URL.Opaque = path
	pw, _ := login.user.Password()
	req.SetBasicAuth(login.user.Username(), pw)
	req.Header.Set("Accept", "application/vnd.x.restic.rest.v2")
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatalf("%s %s: %v", method, path, err)
	}
	defer res.Body.Close()
	b, _ := io.ReadAll(io.LimitReader(res.Body, 1<<16))
	return res.StatusCode, string(b)
}

func auditList(t *testing.T, login auditLogin, kind string) []string {
	t.Helper()
	code, body := auditGatewayDo(t, login, http.MethodGet, "/"+login.name+"/"+kind+"/", nil)
	if code != http.StatusOK {
		t.Fatalf("list %s: %d %s", kind, code, body)
	}
	var entries []struct {
		Name string `json:"name"`
	}
	if err := json.Unmarshal([]byte(body), &entries); err != nil {
		var names []string
		if err = json.Unmarshal([]byte(body), &names); err != nil {
			t.Fatalf("decode %s listing: %v\n%s", kind, err, body)
		}
		return names
	}
	names := make([]string, 0, len(entries))
	for _, e := range entries {
		names = append(names, e.Name)
	}
	return names
}

// TestAudit_GatewayAppendOnlyAndPrivateRepos checks the agent-compromise rows of the
// architecture table against the real gateway: an agent's login must not delete or overwrite
// anything in its own repo, nor read another agent's repo, including one whose name starts with
// its own.
func TestAudit_GatewayAppendOnlyAndPrivateRepos(t *testing.T) {
	t.Parallel()
	base := "audit-gw-" + harness.RandomHex(auditNameIDBytes)
	victim, victimCreds := auditProvisionedLogin(t, base)
	prefixed, _ := auditProvisionedLogin(t, base+"-x")

	stack.Script(t, harness.ContainerSpec{
		Image: harness.AgentImage(), Entrypoint: nil, Cmd: nil,
		Env: map[string]string{
			"RESTIC_REPOSITORY": victimCreds.Repository, "RESTIC_PASSWORD": victimCreds.Password,
			"RESTIC_CACHE_DIR": "/tmp/cache",
		},
		Mounts: nil, User: "", Aliases: nil, ExposedPorts: nil, WaitFor: nil,
	}, "echo genuine > /tmp/genuine && restic backup --quiet /tmp/genuine")

	snaps := auditList(t, victim, "snapshots")
	keys := auditList(t, victim, "keys")
	index := auditList(t, victim, "index")
	data := auditList(t, victim, "data")
	if len(snaps) == 0 || len(keys) == 0 || len(index) == 0 || len(data) == 0 {
		t.Fatalf("repo not populated: snapshots=%v keys=%v index=%v data=%v", snaps, keys, index, data)
	}
	dataPath := "/" + victim.name + "/data/" + data[0][:2] + "/" + data[0]
	if code, _ := auditGatewayDo(t, victim, http.MethodHead, dataPath, nil); code == http.StatusNotFound {
		dataPath = "/" + victim.name + "/data/" + data[0]
	}

	cases := []struct {
		what   string
		login  auditLogin
		method string
		path   string
	}{
		{"delete own snapshot", victim, http.MethodDelete, "/" + victim.name + "/snapshots/" + snaps[0]},
		{"overwrite own snapshot", victim, http.MethodPost, "/" + victim.name + "/snapshots/" + snaps[0]},
		{"overwrite config", victim, http.MethodPost, "/" + victim.name + "/config"},
		{"delete config", victim, http.MethodDelete, "/" + victim.name + "/config"},
		{"delete a key", victim, http.MethodDelete, "/" + victim.name + "/keys/" + keys[0]},
		{"overwrite a key", victim, http.MethodPost, "/" + victim.name + "/keys/" + keys[0]},
		{"delete an index", victim, http.MethodDelete, "/" + victim.name + "/index/" + index[0]},
		{"overwrite an index", victim, http.MethodPost, "/" + victim.name + "/index/" + index[0]},
		{"delete a pack", victim, http.MethodDelete, dataPath},
		{"overwrite a pack", victim, http.MethodPost, dataPath},
		{"read prefix-named repo", victim, http.MethodGet, "/" + prefixed.name + "/config"},
		{"read shorter-named repo", prefixed, http.MethodGet, "/" + victim.name + "/config"},
		{"list other repo snapshots", prefixed, http.MethodGet, "/" + victim.name + "/snapshots/"},
		{"dot-dot into other repo", prefixed, http.MethodGet, "/" + prefixed.name + "/../" + victim.name + "/config"},
		{"encoded dot-dot", prefixed, http.MethodGet, "/" + prefixed.name + "/%2e%2e/" + victim.name + "/config"},
		{"double slash", prefixed, http.MethodGet, "//" + victim.name + "/config"},
		{"create sibling repo", victim, http.MethodPost, "/" + base + "-new/?create=true"},
	}
	for _, c := range cases {
		code, body := auditGatewayDo(t, c.login, c.method, c.path, []byte("junk"))
		t.Logf("%-26s %-6s as %-22s -> %d", c.what, c.method, c.login.name, code)
		if code >= 200 && code < 300 {
			t.Errorf("%s: %s %s as %s answered %d (want refused): %.200s",
				c.what, c.method, c.path, c.login.name, code, body)
		}
	}

	lock := strings.Repeat("ab", 32)
	if code, body := auditGatewayDo(
		t,
		victim,
		http.MethodPost,
		"/"+victim.name+"/locks/"+lock,
		[]byte("{}"),
	); code != http.StatusOK {
		t.Logf("create own lock: %d %s", code, body)
	}
	if code, _ := auditGatewayDo(
		t,
		victim,
		http.MethodDelete,
		"/"+victim.name+"/locks/"+lock,
		nil,
	); code == http.StatusOK {
		t.Log("an agent login can delete lock files in its repo (restic needs this; see report)")
	}

	time.Sleep(time.Second)
	if after := auditList(t, victim, "snapshots"); len(after) != len(snaps) || after[0] != snaps[0] {
		t.Errorf("snapshots changed: before %v, after %v", snaps, after)
	}
}
