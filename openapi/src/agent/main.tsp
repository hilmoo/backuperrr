import "@typespec/http";
import "@typespec/openapi";
import "@typespec/openapi3";

import "../common/error.tsp";
import "./model.tsp";

using TypeSpec.Http;
using TypeSpec.OpenAPI;

@service(#{ title: "Agent Service" })
@info(#{ version: "1.0.0" })
@doc("Called by each app's backup agent. Authenticated with the agent's own bearer token.")
@server("http://localhost:8080/api", "Default server")
namespace AgentServices;

@tag("Agent")
interface Agent {
  @doc("Report finished runs and fetch policy changes and pending commands.")
  @post
  @route("/services.agent.v1.AgentService/AgentSync")
  sync(@body body: SyncModel.Request):
    | SyncModel.Response
    | CommonError.CreateCommonErrorAuth;
}
