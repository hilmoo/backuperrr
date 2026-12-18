import "@typespec/http";
import "@typespec/openapi";
import "@typespec/openapi3";

import "../../common/error.tsp";
import "../../common/connect.tsp";
import "./model.tsp";

using TypeSpec.Http;
using TypeSpec.OpenAPI;

namespace ControllerServices;

@tag("Alert")
interface Alert {
  @doc("List alerts, newest first.")
  @post
  @route("/services.controller.v1.AlertService/AlertList")
  list(@body body: AlertModel.ListRequest):
    | AlertModel.Base[]
    | CommonError.ListCommonErrorAuth;

  @doc("Resolve an open alert by hand. It opens again if the condition is reported again.")
  @post
  @route("/services.controller.v1.AlertService/AlertResolve")
  resolve(@body body: AlertModel.Id):
    | CommonConnect.Empty
    | CommonError.UpdateCommonErrorAuth;
}
