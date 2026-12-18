import "@typespec/openapi";
import "@typespec/openapi3";
import "../_generated/db.augmented.tsp";

namespace EnrollModel;

@doc("An agent's first contact: its public key, so the worker can seal credentials to it.")
model Request {
  @doc("age X25519 recipient of the agent's identity.")
  @example("age1ql3z7hjy54pw3hyww5ayyfg7zqgvc7w3j2elw8zmrj2kg5sfn9aqmcac8p")
  publicKey: string;

  @doc("Host name of the machine the agent runs on.")
  @example("app-host-1")
  hostname: string;

  @doc("Agent build version.")
  @example("0.1.0")
  agentVersion: string;
}

@doc("The enrollment state after the call.")
model Response {
  @doc("The agent's name, as created in the UI.")
  @example("vaultwarden")
  agentName: string;

  @doc("Short hash of the accepted public key; it must match what the agent printed.")
  @example("ab12cd34ef56")
  keyFingerprint: string;

  @doc("The agent's status.")
  status: DbSchema.AgentStatus;
}
