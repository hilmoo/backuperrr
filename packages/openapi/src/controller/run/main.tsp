import "@typespec/http";
import "@typespec/openapi";
import "@typespec/openapi3";

import "../../common/error.tsp";
import "../../common/connect.tsp";
import "./model.tsp";

using TypeSpec.Http;
using TypeSpec.OpenAPI;

namespace ControllerServices;

@tag("Run")
interface Run {
  @doc("List an agent's runs, newest first.")
  @post
  @route("/services.controller.v1.RunService/RunList")
  list(@body body: RunModel.ListRequest):
    | RunModel.Base[]
    | CommonError.ListCommonErrorAuth;

  @doc("Get one run by its ID.")
  @post
  @route("/services.controller.v1.RunService/RunGet")
  get(@body body: RunModel.Id): RunModel.Base | CommonError.GetCommonErrorAuth;
}
