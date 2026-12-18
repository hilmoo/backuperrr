import "@typespec/http";
import "@typespec/openapi";
import "@typespec/openapi3";

import "../../common/error.tsp";
import "../../common/connect.tsp";
import "./model.tsp";

using TypeSpec.Http;
using TypeSpec.OpenAPI;

namespace ControllerServices;

@tag("Agent")
interface Agent {
  @doc("Create an agent with its first policy and return its token once.")
  @post
  @route("/services.controller.v1.AgentService/AgentCreate")
  create(@body body: AgentModel.CreateRequest):
    | AgentModel.CreateResponse
    | CommonError.CreateCommonErrorAuth;

  @doc("List every agent with its active policy and health.")
  @post
  @route("/services.controller.v1.AgentService/AgentList")
  list(): AgentModel.Base[] | CommonError.ListCommonErrorAuth;

  @doc("Get one agent by its ID.")
  @post
  @route("/services.controller.v1.AgentService/AgentGet")
  get(@body body: AgentModel.Id):
    | AgentModel.Base
    | CommonError.GetCommonErrorAuth;

  @doc("Replace an agent's policy; the agent picks it up on its next sync.")
  @post
  @route("/services.controller.v1.AgentService/AgentPolicyUpdate")
  policyUpdate(@body body: AgentModel.PolicyUpdateRequest):
    | AgentModel.Base
    | CommonError.UpdateCommonErrorAuth;

  @doc("Ask the agent to start a backup on its next sync.")
  @post
  @route("/services.controller.v1.AgentService/AgentRunNow")
  runNow(@body body: AgentModel.Id):
    | AgentModel.QueuedCommand
    | CommonError.UpdateCommonErrorAuth;

  @doc("Ask the agent to cancel the run in progress.")
  @post
  @route("/services.controller.v1.AgentService/AgentCancel")
  cancel(@body body: AgentModel.Id):
    | AgentModel.QueuedCommand
    | CommonError.UpdateCommonErrorAuth;

  @doc("Ask the agent to restore a snapshot into its restore directory and verify it.")
  @post
  @route("/services.controller.v1.AgentService/AgentRestore")
  restore(@body body: AgentModel.RestoreRequest):
    | AgentModel.QueuedCommand
    | CommonError.UpdateCommonErrorAuth;

  @doc("Disable an agent: scheduled backups stop and its syncs are rejected. Data stays.")
  @post
  @route("/services.controller.v1.AgentService/AgentDisable")
  disable(@body body: AgentModel.Id):
    | AgentModel.Base
    | CommonError.UpdateCommonErrorAuth;

  @doc("Enable a disabled agent again.")
  @post
  @route("/services.controller.v1.AgentService/AgentEnable")
  enable(@body body: AgentModel.Id):
    | AgentModel.Base
    | CommonError.UpdateCommonErrorAuth;

  @doc("Replace the agent token; the old one stops working immediately.")
  @post
  @route("/services.controller.v1.AgentService/AgentTokenRotate")
  tokenRotate(@body body: AgentModel.Id):
    | AgentModel.TokenResponse
    | CommonError.UpdateCommonErrorAuth;

  @doc("Allow the agent to enroll once more with a new key, after it lost its state directory.")
  @post
  @route("/services.controller.v1.AgentService/AgentEnrollmentReset")
  enrollmentReset(@body body: AgentModel.Id):
    | AgentModel.Base
    | CommonError.UpdateCommonErrorAuth;

  @doc("Get the agent's newest recovery kit.")
  @post
  @route("/services.controller.v1.AgentService/AgentRecoveryKitGet")
  recoveryKitGet(@body body: AgentModel.Id):
    | AgentModel.RecoveryKit
    | CommonError.GetCommonErrorAuth;

  @doc("Record that the operator saved the newest recovery kit.")
  @post
  @route("/services.controller.v1.AgentService/AgentRecoveryKitMarkSaved")
  recoveryKitMarkSaved(@body body: AgentModel.Id):
    | CommonConnect.Empty
    | CommonError.UpdateCommonErrorAuth;

  @doc("Remove a disabled agent from the controller. Its repo is kept on storage.")
  @post
  @route("/services.controller.v1.AgentService/AgentDelete")
  delete(@body body: AgentModel.Id):
    | CommonConnect.Empty
    | CommonError.DeleteCommonErrorAuth;
}
