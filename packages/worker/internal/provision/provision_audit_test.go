package provision_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"backuperrr/worker/internal/provision"
	"backuperrr/worker/internal/testenv"
)

// TestAudit_WorkerTrustsControllerAgentName provisions names a hostile controller could send.
// The controller enforces ^[a-z0-9][a-z0-9-]{1,62}$; the worker should too, since the name
// becomes a storage path and a gateway login.
func TestAudit_WorkerTrustsControllerAgentName(t *testing.T) {
	t.Parallel()
	env := testenv.New(t)
	ctx := t.Context()
	p := env.Provisioner()

	err := p.Provision(ctx, provision.Request{
		AgentID: "a1", Name: "../outside", PublicKey: agentKey(t).Recipient().String(), CredentialsVersion: 1,
	})
	outside := filepath.Join(filepath.Dir(env.Config.StorageRoot), "outside", "config")
	if _, statErr := os.Stat(outside); err == nil || statErr == nil {
		t.Errorf("name ../outside: Provision() = %v; repo created outside storage_root at %s", err, outside)
	}

	err = p.Provision(ctx, provision.Request{
		AgentID: "a2", Name: "evil\rline", PublicKey: agentKey(t).Recipient().String(), CredentialsVersion: 1,
	})
	login, _ := os.ReadFile(env.Config.GatewayHtpasswd)
	if err == nil || strings.Contains(string(login), "\r") {
		t.Errorf("name with CR: Provision() = %v; htpasswd = %q", err, login)
	}
}
