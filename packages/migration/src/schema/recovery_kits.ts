import { index, integer, sqliteTable, text } from "drizzle-orm/sqlite-core";
import { createdAt, id } from "./_columns";
import { agents } from "./agents";

export const recoveryKits = sqliteTable(
  "recovery_kits",
  {
    ...id(),
    // Agent whose repo the kit opens.
    // @format uuid
    agentId: text("agent_id")
      .notNull()
      .references(() => agents.id, { onDelete: "cascade" }),
    // Repo locations and the recovery password, sealed by the worker to the operator's age keys (ASCII armor).
    ciphertext: text("ciphertext").notNull(),
    // Credentials version the kit was made with.
    // @example 1
    credentialsVersion: integer("credentials_version").notNull(),
    // When the operator last downloaded the kit. Null until saved.
    downloadedAt: integer("downloaded_at", { mode: "timestamp" }),
    ...createdAt(),
  },
  (table) => [index("idx_recovery_kits_agent_id").on(table.agentId)],
);
