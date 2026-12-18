import "@typespec/http";
import "@typespec/openapi";
import "@typespec/openapi3";

import "../../common/error.tsp";
import "./model.tsp";

using TypeSpec.Http;
using TypeSpec.OpenAPI;

namespace ControllerServices;

@tag("Run")
interface Run {
  @doc("List an app's backup runs, newest first.")
  @post
  @route("/services.controller.v1.RunService/RunList")
  list(@body body: RunModel.ListRequest):
    | RunModel.Base[]
    | CommonError.ListCommonErrorAuth;
}
