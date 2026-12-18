import "@typespec/openapi";
import "@typespec/openapi3";
import "../../_generated/db.augmented.tsp";

namespace AppModel;

model Id {
  @doc("The ID of the app.")
  @example("01937b4e-6f1a-7c3e-9d2b-4a5f6e7d8c9b")
  appId: string;
}

@doc("The backup policy an app's agent follows.")
model Policy is PickProperties<
  DbSchema.PolicyRow,
  "version" | "schedule" | "maxAgeSeconds"
>;

@doc("An app backed up by its own agent.")
model Base {
  ...OmitProperties<DbSchema.AppRow, "tokenHash">;

  @doc("The active policy.")
  policy: Policy;
}

@doc("A request to register an app. backupctl generates the token and sends only its hash.")
model CreateRequest {
  ...PickProperties<DbSchema.AppRow, "name" | "tokenHash">;
  ...PickProperties<DbSchema.PolicyRow, "schedule" | "maxAgeSeconds">;
}

@doc("A request to change an app's policy. The version is bumped by the server.")
model PolicyUpdateRequest {
  ...Id;
  ...PickProperties<DbSchema.PolicyRow, "schedule" | "maxAgeSeconds">;
}
