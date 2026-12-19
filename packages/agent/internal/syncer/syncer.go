package syncer

import (
	"context"
	"fmt"
	"regexp"
	"strings"
	"unicode/utf8"

	modelsv1 "proto/models/v1"
	agentv1 "proto/services/agent/v1"
	"proto/services/agent/v1/agentv1connect"

	"connectrpc.com/connect/v2"
	"connectrpc.com/connect/v2/connecthttp"
	"google.golang.org/protobuf/types/known/timestamppb"

	"backuperrr/agent/internal/state"
	"backuperrr/pkg/httpx"
	"backuperrr/pkg/synclimit"
)

var commandIDPattern = regexp.MustCompile(`^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$`)

type CommandType string

const (
	CommandRunNow  CommandType = "run_now"
	CommandCancel  CommandType = "cancel"
	CommandRestore CommandType = "restore"
)

type Command struct {
	ID         string
	Type       CommandType
	SnapshotID string
}

type Credentials struct {
	Version int64
	Sealed  string
}

type Request struct {
	Hostname           string
	PolicyVersion      int64
	CredentialsVersion int64
	ConfigHash         string
	ConfigJSON         *string
}

type Result struct {
	AgentName    string
	Policy       *state.Policy
	Credentials  *Credentials
	ConfigWanted bool
	Commands     []Command
	// DroppedCommands counts commands whose ID is not a UUID; they are not in Commands.
	DroppedCommands int
}

type EnrollResult struct {
	AgentName      string
	KeyFingerprint string
	Status         string
}

type Syncer struct {
	agentVersion string
	state        *state.Store
	client       agentv1connect.AgentServiceClient
}

// New returns a syncer for controllerURL, the controller's API base (…/api).
func New(controllerURL, token, agentVersion string, st *state.Store) *Syncer {
	transport := connecthttp.NewTransport(httpx.NewBearerClient(token), controllerURL)
	return &Syncer{
		agentVersion: agentVersion,
		state:        st,
		client:       agentv1connect.NewAgentServiceClient(connect.NewClient(transport)),
	}
}

func (s *Syncer) Enroll(ctx context.Context, publicKey, hostname string) (EnrollResult, error) {
	res, err := s.client.AgentEnroll(ctx, &agentv1.AgentEnrollRequest{
		PublicKey:    publicKey,
		Hostname:     hostname,
		AgentVersion: s.agentVersion,
	})
	if err != nil {
		return EnrollResult{}, fmt.Errorf("enroll: %w", err)
	}
	d := res.GetData()
	return EnrollResult{
		AgentName:      d.GetAgentName(),
		KeyFingerprint: d.GetKeyFingerprint(),
		Status:         statusName(d.GetStatus()),
	}, nil
}

// Sync sends at most synclimit.MaxRuns reports and synclimit.MaxCommandResults results, oldest
// first; the rest wait for the next sync. It removes what it sent once the controller has stored
// it. It does not save the returned policy.
func (s *Syncer) Sync(ctx context.Context, in Request) (Result, error) {
	pending, err := s.state.Pending()
	if err != nil {
		return Result{}, err
	}
	results, err := s.state.PendingResults()
	if err != nil {
		return Result{}, err
	}
	pending = pending[:min(len(pending), synclimit.MaxRuns)]
	results = results[:min(len(results), synclimit.MaxCommandResults)]
	req := &agentv1.AgentSyncRequest{
		AgentVersion:       s.agentVersion,
		Hostname:           in.Hostname,
		PolicyVersion:      &in.PolicyVersion,
		CredentialsVersion: &in.CredentialsVersion,
		ConfigHash:         in.ConfigHash,
		ConfigJson:         in.ConfigJSON,
		Runs:               make([]*agentv1.AgentSyncRequest_SyncModelRun, 0, len(pending)),
		CommandResults:     make([]*agentv1.AgentSyncRequest_SyncModelCommandResult, 0, len(results)),
	}
	runIDs := make([]string, 0, len(pending))
	for _, r := range pending {
		req.Runs = append(req.Runs, toProtoRun(r))
		runIDs = append(runIDs, r.ID)
	}
	resultIDs := make([]string, 0, len(results))
	for _, r := range results {
		req.CommandResults = append(req.CommandResults, toProtoResult(r))
		resultIDs = append(resultIDs, r.ID)
	}

	res, err := s.client.AgentSync(ctx, req)
	if err != nil {
		return Result{}, fmt.Errorf("sync: %w", err)
	}
	if err = s.state.Ack(runIDs...); err != nil {
		return Result{}, err
	}
	if err = s.state.AckResults(resultIDs...); err != nil {
		return Result{}, err
	}
	return fromProto(res.GetData()), nil
}

func fromProto(d *modelsv1.SyncModelResponse) Result {
	out := Result{
		AgentName:       d.GetAgentName(),
		Policy:          nil,
		Credentials:     nil,
		ConfigWanted:    d.GetConfigWanted(),
		Commands:        make([]Command, 0, len(d.GetCommands())),
		DroppedCommands: 0,
	}
	if p := d.GetPolicy(); p != nil {
		out.Policy = &state.Policy{
			Version:  int64(p.GetVersion()),
			Schedule: p.GetSchedule(),
			Enabled:  p.GetEnabled(),
		}
	}
	if c := d.GetCredentials(); c != nil {
		out.Credentials = &Credentials{Version: c.GetVersion(), Sealed: c.GetSealed()}
	}
	for _, c := range d.GetCommands() {
		if !commandIDPattern.MatchString(c.GetId()) {
			out.DroppedCommands++
			continue
		}
		out.Commands = append(out.Commands, Command{
			ID: c.GetId(), Type: commandType(c.GetType()), SnapshotID: c.GetSnapshotId(),
		})
	}
	return out
}

func toProtoRun(r state.RunReport) *agentv1.AgentSyncRequest_SyncModelRun {
	run := &agentv1.AgentSyncRequest_SyncModelRun{
		Id:           r.ID,
		BytesAdded:   &r.BytesAdded,
		TotalBytes:   &r.TotalBytes,
		DurationMs:   &r.DurationMs,
		Kind:         modelsv1.DbSchemaRunKind_DB_SCHEMA_RUN_KIND_BACKUP,
		Trigger:      trigger(r.Trigger),
		CommandId:    optional(r.CommandID),
		Status:       modelsv1.DbSchemaRunStatus_DB_SCHEMA_RUN_STATUS_FAILED,
		FailedStep:   nil,
		SnapshotId:   optional(r.SnapshotID),
		FilesNew:     narrow(r.FilesNew),
		FilesChanged: narrow(r.FilesChanged),
		TotalFiles:   narrow(r.TotalFiles),
		RestorePath:  optional(r.RestorePath),
		Error:        optional(truncateUTF8(r.Error, synclimit.MaxReportTextBytes)),
		Warnings:     optional(truncateUTF8(r.Warnings, synclimit.MaxReportTextBytes)),
		StartedAt:    timestamppb.New(r.StartedAt),
		FinishedAt:   timestamppb.New(r.FinishedAt),
	}
	if r.Kind == "restore" {
		run.Kind = modelsv1.DbSchemaRunKind_DB_SCHEMA_RUN_KIND_RESTORE
	}
	if r.Status == "ok" {
		run.Status = modelsv1.DbSchemaRunStatus_DB_SCHEMA_RUN_STATUS_OK
	}
	if r.FailedStep != "" {
		name := "DB_SCHEMA_RUN_FAILED_STEP_" + strings.ToUpper(r.FailedStep)
		run.FailedStep = new(modelsv1.DbSchemaRunFailedStep(modelsv1.DbSchemaRunFailedStep_value[name]))
	}
	return run
}

func toProtoResult(r state.CommandResult) *agentv1.AgentSyncRequest_SyncModelCommandResult {
	status := modelsv1.DbSchemaCommandStatus_DB_SCHEMA_COMMAND_STATUS_FAILED
	if r.Status == "done" {
		status = modelsv1.DbSchemaCommandStatus_DB_SCHEMA_COMMAND_STATUS_DONE
	}
	return &agentv1.AgentSyncRequest_SyncModelCommandResult{Id: r.ID, Status: status, Result: optional(r.Result)}
}

func trigger(t string) modelsv1.DbSchemaRunTrigger {
	switch t {
	case "manual":
		return modelsv1.DbSchemaRunTrigger_DB_SCHEMA_RUN_TRIGGER_MANUAL
	case "retry":
		return modelsv1.DbSchemaRunTrigger_DB_SCHEMA_RUN_TRIGGER_RETRY
	default:
		return modelsv1.DbSchemaRunTrigger_DB_SCHEMA_RUN_TRIGGER_SCHEDULE
	}
}

func commandType(t modelsv1.DbSchemaCommandType) CommandType {
	switch t {
	case modelsv1.DbSchemaCommandType_DB_SCHEMA_COMMAND_TYPE_RUN_NOW:
		return CommandRunNow
	case modelsv1.DbSchemaCommandType_DB_SCHEMA_COMMAND_TYPE_CANCEL:
		return CommandCancel
	case modelsv1.DbSchemaCommandType_DB_SCHEMA_COMMAND_TYPE_RESTORE:
		return CommandRestore
	case modelsv1.DbSchemaCommandType_DB_SCHEMA_COMMAND_TYPE_UNSPECIFIED:
	}
	return ""
}

func statusName(s modelsv1.DbSchemaAgentStatus) string {
	switch s {
	case modelsv1.DbSchemaAgentStatus_DB_SCHEMA_AGENT_STATUS_PENDING:
		return "pending"
	case modelsv1.DbSchemaAgentStatus_DB_SCHEMA_AGENT_STATUS_ENROLLED:
		return "enrolled"
	case modelsv1.DbSchemaAgentStatus_DB_SCHEMA_AGENT_STATUS_READY:
		return "ready"
	case modelsv1.DbSchemaAgentStatus_DB_SCHEMA_AGENT_STATUS_DISABLED:
		return "disabled"
	case modelsv1.DbSchemaAgentStatus_DB_SCHEMA_AGENT_STATUS_UNSPECIFIED:
	}
	return "unknown"
}

func optional(s string) *string {
	if s == "" {
		return nil
	}
	return &s
}

func narrow(v int64) *int32 {
	return new(int32(min(v, int64(^uint32(0)>>1)))) //nolint:gosec // clamped to int32 range
}

// truncateUTF8 cuts s to at most maxBytes without splitting a UTF-8 sequence.
func truncateUTF8(s string, maxBytes int) string {
	if len(s) <= maxBytes {
		return s
	}
	cut := maxBytes
	for cut > 0 && !utf8.RuneStart(s[cut]) {
		cut--
	}
	return s[:cut]
}
