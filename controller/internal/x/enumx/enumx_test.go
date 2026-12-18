package enumx_test

import (
	"testing"

	modelsv1 "proto/models/v1"

	"backuperrr/controller/internal/x/enumx"
)

func TestRoundTrip(t *testing.T) {
	t.Parallel()

	const prefix = "DB_SCHEMA_RUN_STATUS_"
	if got := enumx.ToDB(modelsv1.DbSchemaRunStatus_DB_SCHEMA_RUN_STATUS_FAILED.String(), prefix); got != "failed" {
		t.Fatalf("ToDB = %q, want failed", got)
	}
	got, ok := enumx.FromDB[modelsv1.DbSchemaRunStatus]("failed", prefix, modelsv1.DbSchemaRunStatus_value)
	if !ok || got != modelsv1.DbSchemaRunStatus_DB_SCHEMA_RUN_STATUS_FAILED {
		t.Fatalf("FromDB = %v, %v", got, ok)
	}
	if _, ok = enumx.FromDB[modelsv1.DbSchemaRunStatus]("bogus", prefix, modelsv1.DbSchemaRunStatus_value); ok {
		t.Error("FromDB(bogus) ok = true")
	}
}
