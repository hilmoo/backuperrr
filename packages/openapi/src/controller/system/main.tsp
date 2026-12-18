import "@typespec/http";
import "@typespec/openapi";
import "@typespec/openapi3";

import "../../common/error.tsp";
import "../../common/connect.tsp";
import "./model.tsp";

using TypeSpec.Http;
using TypeSpec.OpenAPI;

namespace ControllerServices;

@tag("System")
interface System {
  @doc("Get the health of the worker, controller and notifier.")
  @post
  @route("/services.controller.v1.SystemService/SystemStatus")
  status(): SystemModel.Status | CommonError.GetCommonErrorAuth;

  @doc("Send a test message through every configured notification channel.")
  @post
  @route("/services.controller.v1.SystemService/SystemNotificationTest")
  notificationTest(): CommonConnect.Empty | CommonError.CreateCommonErrorAuth;
}
