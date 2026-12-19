package harness

import (
	"context"
	"fmt"
	"maps"
	"regexp"
	"slices"
	"strings"
	"testing"

	tc "github.com/testcontainers/testcontainers-go"
	"github.com/testcontainers/testcontainers-go/network"

	modelsv1 "proto/models/v1"
	controllerv1 "proto/services/controller/v1"
)

const (
	agentConfigPath          = "/etc/backup-agent/agent.yaml"
	maxNameLen               = 40
	nameIDBytes              = 2
	secretFileMode           = 0o600
	listLimit                = 100
	scheduleNeverDuringTests = "0 3 1 1 *"
	maxAgeSeconds            = int32(24 * 60 * 60)
)

var nameUnsafe = regexp.MustCompile(`[^a-z0-9]+`)

// AgentSpec with an empty Image runs AgentImage().
type AgentSpec struct {
	Image  string
	Config string
	Env    map[string]string
	Mounts []Mount
}

type Agent struct {
	ID        string
	Name      string
	Container *tc.DockerContainer

	stack *Stack
	spec  AgentSpec
	token string
}

type Created struct {
	ID, Name, Token string
}

// CreateAgent creates an agent in the controller under a name derived from the test name.
func (s *Stack) CreateAgent(t testing.TB) Created {
	t.Helper()
	name := strings.Trim(nameUnsafe.ReplaceAllString(strings.ToLower(t.Name()), "-"), "-")
	name = strings.TrimRight(name[:min(len(name), maxNameLen)], "-") + "-" + RandomHex(nameIDBytes)
	maxAge := maxAgeSeconds
	res, err := s.API.Agents.AgentCreate(t.Context(), &controllerv1.AgentCreateRequest{
		Name: name, Schedule: scheduleNeverDuringTests, MaxAgeSeconds: &maxAge,
	})
	if err != nil {
		t.Fatalf("AgentCreate(%s): %v", name, err)
	}
	return Created{ID: res.GetData().GetAgent().GetId(), Name: name, Token: res.GetData().GetToken()}
}

// NewAgent creates an agent, starts its container and waits until it is ready to back up.
func (s *Stack) NewAgent(t testing.TB, spec AgentSpec) *Agent {
	t.Helper()
	if spec.Image == "" {
		spec.Image = AgentImage()
	}
	created := s.CreateAgent(t)
	a := &Agent{ID: created.ID, Name: created.Name, Container: nil, stack: s, spec: spec, token: created.Token}
	c, startErr := tc.Run(t.Context(), spec.Image, a.options()...)
	a.Container = c
	t.Cleanup(func() { a.cleanup(t) })
	if startErr != nil {
		t.Fatalf("start agent %s: %v", a.Name, startErr)
	}
	Until(t, ReadyTimeout, "agent "+a.Name+" ready", func() (bool, error) {
		res, getErr := s.API.Agents.AgentGet(t.Context(), &controllerv1.AgentGetRequest{AgentId: a.ID})
		if getErr != nil {
			return false, getErr
		}
		return res.GetData().GetStatus() == modelsv1.DbSchemaAgentStatus_DB_SCHEMA_AGENT_STATUS_READY, nil
	})
	Until(t, ReadyTimeout, "credentials stored", func() (bool, error) {
		code, _, execErr := Exec(t.Context(), a.Container, appUser, nil, "test", "-f", "/state/credentials.json")
		return code == 0, execErr
	})
	return a
}

func (a *Agent) options(extra ...tc.ContainerCustomizer) []tc.ContainerCustomizer {
	env := map[string]string{
		"AGENT_CONTROLLER_URL": ControllerAPI,
		"AGENT_GATEWAY_URL":    GatewayURL,
		"AGENT_TOKEN":          a.token,
		"AGENT_SYNC_INTERVAL":  syncInterval,
	}
	maps.Copy(env, a.spec.Env)
	return append([]tc.ContainerCustomizer{
		network.WithNetwork(nil, a.stack.Network),
		tc.WithEnv(env),
		withFiles([]File{{Path: agentConfigPath, Content: []byte(a.spec.Config), Mode: readableByAppUser}}),
		withMounts(a.spec.Mounts),
	}, extra...)
}

func (a *Agent) cleanup(t testing.TB) {
	ctx := context.WithoutCancel(t.Context())
	if t.Failed() && a.Container != nil {
		t.Logf("--- agent %s (last %d lines)\n%s\n%s", a.Name, logTailLines,
			tail(Logs(ctx, a.Container), logTailLines), a.stack.Diagnostics(ctx))
	}
	if Keep() && a.Container != nil {
		name := containerName(ctx, a.Container)
		t.Logf("kept agent container %s", name)
	}
	terminate(t, a.Container)
}

// Exec runs cmd in the agent container as the agent's user and fails the test on a non-zero exit.
func (a *Agent) Exec(t testing.TB, cmd ...string) string {
	t.Helper()
	code, out := a.ExecCode(t, cmd...)
	if code != 0 {
		t.Fatalf("%q exited %d:\n%s", cmd, code, out)
	}
	return out
}

func (a *Agent) ExecCode(t testing.TB, cmd ...string) (int, string) {
	t.Helper()
	return a.ExecEnv(t, nil, cmd...)
}

// ExecEnv adds env entries of the form NAME=value.
func (a *Agent) ExecEnv(t testing.TB, env []string, cmd ...string) (int, string) {
	t.Helper()
	code, out, err := Exec(t.Context(), a.Container, appUser, env, cmd...)
	if err != nil {
		t.Fatal(err)
	}
	return code, out
}

// RunNow queues a backup and returns the run it produced, whatever its status.
func (a *Agent) RunNow(t testing.TB) *modelsv1.RunModelBase {
	t.Helper()
	res, err := a.stack.API.Agents.AgentRunNow(t.Context(), &controllerv1.AgentRunNowRequest{AgentId: a.ID})
	if err != nil {
		t.Fatalf("AgentRunNow: %v", err)
	}
	return a.runFor(t, res.GetData().GetCommandId(), modelsv1.DbSchemaRunKind_DB_SCHEMA_RUN_KIND_BACKUP)
}

// RunNowAndWait queues a backup and fails the test unless it succeeds.
func (a *Agent) RunNowAndWait(t testing.TB) *modelsv1.RunModelBase {
	t.Helper()
	run := a.RunNow(t)
	if run.GetStatus() != modelsv1.DbSchemaRunStatus_DB_SCHEMA_RUN_STATUS_OK {
		t.Fatalf("backup run %s failed at %s: %s", run.GetId(), run.GetFailedStep(), run.GetError())
	}
	return run
}

// RunNowExpectFailure queues a backup and fails the test unless the run fails.
func (a *Agent) RunNowExpectFailure(t testing.TB) *modelsv1.RunModelBase {
	t.Helper()
	run := a.RunNow(t)
	if run.GetStatus() != modelsv1.DbSchemaRunStatus_DB_SCHEMA_RUN_STATUS_FAILED {
		t.Fatalf("backup run %s: status %s, want failed", run.GetId(), run.GetStatus())
	}
	return run
}

// Restore restores a snapshot into the agent's restore_dir from the UI and returns the restore
// run, whatever its status.
func (a *Agent) Restore(t testing.TB, snapshotID string) *modelsv1.RunModelBase {
	t.Helper()
	res, err := a.stack.API.Agents.AgentRestore(t.Context(), &controllerv1.AgentRestoreRequest{
		AgentId: a.ID, SnapshotId: snapshotID,
	})
	if err != nil {
		t.Fatalf("AgentRestore: %v", err)
	}
	return a.runFor(t, res.GetData().GetCommandId(), modelsv1.DbSchemaRunKind_DB_SCHEMA_RUN_KIND_RESTORE)
}

// RestoreAndWait is Restore that fails the test unless the restore run succeeds.
func (a *Agent) RestoreAndWait(t testing.TB, snapshotID string) *modelsv1.RunModelBase {
	t.Helper()
	run := a.Restore(t, snapshotID)
	if run.GetStatus() != modelsv1.DbSchemaRunStatus_DB_SCHEMA_RUN_STATUS_OK {
		t.Fatalf("restore run %s failed at %s: %s", run.GetId(), run.GetFailedStep(), run.GetError())
	}
	return run
}

func (a *Agent) runFor(t testing.TB, commandID string, kind modelsv1.DbSchemaRunKind) *modelsv1.RunModelBase {
	t.Helper()
	var found *modelsv1.RunModelBase
	limit := int32(listLimit)
	Until(t, RunTimeout, fmt.Sprintf("%s run of command %s", kind, commandID), func() (bool, error) {
		res, err := a.stack.API.Runs.RunList(t.Context(), &controllerv1.RunListRequest{
			AgentId: a.ID, Kind: &kind, Limit: &limit,
		})
		if err != nil {
			return false, err
		}
		i := slices.IndexFunc(res.GetData(), func(r *modelsv1.RunModelBase) bool {
			return r.GetCommandId() == commandID
		})
		if i < 0 {
			return false, nil
		}
		found = res.GetData()[i]
		return true, nil
	})
	return found
}

// Snapshots are the agent's snapshots as the worker reported them, newest first.
func (a *Agent) Snapshots(t testing.TB) []*modelsv1.SnapshotModelBase {
	t.Helper()
	limit := int32(listLimit)
	res, err := a.stack.API.Snapshots.SnapshotList(t.Context(), &controllerv1.SnapshotListRequest{
		AgentId: a.ID, Limit: &limit,
	})
	if err != nil {
		t.Fatalf("SnapshotList: %v", err)
	}
	return res.GetData()
}

func (a *Agent) WaitSnapshot(t testing.TB, run *modelsv1.RunModelBase) *modelsv1.SnapshotModelBase {
	t.Helper()
	var snap *modelsv1.SnapshotModelBase
	Until(t, RunTimeout, "worker lists snapshot "+run.GetSnapshotId(), func() (bool, error) {
		for _, s := range a.Snapshots(t) {
			if strings.HasPrefix(s.GetSnapshotId(), run.GetSnapshotId()) ||
				strings.HasPrefix(run.GetSnapshotId(), s.GetSnapshotId()) {
				snap = s
				return true, nil
			}
		}
		return false, nil
	})
	return snap
}

// InPlaceRestore returns the exit code of backup-agent restore --in-place without failing the test.
func (a *Agent) InPlaceRestore(t testing.TB, snapshotID string, sources ...string) (int, string) {
	t.Helper()
	cmd := []string{"backup-agent", "restore", "--snapshot", snapshotID, "--in-place", "--yes"}
	for _, s := range sources {
		cmd = append(cmd, "--source", s)
	}
	return a.ExecCode(t, cmd...)
}

func (a *Agent) RecoveryKit(t testing.TB) []byte {
	t.Helper()
	res, err := a.stack.API.Agents.AgentRecoveryKitGet(t.Context(), &controllerv1.AgentRecoveryKitGetRequest{
		AgentId: a.ID,
	})
	if err != nil {
		t.Fatalf("AgentRecoveryKitGet: %v", err)
	}
	return []byte(res.GetData().GetCiphertext())
}

// RecoverSpec runs backup-agent recover. Env replaces the agent's own environment.
type RecoverSpec struct {
	Snapshot string
	Root     string
	Env      map[string]string
	Args     []string
	Mounts   []Mount
	// User defaults to root, like the UI's command. Any other user gets a world-readable kit.
	User string
	// Yes answers the confirmation; without it recover only prints its plan and exits non-zero.
	Yes bool
}

type Recovered struct {
	Code      int
	Output    string
	Container *tc.DockerContainer
}

// Recover runs recover in a fresh container from the agent's image with only the kit, the
// operator key, an empty state dir and spec.Mounts.
func (a *Agent) Recover(t testing.TB, spec RecoverSpec) Recovered {
	t.Helper()
	cmd := []string{"recover", "--kit", "/kit/kit.age", "--identity", "/kit/operator.key", "--snapshot", spec.Snapshot}
	if spec.Root != "" {
		cmd = append(cmd, "--root", spec.Root)
	}
	if spec.Yes {
		cmd = append(cmd, "--yes")
	}
	cmd = append(cmd, spec.Args...)
	user, kitMode := spec.User, int64(secretFileMode)
	if user == "" {
		user = "0:0"
	} else {
		kitMode = readableByAppUser
	}
	c, code, err := RunToExit(t.Context(), a.spec.Image,
		network.WithNetwork(nil, a.stack.Network),
		withUser(user),
		withMounts(spec.Mounts),
		tc.WithEnv(spec.Env),
		withFiles([]File{
			{Path: "/kit/kit.age", Content: a.RecoveryKit(t), Mode: kitMode},
			{Path: "/kit/operator.key", Content: a.stack.OperatorKey, Mode: kitMode},
		}),
		tc.WithCmd(cmd...),
	)
	t.Cleanup(func() { terminate(t, c) })
	if err != nil {
		t.Fatalf("recover container: %v", err)
	}
	return Recovered{Code: code, Output: Logs(t.Context(), c), Container: c}
}

// RunOnce starts the agent image with the spec's config, env and mounts, runs cmd to its exit
// and returns the exit code and output. It does not create an agent in the controller.
func (s *Stack) RunOnce(t testing.TB, spec AgentSpec, cmd ...string) (int, string) {
	t.Helper()
	if spec.Image == "" {
		spec.Image = AgentImage()
	}
	a := &Agent{ID: "", Name: "", Container: nil, stack: s, spec: spec, token: "unused"}
	c, code, err := RunToExit(t.Context(), spec.Image, a.options(tc.WithCmd(cmd...))...)
	t.Cleanup(func() { terminate(t, c) })
	if err != nil {
		t.Fatalf("run %q: %v", cmd, err)
	}
	return code, Logs(t.Context(), c)
}

func (a *Agent) WaitAlert(t testing.TB, kind modelsv1.DbSchemaAlertKind) *modelsv1.AlertModelBase {
	t.Helper()
	var found *modelsv1.AlertModelBase
	Until(t, AlertTimeout, kind.String()+" alert open", func() (bool, error) {
		alert, open, err := a.openAlert(t.Context(), kind)
		found = alert
		return open, err
	})
	return found
}

func (a *Agent) WaitAlertResolved(t testing.TB, kind modelsv1.DbSchemaAlertKind) {
	t.Helper()
	Until(t, AlertTimeout, kind.String()+" alert resolved", func() (bool, error) {
		_, open, err := a.openAlert(t.Context(), kind)
		return !open, err
	})
}

func (a *Agent) openAlert(
	ctx context.Context,
	kind modelsv1.DbSchemaAlertKind,
) (*modelsv1.AlertModelBase, bool, error) {
	res, err := a.stack.API.Alerts.AlertList(ctx, &controllerv1.AlertListRequest{OpenOnly: true, AgentId: &a.ID})
	if err != nil {
		return nil, false, err
	}
	for _, alert := range res.GetData() {
		if alert.GetKind() == kind {
			return alert, true, nil
		}
	}
	return nil, false, nil
}

func (a *Agent) Stored(t testing.TB) *modelsv1.AgentModelBase {
	t.Helper()
	res, err := a.stack.API.Agents.AgentGet(t.Context(), &controllerv1.AgentGetRequest{AgentId: a.ID})
	if err != nil {
		t.Fatalf("AgentGet: %v", err)
	}
	return res.GetData()
}

func (a *Agent) Tree(t testing.TB, dir string) Tree {
	t.Helper()
	tree, err := CopyTree(t.Context(), a.Container, dir)
	if err != nil {
		t.Fatal(err)
	}
	return tree
}

func (a *Agent) ReadFile(t testing.TB, file string) []byte {
	t.Helper()
	b, err := ReadFile(t.Context(), a.Container, file)
	if err != nil {
		t.Fatal(err)
	}
	return b
}
