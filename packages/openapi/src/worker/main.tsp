import "@typespec/http";
import "@typespec/openapi";
import "@typespec/openapi3";

import "../common/error.tsp";
import "./model.tsp";

using TypeSpec.Http;
using TypeSpec.OpenAPI;

@service(#{ title: "Worker Service" })
@info(#{ version: "1.0.0" })
@doc("Called by the maintenance worker. Authenticated with WORKER_TOKEN.")
@server("http://localhost:8080/api", "Default server")
namespace WorkerServices;

@tag("Worker")
interface Worker {
  @doc("Report provisioning results, first-seen snapshots and alert states; fetch agents to provision.")
  @post
  @route("/services.worker.v1.WorkerService/WorkerSync")
  sync(@body body: WorkerSyncModel.Request):
    | WorkerSyncModel.Response
    | CommonError.UpdateCommonErrorAuth;
}
