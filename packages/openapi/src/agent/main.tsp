import "@typespec/http";
import "@typespec/openapi";
import "@typespec/openapi3";

import "../common/error.tsp";
import "./model.tsp";
import "./enroll.tsp";

using TypeSpec.Http;
using TypeSpec.OpenAPI;

@service(#{ title: "Agent Service" })
@info(#{ version: "1.0.0" })
@doc("Called by each backup agent. Authenticated with the agent's own bearer token.")
@server("http://localhost:8080/api", "Default server")
namespace AgentServices;

@tag("Agent")
interface Agent {
  @doc("Send the agent's public key so the worker can provision its repo. Safe to repeat.")
  @post
  @route("/services.agent.v1.AgentService/AgentEnroll")
  enroll(@body body: EnrollModel.Request):
    | EnrollModel.Response
    | CommonError.UpdateCommonErrorAuth;

  @doc("Report finished runs and command results; fetch policy, credentials and pending commands.")
  @post
  @route("/services.agent.v1.AgentService/AgentSync")
  sync(@body body: SyncModel.Request):
    | SyncModel.Response
    | CommonError.UpdateCommonErrorAuth;
}
