import "@typespec/http";
import "@typespec/openapi";
import "@typespec/openapi3";

import "../../common/error.tsp";
import "../../common/connect.tsp";
import "./model.tsp";

using TypeSpec.Http;
using TypeSpec.OpenAPI;

namespace ControllerServices;

@tag("Auth")
interface Auth {
  @doc("Log in with the admin password, returning a session cookie on success.")
  @post
  @route("/services.controller.v1.AuthService/AuthLogin")
  login(@body body: AuthModel.LoginRequest):
    | AuthModel.Session
    | CommonError.CreateCommonErrorAuth;

  @doc("Get the caller's admin session.")
  @post
  @route("/services.controller.v1.AuthService/AuthMe")
  me(): AuthModel.Session | CommonError.GetCommonErrorAuth;

  @doc("Log out, invalidating the session cookie.")
  @post
  @route("/services.controller.v1.AuthService/AuthLogout")
  logout(): CommonConnect.Empty | CommonError.CreateCommonErrorAuth;
}
