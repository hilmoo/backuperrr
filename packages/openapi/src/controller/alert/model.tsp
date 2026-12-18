import "@typespec/openapi";
import "@typespec/openapi3";
import "../../_generated/db.augmented.tsp";

namespace AlertModel;

model Id {
  @doc("The ID of the alert.")
  @example("01937b4e-6f1a-7c3e-9d2b-4a5f6e7d8c9b")
  alertId: string;
}

@doc("Something that needs attention, raised by the controller, the worker or an agent.")
model Base {
  ...OmitProperties<DbSchema.AlertRow, "notifiedAt" | "resolveNotifiedAt">;

  @doc("Name of the agent the alert is about. Absent for system-wide alerts.")
  @example("vaultwarden")
  agentName?: string;
}

@doc("A request to list alerts, newest first.")
model ListRequest {
  @doc("Only open alerts when true; open and resolved when false.")
  openOnly: boolean;

  @doc("Only alerts about this agent. All agents when absent.")
  @example("01937b4e-6f1a-7c3e-9d2b-4a5f6e7d8c9b")
  agentId?: string;
}
