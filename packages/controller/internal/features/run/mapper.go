package run

import (
	modelsv1 "proto/models/v1"

	"google.golang.org/protobuf/types/known/timestamppb"

	"backuperrr/controller/internal/x/enumx"
)

const (
	kindPrefix       = "DB_SCHEMA_RUN_KIND_"
	triggerPrefix    = "DB_SCHEMA_RUN_TRIGGER_"
	statusPrefix     = "DB_SCHEMA_RUN_STATUS_"
	failedStepPrefix = "DB_SCHEMA_RUN_FAILED_STEP_"
)

func toProtoRun(r Run) *modelsv1.RunModelBase {
	kind, _ := enumx.FromDB[modelsv1.DbSchemaRunKind](r.Kind, kindPrefix, modelsv1.DbSchemaRunKind_value)
	trigger, _ := enumx.FromDB[modelsv1.DbSchemaRunTrigger](r.Trigger, triggerPrefix, modelsv1.DbSchemaRunTrigger_value)
	status, _ := enumx.FromDB[modelsv1.DbSchemaRunStatus](r.Status, statusPrefix, modelsv1.DbSchemaRunStatus_value)
	out := &modelsv1.RunModelBase{
		BytesAdded:   r.BytesAdded,
		TotalBytes:   r.TotalBytes,
		DurationMs:   r.DurationMs,
		Id:           r.ID,
		AgentId:      r.AgentID,
		Kind:         kind,
		Trigger:      trigger,
		CommandId:    r.CommandID,
		Status:       status,
		SnapshotId:   r.SnapshotID,
		FilesNew:     narrow(r.FilesNew),
		FilesChanged: narrow(r.FilesChanged),
		TotalFiles:   narrow(r.TotalFiles),
		RestorePath:  r.RestorePath,
		Error:        r.Error,
		Warnings:     r.Warnings,
		StartedAt:    timestamppb.New(r.StartedAt),
		FinishedAt:   timestamppb.New(r.FinishedAt),
		ReceivedAt:   timestamppb.New(r.ReceivedAt),
	}
	if r.FailedStep != nil {
		step, _ := enumx.FromDB[modelsv1.DbSchemaRunFailedStep](
			*r.FailedStep, failedStepPrefix, modelsv1.DbSchemaRunFailedStep_value)
		out.FailedStep = &step
	}
	return out
}

func narrow(v *int64) *int32 {
	if v == nil {
		return nil
	}
	return new(int32(*v)) //nolint:gosec // agents report these from int32 fields
}
