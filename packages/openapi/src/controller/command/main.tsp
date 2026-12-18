import "@typespec/http";
import "@typespec/openapi";
import "@typespec/openapi3";

import "../../common/error.tsp";
import "../../common/connect.tsp";
import "./model.tsp";

using TypeSpec.Http;
using TypeSpec.OpenAPI;

namespace ControllerServices;

@tag("Command")
interface Command {
  @doc("List an agent's commands, newest first.")
  @post
  @route("/services.controller.v1.CommandService/CommandList")
  list(@body body: CommandModel.ListRequest):
    | CommandModel.Base[]
    | CommonError.ListCommonErrorAuth;
}
