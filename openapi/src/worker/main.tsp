import "@typespec/http";
import "@typespec/openapi";
import "@typespec/openapi3";

import "../common/error.tsp";
import "../common/connect.tsp";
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
  @doc("Report first-seen snapshots and problems found by the worker's jobs.")
  @post
  @route("/services.worker.v1.WorkerService/WorkerReport")
  report(@body body: ReportModel.Request):
    | CommonConnect.Empty
    | CommonError.CreateCommonErrorAuth;
}
