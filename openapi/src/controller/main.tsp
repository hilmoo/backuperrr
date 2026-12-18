import "@typespec/http";
import "@typespec/openapi";
import "@typespec/openapi3";

import "./auth";
import "./app";
import "./run";
import "./alert";

using TypeSpec.Http;
using TypeSpec.OpenAPI;

@service(#{ title: "Controller Service" })
@info(#{ version: "1.0.0" })
@doc("Web UI and backupctl API: apps, policies, run history and alerts.")
@server("http://localhost:8080/api", "Default server")
namespace ControllerServices;
