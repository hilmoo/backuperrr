package agentsync

import (
	"time"

	modelsv1 "proto/models/v1"
	agentv1 "proto/services/agent/v1"

	"backuperrr/controller/internal/x/enumx"
)

const (
	runKindPrefix       = "DB_SCHEMA_RUN_KIND_"
	runTriggerPrefix    = "DB_SCHEMA_RUN_TRIGGER_"
	runStatusPrefix     = "DB_SCHEMA_RUN_STATUS_"
	runFailedStepPrefix = "DB_SCHEMA_RUN_FAILED_STEP_"
	commandTypePrefix   = "DB_SCHEMA_COMMAND_TYPE_"
	commandStatusPrefix = "DB_SCHEMA_COMMAND_STATUS_"
	agentStatusPrefix   = "DB_SCHEMA_AGENT_STATUS_"
)

func fromProtoSync(req *agentv1.AgentSyncRequest) SyncInput {
	runs := make([]RunReport, 0, len(req.GetRuns()))
	for _, r := range req.GetRuns() {
		var failedStep *string
		if r.FailedStep != nil {
			failedStep = new(enumx.ToDB(r.GetFailedStep().String(), runFailedStepPrefix))
		}
		runs = append(runs, RunReport{
			ID:           r.GetId(),
			Kind:         RunKind(enumx.ToDB(r.GetKind().String(), runKindPrefix)),
			Trigger:      RunTrigger(enumx.ToDB(r.GetTrigger().String(), runTriggerPrefix)),
			CommandID:    r.CommandId,
			Status:       RunStatus(enumx.ToDB(r.GetStatus().String(), runStatusPrefix)),
			FailedStep:   failedStep,
			SnapshotID:   r.SnapshotId,
			BytesAdded:   r.BytesAdded,
			FilesNew:     widen(r.FilesNew),
			FilesChanged: widen(r.FilesChanged),
			TotalFiles:   widen(r.TotalFiles),
			TotalBytes:   r.TotalBytes,
			DurationMs:   r.DurationMs,
			RestorePath:  r.RestorePath,
			Error:        r.Error,
			Warnings:     r.Warnings,
			StartedAt:    r.GetStartedAt().AsTime(),
			FinishedAt:   r.GetFinishedAt().AsTime(),
		})
	}
	results := make([]CommandResult, 0, len(req.GetCommandResults()))
	for _, c := range req.GetCommandResults() {
		results = append(results, CommandResult{
			ID:     c.GetId(),
			Status: CommandStatus(enumx.ToDB(c.GetStatus().String(), commandStatusPrefix)),
			Result: c.Result,
		})
	}
	return SyncInput{
		AgentVersion:       req.GetAgentVersion(),
		Hostname:           req.GetHostname(),
		PolicyVersion:      req.GetPolicyVersion(),
		CredentialsVersion: req.GetCredentialsVersion(),
		ConfigHash:         req.GetConfigHash(),
		ConfigJSON:         req.ConfigJson,
		Runs:               runs,
		CommandResults:     results,
	}
}

func toProtoSync(res SyncResult) *modelsv1.SyncModelResponse {
	out := &modelsv1.SyncModelResponse{
		AgentName:    res.AgentName,
		ConfigWanted: res.ConfigWanted,
		Commands:     make([]*modelsv1.SyncModelCommand, 0, len(res.Commands)),
	}
	if p := res.Policy; p != nil {
		out.Policy = &modelsv1.SyncModelPolicy{
			Version:       new(int32(p.Version)), //nolint:gosec // policy versions stay far below 2^31
			Schedule:      p.Schedule,
			MaxAgeSeconds: new(int32(p.MaxAge / time.Second)), //nolint:gosec // stored from an int32 request field
			Enabled:       p.Enabled,
		}
	}
	if c := res.Credentials; c != nil {
		out.Credentials = &modelsv1.SyncModelCredentials{Version: &c.Version, Sealed: c.Sealed}
	}
	for _, c := range res.Commands {
		t, _ := enumx.FromDB[modelsv1.DbSchemaCommandType](
			string(c.Type), commandTypePrefix, modelsv1.DbSchemaCommandType_value)
		out.Commands = append(out.Commands, &modelsv1.SyncModelCommand{Id: c.ID, Type: t, SnapshotId: c.SnapshotID})
	}
	return out
}

func toProtoEnroll(res EnrollResult) *modelsv1.EnrollModelResponse {
	status, _ := enumx.FromDB[modelsv1.DbSchemaAgentStatus](
		string(res.Status), agentStatusPrefix, modelsv1.DbSchemaAgentStatus_value)
	return &modelsv1.EnrollModelResponse{
		AgentName:      res.AgentName,
		KeyFingerprint: res.KeyFingerprint,
		Status:         status,
	}
}

func widen(v *int32) *int64 {
	if v == nil {
		return nil
	}
	return new(int64(*v))
}
