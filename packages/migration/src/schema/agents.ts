import { integer, sqliteTable, text } from "drizzle-orm/sqlite-core";
import { createdAt, id } from "./_columns";

export const agents = sqliteTable("agents", {
  ...id(),
  // Agent name. Also the restic repo folder and the gateway login.
  // @example "vaultwarden"
  name: text("name").notNull().unique(),
  // Hash of the token the agent presents on enroll and sync.
  tokenHash: text("token_hash").notNull().unique(),
  // pending: created, never seen. enrolled: sent its public key, waiting for the worker. ready: credentials delivered. disabled: syncs are rejected.
  status: text("status", { enum: ["pending", "enrolled", "ready", "disabled"] })
    .notNull()
    .default("pending"),
  // age X25519 recipient the agent sent on enroll.
  // @example "age1ql3z7hjy54pw3hyww5ayyfg7zqgvc7w3j2elw8zmrj2kg5sfn9aqmcac8p"
  publicKey: text("public_key"),
  // Short hash of the public key, printed by the agent at start so the operator can compare.
  // @example "ab12cd34ef56"
  keyFingerprint: text("key_fingerprint"),
  // When the agent last enrolled with a new key. Null before the first enrollment.
  enrolledAt: integer("enrolled_at", { mode: "timestamp" }),
  // When the agent last received credentials. Null until provisioned.
  readyAt: integer("ready_at", { mode: "timestamp" }),
  // When the operator allowed the agent to enroll once more with a new key. Null when not allowed.
  enrollmentResetAt: integer("enrollment_reset_at", { mode: "timestamp" }),
  // Credentials sealed by the worker to the agent's key (age, ASCII armor). Cleared once the agent acknowledges them.
  sealedCredentials: text("sealed_credentials"),
  // Bumped on every provisioning, so the agent knows whether it holds the latest credentials.
  // @example 1
  credentialsVersion: integer("credentials_version").notNull().default(0),
  // Host name the agent reported.
  // @example "app-host-1"
  hostname: text("hostname"),
  // Version the agent reported on its last sync.
  // @example "0.1.0"
  agentVersion: text("agent_version"),
  // Sources and hooks as reported by the agent, JSON. Read-only for the controller.
  configJson: text("config_json"),
  // SHA-256 of the reported config; the agent resends the config only when it changes.
  configHash: text("config_hash"),
  // When the reported config last changed.
  configChangedAt: integer("config_changed_at", { mode: "timestamp" }),
  // When the agent last synced.
  lastSyncAt: integer("last_sync_at", { mode: "timestamp" }),
  // When the agent was disabled. Null while enabled.
  disabledAt: integer("disabled_at", { mode: "timestamp" }),
  ...createdAt(),
});
