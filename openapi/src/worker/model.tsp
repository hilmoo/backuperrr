import "@typespec/openapi";
import "@typespec/openapi3";
import "../_generated/db.augmented.tsp";

namespace ReportModel;

@doc("A snapshot the worker has listed, with the time it first saw it.")
model Snapshot {
  @doc("App name the repo belongs to.")
  @example("vaultwarden")
  app: string;

  ...PickProperties<DbSchema.SnapshotRow, "snapshotId" | "takenAt" | "firstSeenAt">;
}

@doc("A problem the worker found.")
model Alert {
  @doc("App name the alert is about; empty for system-wide alerts.")
  @example("vaultwarden")
  app?: string;

  ...PickProperties<DbSchema.AlertRow, "kind" | "message">;
}

@doc("What the worker found since its last report.")
model Request {
  @doc("Snapshots seen for the first time.")
  snapshots?: Snapshot[];

  @doc("New problems.")
  alerts?: Alert[];
}
