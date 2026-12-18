import "@typespec/openapi";
import "@typespec/openapi3";
import "../_generated/db.augmented.tsp";

namespace WorkerSyncModel;

@doc("Credentials the worker made for an enrolled agent, sealed so the controller cannot read them.")
model Provisioned {
  @doc("The ID of the agent.")
  @example("01937b4e-6f1a-7c3e-9d2b-4a5f6e7d8c9b")
  agentId: string;

  @doc("Credentials version the worker sealed.")
  @example(1)
  credentialsVersion: int64;

  @doc("Repo URL, gateway login and agent password, sealed to the agent's key (age, ASCII armor).")
  sealedCredentials: string;

  @doc("Repo locations and the recovery password, sealed to the operator's keys (age, ASCII armor).")
  sealedRecovery: string;
}

@doc("An agent the worker could not provision.")
model ProvisionFailure {
  @doc("The ID of the agent.")
  @example("01937b4e-6f1a-7c3e-9d2b-4a5f6e7d8c9b")
  agentId: string;

  @doc("Why provisioning failed.")
  @example("repo exists; adopt it with backup-worker adopt")
  message: string;
}

@doc("A snapshot the worker has listed, with the time it first saw it.")
model Snapshot {
  @doc("Agent name the repo belongs to.")
  @example("vaultwarden")
  agent: string;

  ...PickProperties<DbSchema.SnapshotRow, "snapshotId" | "takenAt" | "firstSeenAt">;

  @doc("Paths in the snapshot.")
  @example(#["/data"])
  paths?: string[];

  @doc("Tags on the snapshot.")
  @example(#["agent:vaultwarden"])
  tags?: string[];
}

@doc("The current state of a condition the worker watches.")
model Alert {
  @doc("Agent name the alert is about; absent for system-wide alerts.")
  @example("vaultwarden")
  agent?: string;

  ...PickProperties<DbSchema.AlertRow, "kind" | "message">;

  @doc("True while the condition holds; false resolves the open alert.")
  open: boolean;
}

@doc("What the worker did and found since its last sync.")
model Request {
  @doc("Worker build version.")
  @example("0.1.0")
  version: string;

  @doc("Agents provisioned since the last sync.")
  provisioned?: Provisioned[];

  @doc("Agents that could not be provisioned.")
  provisionFailed?: ProvisionFailure[];

  @doc("Snapshots seen for the first time.")
  snapshots?: Snapshot[];

  @doc("Alert states.")
  alerts?: Alert[];
}

@doc("An enrolled agent waiting for its repo and credentials.")
model ProvisionRequest {
  @doc("The ID of the agent.")
  @example("01937b4e-6f1a-7c3e-9d2b-4a5f6e7d8c9b")
  agentId: string;

  ...PickProperties<DbSchema.AgentRow, "name">;

  @doc("The agent's age public key.")
  @example("age1ql3z7hjy54pw3hyww5ayyfg7zqgvc7w3j2elw8zmrj2kg5sfn9aqmcac8p")
  publicKey: string;

  @doc("Credentials version to seal.")
  @example(1)
  credentialsVersion: int64;
}

@doc("An agent the controller knows. The worker only adds repos from this list, never removes.")
model AgentRef {
  @doc("The ID of the agent.")
  @example("01937b4e-6f1a-7c3e-9d2b-4a5f6e7d8c9b")
  agentId: string;

  ...PickProperties<DbSchema.AgentRow, "name" | "status">;

  @doc("A run older than this means the repo is stale.")
  @example(10800)
  maxAgeSeconds: int32;
}

@doc("Retention an agent's policy asks for. The worker keeps at least its own minimum.")
model RetentionRequest {
  @doc("Agent name.")
  @example("vaultwarden")
  name: string;

  ...PickProperties<
    DbSchema.PolicyRow,
    "keepWithinSeconds" | "keepDaily" | "keepWeekly" | "keepMonthly"
  >;
}

@doc("Work for the worker and the list of agents.")
model Response {
  @doc("Enrolled agents waiting for provisioning.")
  provision: ProvisionRequest[];

  @doc("Every agent the controller knows.")
  agents: AgentRef[];

  @doc("Retention requests per agent.")
  retention: RetentionRequest[];
}
