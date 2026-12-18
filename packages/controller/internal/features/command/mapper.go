package command

import (
	modelsv1 "proto/models/v1"

	"google.golang.org/protobuf/types/known/timestamppb"

	"backuperrr/controller/internal/x/enumx"
	"backuperrr/controller/internal/x/timex"
)

const (
	typePrefix   = "DB_SCHEMA_COMMAND_TYPE_"
	statusPrefix = "DB_SCHEMA_COMMAND_STATUS_"
)

func toProtoCommand(c Command) *modelsv1.CommandModelBase {
	t, _ := enumx.FromDB[modelsv1.DbSchemaCommandType](c.Type, typePrefix, modelsv1.DbSchemaCommandType_value)
	status, _ := enumx.FromDB[modelsv1.DbSchemaCommandStatus](
		c.Status,
		statusPrefix,
		modelsv1.DbSchemaCommandStatus_value,
	)
	return &modelsv1.CommandModelBase{
		Id:          c.ID,
		AgentId:     c.AgentID,
		Type:        t,
		SnapshotId:  c.SnapshotID,
		Status:      status,
		Result:      c.Result,
		DeliveredAt: timex.ProtoPtr(c.DeliveredAt),
		FinishedAt:  timex.ProtoPtr(c.FinishedAt),
		CreatedAt:   timestamppb.New(c.CreatedAt),
	}
}
