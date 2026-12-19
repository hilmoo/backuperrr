package syncer

import (
	"testing"

	modelsv1 "proto/models/v1"
)

func TestFromProtoDropsCommandsWhoseIDIsNotAUUID(t *testing.T) {
	t.Parallel()
	const valid = "01936b2e-8f3a-7c1d-9e2f-0a1b2c3d4e5f"
	cancel := modelsv1.DbSchemaCommandType_DB_SCHEMA_COMMAND_TYPE_CANCEL
	var commands []*modelsv1.SyncModelCommand
	for _, id := range []string{valid, "../../escaped", "../credentials", "", "01936B2E-8F3A-7C1D-9E2F-0A1B2C3D4E5F"} {
		c := new(modelsv1.SyncModelCommand)
		c.Id, c.Type = id, cancel
		commands = append(commands, c)
	}
	res := new(modelsv1.SyncModelResponse)
	res.Commands = commands

	got := fromProto(res)

	if len(got.Commands) != 1 || got.Commands[0].ID != valid {
		t.Errorf("Commands = %+v, want only %s", got.Commands, valid)
	}
	if got.DroppedCommands != 4 {
		t.Errorf("DroppedCommands = %d, want 4", got.DroppedCommands)
	}
}
