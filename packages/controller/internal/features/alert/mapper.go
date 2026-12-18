package alert

import (
	modelsv1 "proto/models/v1"

	"google.golang.org/protobuf/types/known/timestamppb"

	"backuperrr/controller/internal/x/enumx"
	"backuperrr/controller/internal/x/timex"
)

func toProtoAlert(a Alert) *modelsv1.AlertModelBase {
	source, _ := enumx.FromDB[modelsv1.DbSchemaAlertSource](
		a.Source, "DB_SCHEMA_ALERT_SOURCE_", modelsv1.DbSchemaAlertSource_value)
	kind, _ := enumx.FromDB[modelsv1.DbSchemaAlertKind](
		a.Kind, "DB_SCHEMA_ALERT_KIND_", modelsv1.DbSchemaAlertKind_value)
	return &modelsv1.AlertModelBase{
		Id:         a.ID,
		AgentId:    a.AgentID,
		Source:     source,
		Kind:       kind,
		Message:    a.Message,
		Count:      new(int32(a.Count)), //nolint:gosec // occurrence counter, far below 2^31
		LastSeenAt: timestamppb.New(a.LastSeenAt),
		ResolvedAt: timex.ProtoPtr(a.ResolvedAt),
		CreatedAt:  timestamppb.New(a.CreatedAt),
		AgentName:  a.AgentName,
	}
}
