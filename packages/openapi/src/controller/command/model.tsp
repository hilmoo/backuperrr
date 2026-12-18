import "@typespec/openapi";
import "@typespec/openapi3";
import "../../_generated/db.augmented.tsp";

namespace CommandModel;

@doc("A command sent to an agent and what became of it.")
model Base is DbSchema.CommandRow;

@doc("A request to list an agent's commands, newest first.")
model ListRequest {
  @doc("The ID of the agent.")
  @example("01937b4e-6f1a-7c3e-9d2b-4a5f6e7d8c9b")
  agentId: string;

  @doc("Maximum number of commands to return.")
  @example(20)
  @minValue(1)
  @maxValue(200)
  limit: int32;
}
