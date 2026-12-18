import "@typespec/openapi";
import "@typespec/openapi3";
import "../../_generated/db.augmented.tsp";

namespace AgentModel;

model Id {
  @doc("The ID of the agent.")
  @example("01937b4e-6f1a-7c3e-9d2b-4a5f6e7d8c9b")
  agentId: string;
}

@doc("The policy an agent follows: when to back up, and the retention it asks the worker for.")
model Policy is PickProperties<
  DbSchema.PolicyRow,
  | "version"
  | "schedule"
  | "maxAgeSeconds"
  | "enabled"
  | "keepWithinSeconds"
  | "keepDaily"
  | "keepWeekly"
  | "keepMonthly"
>;

@doc("The newest finished backup run of an agent.")
model LastBackup is PickProperties<
  DbSchema.RunRow,
  "id" | "status" | "snapshotId" | "finishedAt"
>;

@doc("An agent: one host-side process, one repo, one gateway login.")
model Base {
  ...OmitProperties<DbSchema.AgentRow, "tokenHash" | "sealedCredentials">;

  @doc("The active policy.")
  policy: Policy;

  @doc("The newest finished backup run. Absent before the first one.")
  lastBackup?: LastBackup;

  @doc("Number of open alerts about this agent.")
  @example(0)
  openAlerts: int32;

  @doc("True while a recovery kit exists that has not been downloaded.")
  recoveryKitPending: boolean;
}

@doc("A request to create an agent with its first policy. The controller generates the token.")
model CreateRequest {
  ...PickProperties<DbSchema.AgentRow, "name">;
  ...PickProperties<DbSchema.PolicyRow, "schedule" | "maxAgeSeconds">;
}

@doc("A new agent and its token. The token is shown only once.")
model CreateResponse {
  @doc("The new agent.")
  agent: Base;

  @doc("The agent token. Only its hash is stored, so it cannot be shown again.")
  @example("pV3x1h0n4a1bZ8m2Qe4rT6yU8iO0pA2sD4fG6hJ8kL0")
  token: string;
}

@doc("A request to change an agent's policy. The version is bumped by the server.")
model PolicyUpdateRequest {
  ...Id;
  ...PickProperties<
    DbSchema.PolicyRow,
    | "schedule"
    | "maxAgeSeconds"
    | "enabled"
    | "keepWithinSeconds"
    | "keepDaily"
    | "keepWeekly"
    | "keepMonthly"
  >;
}

@doc("A request to restore a snapshot into the agent's restore directory.")
model RestoreRequest {
  ...Id;

  @doc("Restic snapshot ID; it must belong to this agent.")
  @example("0330d98e")
  snapshotId: string;
}

@doc("A command queued for the agent's next sync.")
model QueuedCommand {
  @doc("The ID of the command, to follow its status.")
  @example("01937b4e-6f1a-7c3e-9d2b-4a5f6e7d8c9b")
  commandId: string;
}

@doc("A new agent token. It is shown only once.")
model TokenResponse {
  @doc("The agent token.")
  @example("pV3x1h0n4a1bZ8m2Qe4rT6yU8iO0pA2sD4fG6hJ8kL0")
  token: string;
}

@doc("The newest recovery kit of an agent: repo locations and the recovery password, sealed to the operator's age keys.")
model RecoveryKit {
  @doc("The agent's name, for the file name.")
  @example("vaultwarden")
  agentName: string;

  ...PickProperties<
    DbSchema.RecoveryKitRow,
    "ciphertext" | "credentialsVersion" | "downloadedAt" | "createdAt"
  >;
}
