import "@typespec/http";
import "@typespec/openapi";
import "@typespec/openapi3";

import "./auth";

using TypeSpec.Http;
using TypeSpec.OpenAPI;

@service(#{ title: "Core Service" })
@info(#{ version: "1.0.0" })
@doc("backuperrr")
@server("http://localhost:8080/", "Default server")
namespace CoreServices;
