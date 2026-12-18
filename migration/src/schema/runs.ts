import { index, integer, sqliteTable, text } from "drizzle-orm/sqlite-core";
import { sql } from "drizzle-orm";
import { apps } from "./apps";

export const runs = sqliteTable(
  "runs",
  {
    // Run identifier chosen by the agent, so a resent report is a duplicate.
    // @format uuid
    id: text("id").primaryKey(),
    // App the run backed up.
    // @format uuid
    appId: text("app_id")
      .notNull()
      .references(() => apps.id, { onDelete: "cascade" }),
    // Outcome of the run.
    status: text("status", { enum: ["ok", "failed"] }).notNull(),
    // Restic snapshot the run created. Null when it failed.
    // @example "0330d98e"
    snapshotId: text("snapshot_id"),
    // New data restic added to the repo.
    // @example 41233
    bytesAdded: integer("bytes_added"),
    // Why the run failed. Null when it succeeded.
    error: text("error"),
    // When the agent started the run.
    startedAt: integer("started_at", { mode: "timestamp" }).notNull(),
    // When the agent finished the run.
    finishedAt: integer("finished_at", { mode: "timestamp" }).notNull(),
    // When the controller received the report.
    receivedAt: integer("received_at", { mode: "timestamp" })
      .notNull()
      .default(sql`(unixepoch())`),
  },
  (table) => [index("idx_runs_app_id_finished_at").on(table.appId, table.finishedAt)],
);
