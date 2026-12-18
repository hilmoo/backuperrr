import "@typespec/http";
import "@typespec/openapi";
import "@typespec/openapi3";

import "../../common/error.tsp";
import "../../common/connect.tsp";
import "./model.tsp";

using TypeSpec.Http;
using TypeSpec.OpenAPI;

namespace ControllerServices;

@tag("App")
interface App {
  @doc("Register an app with its first policy.")
  @post
  @route("/services.controller.v1.AppService/AppCreate")
  create(@body body: AppModel.CreateRequest):
    | AppModel.Base
    | CommonError.CreateCommonErrorAuth;

  @doc("List every app with its active policy.")
  @post
  @route("/services.controller.v1.AppService/AppList")
  list(): AppModel.Base[] | CommonError.ListCommonErrorAuth;

  @doc("Replace an app's policy; the agent picks it up on its next sync.")
  @post
  @route("/services.controller.v1.AppService/AppPolicyUpdate")
  policyUpdate(@body body: AppModel.PolicyUpdateRequest):
    | AppModel.Base
    | CommonError.UpdateCommonErrorAuth;

  @doc("Ask the app's agent to start a backup on its next sync.")
  @post
  @route("/services.controller.v1.AppService/AppRunNow")
  runNow(@body body: AppModel.Id):
    | CommonConnect.Empty
    | CommonError.UpdateCommonErrorAuth;
}
