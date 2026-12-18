package agent

import (
	"time"

	modelsv1 "proto/models/v1"
	agentv1 "proto/services/agent/v1"

	"backuperrr/controller/internal/x/enumx"
)

const (
	runStatusPrefix   = "DB_SCHEMA_RUN_STATUS_"
	commandTypePrefix = "DB_SCHEMA_COMMAND_TYPE_"
)

func fromProtoSync(req *agentv1.AgentSyncRequest) SyncInput {
	runs := make([]RunReport, 0, len(req.GetRuns()))
	for _, r := range req.GetRuns() {
		runs = append(runs, RunReport{
			ID:         r.GetId(),
			Status:     RunStatus(enumx.ToDB(r.GetStatus().String(), runStatusPrefix)),
			SnapshotID: r.SnapshotId,
			BytesAdded: r.BytesAdded,
			Error:      r.Error,
			StartedAt:  r.GetStartedAt().AsTime(),
			FinishedAt: r.GetFinishedAt().AsTime(),
		})
	}
	return SyncInput{
		App:           req.GetApp(),
		AgentVersion:  req.GetAgentVersion(),
		PolicyVersion: req.GetPolicyVersion(),
		Runs:          runs,
	}
}

func toProtoSync(res SyncResult) *modelsv1.SyncModelResponse {
	out := &modelsv1.SyncModelResponse{Policy: nil, Commands: make([]*modelsv1.SyncModelCommand, 0, len(res.Commands))}
	if p := res.Policy; p != nil {
		version := int32(p.Version)             //nolint:gosec // policy versions stay far below 2^31
		maxAge := int32(p.MaxAge / time.Second) //nolint:gosec // stored from an int32 request field
		out.Policy = &modelsv1.SyncModelPolicy{Version: &version, Schedule: p.Schedule, MaxAgeSeconds: &maxAge}
	}
	for _, c := range res.Commands {
		t, _ := enumx.FromDB[modelsv1.DbSchemaCommandType](
			string(c.Type), commandTypePrefix, modelsv1.DbSchemaCommandType_value)
		out.Commands = append(out.Commands, &modelsv1.SyncModelCommand{Id: c.ID, Type: t})
	}
	return out
}
