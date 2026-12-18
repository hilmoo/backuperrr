import "@typespec/openapi";
import "@typespec/openapi3";
import "../../_generated/db.augmented.tsp";

namespace RunModel;

model Id {
  @doc("The ID of the run.")
  @example("01937b4e-6f1a-7c3e-9d2b-4a5f6e7d8c9b")
  runId: string;
}

@doc("A backup or restore run reported by an agent.")
model Base {
  @doc("New data restic added to the repo.")
  @example(41233)
  bytesAdded?: int64;

  @doc("Bytes in the snapshot.")
  @example(52428800)
  totalBytes?: int64;

  @doc("How long the run took.")
  @example(8123)
  durationMs?: int64;

  ...OmitProperties<DbSchema.RunRow, "bytesAdded" | "totalBytes" | "durationMs">;
}

@doc("A request to list an agent's runs, newest first.")
model ListRequest {
  @doc("The ID of the agent.")
  @example("01937b4e-6f1a-7c3e-9d2b-4a5f6e7d8c9b")
  agentId: string;

  @doc("Only runs of this kind. All kinds when absent.")
  kind?: DbSchema.RunKind;

  @doc("Maximum number of runs to return.")
  @example(50)
  @minValue(1)
  @maxValue(500)
  limit: int32;
}
