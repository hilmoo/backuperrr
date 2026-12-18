import "@typespec/http";
import "@typespec/openapi";
import "@typespec/openapi3";

import "../../common/error.tsp";
import "../../common/connect.tsp";
import "./model.tsp";

using TypeSpec.Http;
using TypeSpec.OpenAPI;

namespace ControllerServices;

@tag("Snapshot")
interface Snapshot {
  @doc("List an agent's snapshots, newest first by first-seen time.")
  @post
  @route("/services.controller.v1.SnapshotService/SnapshotList")
  list(@body body: SnapshotModel.ListRequest):
    | SnapshotModel.Base[]
    | CommonError.ListCommonErrorAuth;
}
