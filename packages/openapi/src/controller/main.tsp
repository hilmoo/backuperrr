import "@typespec/http";
import "@typespec/openapi";
import "@typespec/openapi3";

import "./auth";
import "./agent";
import "./run";
import "./command";
import "./snapshot";
import "./alert";
import "./system";

using TypeSpec.Http;
using TypeSpec.OpenAPI;

@service(#{ title: "Controller Service" })
@info(#{ version: "0.0.1" })
@doc("Web UI and backupctl API: agents, policies, runs, snapshots, alerts and system status.")
@server("http://localhost:8080/api", "Default server")
namespace ControllerServices;
