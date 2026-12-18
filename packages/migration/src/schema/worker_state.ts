import { integer, sqliteTable, text } from "drizzle-orm/sqlite-core";

export const workerState = sqliteTable("worker_state", {
  // Always 1: the table holds a single row.
  // @example 1
  id: integer("id").primaryKey(),
  // When the worker last synced.
  lastSyncAt: integer("last_sync_at", { mode: "timestamp" }).notNull(),
  // Version the worker reported.
  // @example "0.1.0"
  version: text("version").notNull(),
});
