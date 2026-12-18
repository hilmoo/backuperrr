import "@typespec/openapi";
import "@typespec/openapi3";
import "../_generated/db.augmented.tsp";

namespace SyncModel;

@doc("A finished backup run. The agent picks the ID, so resending a report is harmless.")
model Run {
  @doc("Run identifier chosen by the agent, a UUIDv7.")
  @format("uuid")
  @example("01937b4e-6f1a-7c3e-9d2b-4a5f6e7d8c9b")
  id: string;

  @doc("New data restic added to the repo.")
  @example(41233)
  bytesAdded?: int64;

  ...OmitProperties<DbSchema.RunRow, "id" | "appId" | "bytesAdded" | "receivedAt">;
}

@doc("The backup policy the agent should follow.")
model Policy is PickProperties<
  DbSchema.PolicyRow,
  "version" | "schedule" | "maxAgeSeconds"
>;

@doc("A command from the fixed list the agent understands.")
model Command is PickProperties<DbSchema.CommandRow, "id" | "type">;

@doc("The agent's periodic check-in: who it is, what it has, and the runs it has not reported yet.")
model Request {
  @doc("App name the agent backs up. Must match the app its token belongs to.")
  @example("vaultwarden")
  app: string;

  @doc("Agent build version.")
  @example("0.1.0")
  agentVersion: string;

  @doc("Version of the policy the agent has cached; 0 when it has none.")
  @example(7)
  policyVersion: int64;

  @doc("Queued run reports, oldest first.")
  runs?: Run[];
}

@doc("The controller's reply: a newer policy if there is one, and pending commands.")
model Response {
  @doc("Set only when the controller has a newer policy than the agent.")
  policy?: Policy;

  @doc("Commands for the agent to run, in order.")
  commands: Command[];
}
