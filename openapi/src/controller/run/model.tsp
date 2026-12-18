import "@typespec/openapi";
import "@typespec/openapi3";
import "../../_generated/db.augmented.tsp";

namespace RunModel;

@doc("A backup run reported by an agent.")
model Base {
  @doc("New data restic added to the repo.")
  @example(41233)
  bytesAdded?: int64;

  ...OmitProperties<DbSchema.RunRow, "bytesAdded">;
}

@doc("A request to list an app's runs, newest first.")
model ListRequest {
  @doc("The ID of the app.")
  @example("01937b4e-6f1a-7c3e-9d2b-4a5f6e7d8c9b")
  appId: string;

  @doc("Maximum number of runs to return.")
  @example(50)
  @minValue(1)
  @maxValue(500)
  limit: int32;
}
