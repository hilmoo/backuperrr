import "@typespec/openapi";
import "@typespec/openapi3";
import "../../_generated/db.augmented.tsp";

namespace AlertModel;

@doc("Something that needs attention, raised by the controller, the worker or an agent.")
model Base is DbSchema.AlertRow;
