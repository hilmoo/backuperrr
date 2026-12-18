package run

import (
	modelsv1 "proto/models/v1"

	"google.golang.org/protobuf/types/known/timestamppb"

	"backuperrr/controller/internal/x/enumx"
)

const statusPrefix = "DB_SCHEMA_RUN_STATUS_"

func toProtoRun(r Run) *modelsv1.RunModelBase {
	status, _ := enumx.FromDB[modelsv1.DbSchemaRunStatus](
		string(r.Status),
		statusPrefix,
		modelsv1.DbSchemaRunStatus_value,
	)
	return &modelsv1.RunModelBase{
		Id:         r.ID,
		AppId:      r.AppID,
		Status:     status,
		SnapshotId: r.SnapshotID,
		BytesAdded: r.BytesAdded,
		Error:      r.Error,
		StartedAt:  timestamppb.New(r.StartedAt),
		FinishedAt: timestamppb.New(r.FinishedAt),
		ReceivedAt: timestamppb.New(r.ReceivedAt),
	}
}
