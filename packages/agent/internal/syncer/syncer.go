// Package syncer talks to the controller: one AgentSync call carries queued run reports out
// and brings policy changes and commands back.
package syncer

import (
	"context"
	"fmt"
	"time"

	modelsv1 "proto/models/v1"
	agentv1 "proto/services/agent/v1"
	"proto/services/agent/v1/agentv1connect"

	"connectrpc.com/connect/v2"
	"connectrpc.com/connect/v2/connecthttp"
	"google.golang.org/protobuf/types/known/timestamppb"

	"backuperrr/agent/internal/state"
	"backuperrr/pkg/httpx"
)

type CommandType string

const (
	CommandRunNow        CommandType = "run_now"
	CommandCancel        CommandType = "cancel"
	CommandSendInventory CommandType = "send_inventory"
)

type Command struct {
	ID   string
	Type CommandType
}

type Result struct {
	// Policy is set when the controller sent a newer policy; it is already saved to state.
	Policy   *state.Policy
	Commands []Command
}

type Syncer struct {
	app          string
	agentVersion string
	state        *state.Store
	client       agentv1connect.AgentServiceClient
}

// New returns a syncer for controllerURL, the controller's API base (…/api).
func New(controllerURL, token, app, agentVersion string, st *state.Store) *Syncer {
	transport := connecthttp.NewTransport(httpx.NewBearerClient(token), controllerURL)
	return &Syncer{
		app:          app,
		agentVersion: agentVersion,
		state:        st,
		client:       agentv1connect.NewAgentServiceClient(connect.NewClient(transport)),
	}
}

func (s *Syncer) Sync(ctx context.Context) (Result, error) {
	pending, err := s.state.Pending()
	if err != nil {
		return Result{}, err
	}
	cached, _, err := s.state.Policy()
	if err != nil {
		return Result{}, err
	}

	req := &agentv1.AgentSyncRequest{
		App:           s.app,
		AgentVersion:  s.agentVersion,
		PolicyVersion: &cached.Version,
		Runs:          make([]*agentv1.AgentSyncRequest_SyncModelRun, 0, len(pending)),
	}
	ids := make([]string, 0, len(pending))
	for _, r := range pending {
		req.Runs = append(req.Runs, toProtoRun(r))
		ids = append(ids, r.ID)
	}

	res, err := s.client.AgentSync(ctx, req)
	if err != nil {
		return Result{}, fmt.Errorf("sync: %w", err)
	}
	if err = s.state.Ack(ids...); err != nil {
		return Result{}, err
	}

	var out Result
	if p := res.GetData().GetPolicy(); p != nil {
		policy := state.Policy{
			Version:  int64(p.GetVersion()),
			Schedule: p.GetSchedule(),
			MaxAge:   time.Duration(p.GetMaxAgeSeconds()) * time.Second,
		}
		if err = s.state.SavePolicy(policy); err != nil {
			return Result{}, err
		}
		out.Policy = &policy
	}
	for _, c := range res.GetData().GetCommands() {
		out.Commands = append(out.Commands, Command{ID: c.GetId(), Type: commandType(c.GetType())})
	}
	return out, nil
}

func toProtoRun(r state.RunReport) *agentv1.AgentSyncRequest_SyncModelRun {
	run := &agentv1.AgentSyncRequest_SyncModelRun{
		Id:         r.ID,
		Status:     modelsv1.DbSchemaRunStatus_DB_SCHEMA_RUN_STATUS_FAILED,
		StartedAt:  timestamppb.New(r.StartedAt),
		FinishedAt: timestamppb.New(r.FinishedAt),
	}
	if r.Status == state.RunStatusOK {
		run.Status = modelsv1.DbSchemaRunStatus_DB_SCHEMA_RUN_STATUS_OK
		run.SnapshotId = &r.SnapshotID
		run.BytesAdded = &r.BytesAdded
	}
	if r.Error != "" {
		run.Error = &r.Error
	}
	return run
}

func commandType(t modelsv1.DbSchemaCommandType) CommandType {
	switch t {
	case modelsv1.DbSchemaCommandType_DB_SCHEMA_COMMAND_TYPE_RUN_NOW:
		return CommandRunNow
	case modelsv1.DbSchemaCommandType_DB_SCHEMA_COMMAND_TYPE_CANCEL:
		return CommandCancel
	case modelsv1.DbSchemaCommandType_DB_SCHEMA_COMMAND_TYPE_SEND_INVENTORY:
		return CommandSendInventory
	case modelsv1.DbSchemaCommandType_DB_SCHEMA_COMMAND_TYPE_UNSPECIFIED:
	}
	return ""
}
