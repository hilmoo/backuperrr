import "@typespec/openapi";
import "@typespec/openapi3";
import "../../_generated/db.augmented.tsp";

namespace SnapshotModel;

@doc("A snapshot the worker listed in an agent's repo.")
model Base {
  ...OmitProperties<DbSchema.SnapshotRow, "pathsJson" | "tagsJson">;

  @doc("Paths in the snapshot.")
  @example(#["/data"])
  paths: string[];

  @doc("Tags on the snapshot.")
  @example(#["agent:vaultwarden"])
  tags: string[];
}

@doc("A request to list an agent's snapshots, newest first by first-seen time.")
model ListRequest {
  @doc("The ID of the agent.")
  @example("01937b4e-6f1a-7c3e-9d2b-4a5f6e7d8c9b")
  agentId: string;

  @doc("Maximum number of snapshots to return.")
  @example(100)
  @minValue(1)
  @maxValue(1000)
  limit: int32;
}
