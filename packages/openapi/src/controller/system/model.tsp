import "@typespec/openapi";
import "@typespec/openapi3";
import "../../_generated/db.augmented.tsp";

namespace SystemModel;

@doc("Health of the parts that watch the backups.")
model Status {
  @doc("When the worker last synced. Absent if it never did.")
  workerLastSyncAt?: utcDateTime;

  @doc("Version the worker reported.")
  @example("0.1.0")
  workerVersion?: string;

  @doc("True when the worker has not synced within the expected interval.")
  workerMissing: boolean;

  @doc("Controller build version.")
  @example("0.1.0")
  controllerVersion: string;

  @doc("Configured notification channels. Empty means failures go unnoticed.")
  @example(#["discord"])
  notifierChannels: string[];

  @doc("Controller URL as agents and people reach it, used in snippets and notifications.")
  @example("https://backup.example.com")
  publicUrl: string;

  @doc("Agent image reference for the docker commands the UI shows.")
  @example("backuperrr-agent:latest")
  agentImage: string;
}
