import "@typespec/openapi";
import "@typespec/openapi3";
import "../_generated/db.augmented.tsp";

namespace SyncModel;

@doc("A finished backup or restore run. The agent picks the ID, so resending a report is harmless.")
model Run {
  @doc("Run identifier chosen by the agent, a UUIDv7.")
  @format("uuid")
  @example("01937b4e-6f1a-7c3e-9d2b-4a5f6e7d8c9b")
  id: string;

  @doc("New data restic added to the repo.")
  @example(41233)
  bytesAdded?: int64;

  @doc("Bytes in the snapshot.")
  @example(52428800)
  totalBytes?: int64;

  @doc("How long the run took.")
  @example(8123)
  durationMs?: int64;

  ...OmitProperties<
    DbSchema.RunRow,
    "id" | "agentId" | "bytesAdded" | "totalBytes" | "durationMs" | "receivedAt"
  >;
}

@doc("What the agent did with a command it received.")
model CommandResult {
  @doc("The ID of the command.")
  @example("01937b4e-6f1a-7c3e-9d2b-4a5f6e7d8c9b")
  id: string;

  @doc("done or failed.")
  status: DbSchema.CommandStatus;

  @doc("Run ID, or why the agent refused.")
  @example("busy")
  result?: string;
}

@doc("The backup policy the agent should follow.")
model Policy is PickProperties<
  DbSchema.PolicyRow,
  "version" | "schedule" | "maxAgeSeconds" | "enabled"
>;

@doc("A command from the fixed list the agent understands.")
model Command is PickProperties<
  DbSchema.CommandRow,
  "id" | "type" | "snapshotId"
>;

@doc("Repo credentials sealed by the worker to the agent's public key.")
model Credentials {
  @doc("Credentials version; the agent reports it back once it has stored them.")
  @example(1)
  version: int64;

  @doc("age ciphertext, ASCII armor.")
  sealed: string;
}

@doc("The agent's periodic check-in: who it is, what it has, and what it has not reported yet.")
model Request {
  @doc("Agent build version.")
  @example("0.1.0")
  agentVersion: string;

  @doc("Host name of the machine the agent runs on.")
  @example("app-host-1")
  hostname: string;

  @doc("Version of the policy the agent has cached; 0 when it has none.")
  @example(7)
  policyVersion: int64;

  @doc("Version of the credentials the agent holds; 0 when it has none.")
  @example(1)
  credentialsVersion: int64;

  @doc("SHA-256 of the agent's local config, as reported.")
  @example("9f86d081884c7d659a2feaa0c55ad015a3bf4f1b2b0b822cd15d6c15b0f00a08")
  configHash: string;

  @doc("The agent's sources and hooks as JSON. Sent only when the hash changed or the controller asked for it.")
  configJson?: string;

  @doc("Queued run reports, oldest first.")
  runs?: Run[];

  @doc("Results of commands received earlier.")
  commandResults?: CommandResult[];
}

@doc("The controller's reply: a newer policy or credentials if there are any, and pending commands.")
model Response {
  @doc("The agent's name, as created in the UI.")
  @example("vaultwarden")
  agentName: string;

  @doc("Set only when the controller has a newer policy than the agent.")
  policy?: Policy;

  @doc("Set only when the controller holds newer credentials than the agent.")
  credentials?: Credentials;

  @doc("True when the controller has no config for this hash and wants the agent to send it.")
  configWanted: boolean;

  @doc("Commands for the agent to run, in order.")
  commands: Command[];
}
