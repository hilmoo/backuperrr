import "@typespec/openapi";
import "@typespec/openapi3";
import "../../_generated/db.augmented.tsp";

namespace AuthModel;

@doc("Authenticate as the admin.")
model LoginRequest {
  @doc("The admin password.")
  @example("hunter2-correct-horse")
  password: string;
}

@doc("The admin session of the caller.")
model Session is PickProperties<DbSchema.SessionRow, "expiresAt" | "createdAt">;
