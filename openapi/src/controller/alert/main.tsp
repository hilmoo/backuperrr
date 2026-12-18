import "@typespec/http";
import "@typespec/openapi";
import "@typespec/openapi3";

import "../../common/error.tsp";
import "./model.tsp";

using TypeSpec.Http;
using TypeSpec.OpenAPI;

namespace ControllerServices;

@tag("Alert")
interface Alert {
  @doc("List open alerts, newest first.")
  @post
  @route("/services.controller.v1.AlertService/AlertList")
  list(): AlertModel.Base[] | CommonError.ListCommonErrorAuth;
}
