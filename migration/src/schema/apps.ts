import { integer, sqliteTable, text } from "drizzle-orm/sqlite-core";
import { createdAt, id } from "./_columns";

export const apps = sqliteTable("apps", {
  ...id(),
  // App name. Also the restic repo folder and the gateway login.
  // @example "vaultwarden"
  name: text("name").notNull().unique(),
  // Hash of the token the app's agent presents on sync.
  tokenHash: text("token_hash").notNull().unique(),
  // Version the agent reported on its last sync.
  // @example "0.1.0"
  agentVersion: text("agent_version"),
  // When the agent last synced.
  lastSyncAt: integer("last_sync_at", { mode: "timestamp" }),
  ...createdAt(),
});
